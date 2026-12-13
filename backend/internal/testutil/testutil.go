// Package testutil provides a throwaway Postgres/Redis environment for the
// integration tests. Tests only run when TEST_DATABASE_URL is set, and the
// helper refuses to touch a database whose name does not contain "test".
package testutil

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/prasojo/jalur/backend/internal/shared/cache"
	"github.com/prasojo/jalur/backend/internal/shared/database"
	"github.com/prasojo/jalur/backend/internal/shared/randcode"
	"github.com/prasojo/jalur/backend/migrations"
)

type Env struct {
	Pool     *pgxpool.Pool
	Cache    *cache.Client
	Logger   *slog.Logger
	Database string
}

var (
	setupOnce sync.Once
	shared    *Env
	setupErr  error
)

// Setup connects to the test database once per test binary, applies migrations,
// and truncates all domain tables so each run starts from a clean slate.
func Setup(t *testing.T) *Env {
	t.Helper()

	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping integration test")
	}
	redisURL := os.Getenv("TEST_REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://localhost:6379"
	}

	setupOnce.Do(func() {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		cfg, err := pgxpool.ParseConfig(dbURL)
		if err != nil {
			setupErr = err
			return
		}
		dbName := cfg.ConnConfig.Database
		if !strings.Contains(strings.ToLower(dbName), "test") {
			setupErr = &guardError{db: dbName}
			return
		}

		pool, err := database.NewPool(ctx, dbURL)
		if err != nil {
			setupErr = err
			return
		}
		if err := database.WaitFor(ctx, pool, 10, time.Second); err != nil {
			setupErr = err
			return
		}
		if _, err := database.Migrate(ctx, pool, migrations.FS, logger); err != nil {
			setupErr = err
			return
		}
		if _, err := pool.Exec(ctx, `
			TRUNCATE webhook_events, tickets, payments, schedule_seats, passengers,
			         bookings, schedules, seats, coaches, trains, stations, users
			RESTART IDENTITY CASCADE`); err != nil {
			setupErr = err
			return
		}

		cacheClient, err := cache.New(ctx, redisURL, logger)
		if err != nil {
			setupErr = err
			return
		}

		shared = &Env{Pool: pool, Cache: cacheClient, Logger: logger, Database: dbName}
	})

	if setupErr != nil {
		t.Fatalf("test environment: %v", setupErr)
	}
	return shared
}

type guardError struct{ db string }

func (e *guardError) Error() string {
	return "refusing to truncate non-test database " + e.db + " (name must contain \"test\")"
}

type Fixture struct {
	ScheduleID  uuid.UUID
	SeatIDs     []uuid.UUID
	Price       int64
	DepartureAt time.Time
}

// NewFixture inserts an isolated route/train/coach/schedule with fresh inventory.
// Each call gets unique station codes so tests can run independently.
func (e *Env) NewFixture(t *testing.T, seats int) Fixture {
	t.Helper()
	if seats < 1 || seats > 6 {
		t.Fatalf("fixture supports 1..6 seats, got %d", seats)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	suffix := randcode.New("", 4)
	originCode := "O" + suffix
	destCode := "D" + suffix
	trainCode := "T" + suffix

	var originID, destID, trainID, coachID, scheduleID uuid.UUID

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}

	must(e.Pool.QueryRow(ctx, `INSERT INTO stations (code, name, city) VALUES ($1,$2,$3) RETURNING id`,
		originCode, "Asal "+suffix, "Jakarta").Scan(&originID))
	must(e.Pool.QueryRow(ctx, `INSERT INTO stations (code, name, city) VALUES ($1,$2,$3) RETURNING id`,
		destCode, "Tujuan "+suffix, "Bandung").Scan(&destID))
	must(e.Pool.QueryRow(ctx, `INSERT INTO trains (code, name, class) VALUES ($1,$2,'executive') RETURNING id`,
		trainCode, "Kereta Uji "+suffix).Scan(&trainID))
	must(e.Pool.QueryRow(ctx, `INSERT INTO coaches (train_id, code, class, rows, cols, aisle_after)
		VALUES ($1,'EKS-1','executive',1,$2,2) RETURNING id`, trainID, seats).Scan(&coachID))

	seatIDs := make([]uuid.UUID, 0, seats)
	for col := 1; col <= seats; col++ {
		number := "1" + string(rune('A'+col-1))
		var seatID uuid.UUID
		must(e.Pool.QueryRow(ctx, `INSERT INTO seats (coach_id, number, row_no, col_no, position)
			VALUES ($1,$2,1,$3,'window') RETURNING id`, coachID, number, col).Scan(&seatID))
		seatIDs = append(seatIDs, seatID)
	}

	departure := time.Now().Add(24 * time.Hour)
	const price int64 = 250_000
	must(e.Pool.QueryRow(ctx, `
		INSERT INTO schedules (train_id, origin_id, destination_id, departure_at, arrival_at, price, total_seats)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		trainID, originID, destID, departure, departure.Add(3*time.Hour), price, seats,
	).Scan(&scheduleID))

	for _, seatID := range seatIDs {
		_, err := e.Pool.Exec(ctx, `INSERT INTO schedule_seats (schedule_id, seat_id) VALUES ($1,$2)`,
			scheduleID, seatID)
		must(err)
	}

	return Fixture{ScheduleID: scheduleID, SeatIDs: seatIDs, Price: price, DepartureAt: departure}
}

// NewUser inserts a user directly; integration tests do not exercise login.
func (e *Env) NewUser(t *testing.T, prefix string) uuid.UUID {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	email := prefix + "-" + uuid.NewString() + "@test.local"
	var id uuid.UUID
	if err := e.Pool.QueryRow(ctx, `
		INSERT INTO users (name, email, password_hash)
		VALUES ($1, $2, '$2a$12$abcdefghijklmnopqrstuv') RETURNING id`,
		"Test User", email,
	).Scan(&id); err != nil {
		t.Fatalf("create user: %v", err)
	}
	return id
}

// Cleanup releases the shared pool; call from TestMain.
func Cleanup() {
	if shared == nil {
		return
	}
	shared.Pool.Close()
	_ = shared.Cache.Close()
}
