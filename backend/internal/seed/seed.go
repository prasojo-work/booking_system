// Package seed creates a realistic, deterministic dataset: 10 stations, 10
// trains with coaches/seats, seven days of schedules, a demo account, and (in
// development) a few paid bookings so the seat map is not empty on first load.
//
// Every insert is idempotent, so `make seed` can be re-run safely and will also
// extend the schedule window by a day.
package seed

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/prasojo/jalur/backend/internal/shared/randcode"
)

const demoPassword = "demo1234"

type Options struct {
	Location     *time.Location
	Occupancy    bool
	PublicWebURL string
	Logger       *slog.Logger
}

type Stats struct {
	Stations  int
	Trains    int
	Schedules int
	Seats     int
	Booked    int
}

type stationSpec struct {
	Code, Name, City string
}

type trainSpec struct {
	Code, Name, Class string
	Coaches           int
	Rows              int
	Cols              int
	AisleAfter        int
}

type routeSpec struct {
	TrainCode    string
	Origin       string
	Destination  string
	Hour, Minute int
	DurationMin  int
	Price        int64
}

var stations = []stationSpec{
	{"GMR", "Gambir", "Jakarta"},
	{"MRI", "Manggarai", "Jakarta"},
	{"BDG", "Bandung", "Bandung"},
	{"KAC", "Kiaracondong", "Bandung"},
	{"YK", "Yogyakarta Tugu", "Yogyakarta"},
	{"SLO", "Solo Balapan", "Surakarta"},
	{"SMT", "Semarang Tawang", "Semarang"},
	{"PWT", "Purwokerto", "Purwokerto"},
	{"SGU", "Surabaya Gubeng", "Surabaya"},
	{"ML", "Malang", "Malang"},
}

var trains = []trainSpec{
	{"ARBRO", "Argo Bromo Anggrek", "executive", 2, 10, 4, 2},
	{"ARPAR", "Argo Parahyangan", "executive", 2, 10, 4, 2},
	{"TAKSA", "Taksaka", "executive", 2, 10, 4, 2},
	{"TURAN", "Turangga", "executive", 2, 10, 4, 2},
	{"ARWIL", "Argo Wilis", "executive", 2, 10, 4, 2},
	{"SANCA", "Sancaka", "executive", 2, 10, 4, 2},
	{"MALIO", "Malioboro Ekspres", "business", 2, 12, 4, 2},
	{"MUTSE", "Mutiara Selatan", "business", 2, 12, 4, 2},
	{"BENGA", "Bengawan", "economy", 3, 16, 5, 2},
	{"KALIG", "Kaligung", "economy", 3, 16, 5, 2},
	{"SERAYU", "Serayu", "economy", 3, 16, 5, 2},
	{"CIREMAI", "Ciremai", "business", 2, 12, 4, 2},
}

var routes = []routeSpec{
	{"ARBRO", "GMR", "SGU", 9, 0, 720, 650_000},
	{"ARBRO", "SGU", "GMR", 8, 0, 720, 650_000},
	{"ARPAR", "GMR", "BDG", 6, 30, 180, 250_000},
	{"ARPAR", "BDG", "GMR", 14, 0, 180, 250_000},
	{"TAKSA", "GMR", "YK", 8, 0, 420, 480_000},
	{"TAKSA", "YK", "GMR", 15, 0, 420, 480_000},
	{"TURAN", "BDG", "SGU", 17, 0, 660, 600_000},
	{"ARWIL", "BDG", "SGU", 8, 15, 690, 620_000},
	{"SANCA", "YK", "SGU", 7, 0, 300, 350_000},
	{"SANCA", "SGU", "YK", 15, 30, 300, 350_000},
	{"MALIO", "YK", "ML", 9, 30, 420, 280_000},
	{"MUTSE", "BDG", "SGU", 16, 30, 700, 450_000},
	{"MUTSE", "SGU", "BDG", 17, 15, 700, 450_000},
	{"BENGA", "PWT", "YK", 6, 0, 210, 120_000},
	{"BENGA", "YK", "SLO", 13, 0, 120, 90_000},
	{"KALIG", "SMT", "PWT", 10, 0, 150, 90_000},
	// Extra departures make the search page a real comparison instead of a
	// single-result list, and give each class filter something to show.
	{"ARPAR", "GMR", "BDG", 16, 0, 180, 250_000},
	{"ARPAR", "BDG", "GMR", 6, 0, 180, 250_000},
	{"SERAYU", "GMR", "BDG", 9, 15, 195, 150_000},
	{"CIREMAI", "GMR", "BDG", 12, 40, 200, 200_000},
	{"TAKSA", "GMR", "YK", 20, 0, 420, 480_000},
	{"ARBRO", "GMR", "SGU", 21, 0, 720, 650_000},
	{"MUTSE", "BDG", "SGU", 8, 30, 660, 450_000},
	{"KALIG", "SMT", "PWT", 15, 30, 150, 90_000},
}

func Run(ctx context.Context, pool *pgxpool.Pool, opts Options) (Stats, error) {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	loc := opts.Location
	if loc == nil {
		loc = time.UTC
	}
	stats := Stats{}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return stats, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	stationIDs := map[string]uuid.UUID{}
	for _, st := range stations {
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO stations (code, name, city)
			VALUES ($1, $2, $3)
			ON CONFLICT (code) DO UPDATE
			   SET name = EXCLUDED.name, city = EXCLUDED.city
			RETURNING id`, st.Code, st.Name, st.City).Scan(&id); err != nil {
			return stats, fmt.Errorf("seed station %s: %w", st.Code, err)
		}
		stationIDs[st.Code] = id
		stats.Stations++
	}

	trainIDs := map[string]uuid.UUID{}
	seatsByTrain := map[string]int{}
	for _, tr := range trains {
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO trains (code, name, class)
			VALUES ($1, $2, $3)
			ON CONFLICT (code) DO UPDATE
			   SET name = EXCLUDED.name, class = EXCLUDED.class
			RETURNING id`, tr.Code, tr.Name, tr.Class).Scan(&id); err != nil {
			return stats, fmt.Errorf("seed train %s: %w", tr.Code, err)
		}
		trainIDs[tr.Code] = id
		stats.Trains++

		total := 0
		for i := 1; i <= tr.Coaches; i++ {
			code := fmt.Sprintf("%s-%d", classCode(tr.Class), i)
			coachID, err := ensureCoach(ctx, tx, id, code, tr)
			if err != nil {
				return stats, fmt.Errorf("seed coach %s/%s: %w", tr.Code, code, err)
			}
			total += tr.Rows * tr.Cols

			batch := &pgx.Batch{}
			for row := 1; row <= tr.Rows; row++ {
				for col := 1; col <= tr.Cols; col++ {
					number := fmt.Sprintf("%d%s", row, string(rune('A'+col-1)))
					batch.Queue(`
						INSERT INTO seats (coach_id, number, row_no, col_no, position)
						VALUES ($1, $2, $3, $4, $5)
						ON CONFLICT (coach_id, number) DO NOTHING`,
						coachID, number, row, col, seatPosition(col, tr.Cols, tr.AisleAfter))
				}
			}
			if err := tx.SendBatch(ctx, batch).Close(); err != nil {
				return stats, fmt.Errorf("seed seats for %s/%s: %w", tr.Code, code, err)
			}
			stats.Seats += tr.Rows * tr.Cols
		}
		seatsByTrain[tr.Code] = total
	}

	// Seven days of departures, starting today. Past departures are skipped.
	now := time.Now().In(loc)
	startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	insertedSchedules := 0
	for dayOffset := 0; dayOffset < 7; dayOffset++ {
		day := startOfToday.AddDate(0, 0, dayOffset)
		for _, route := range routes {
			departure := time.Date(day.Year(), day.Month(), day.Day(), route.Hour, route.Minute, 0, 0, loc)
			if departure.Before(now.Add(30 * time.Minute)) {
				continue
			}
			arrival := departure.Add(time.Duration(route.DurationMin) * time.Minute)

			tag, err := tx.Exec(ctx, `
				INSERT INTO schedules (train_id, origin_id, destination_id, departure_at, arrival_at, price, total_seats)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
				ON CONFLICT (train_id, origin_id, destination_id, departure_at) DO NOTHING`,
				trainIDs[route.TrainCode], stationIDs[route.Origin], stationIDs[route.Destination],
				departure, arrival, route.Price, seatsByTrain[route.TrainCode],
			)
			if err != nil {
				return stats, fmt.Errorf("seed schedule %s %s-%s: %w", route.TrainCode, route.Origin, route.Destination, err)
			}
			insertedSchedules += int(tag.RowsAffected())
		}
	}

	// Materialise one inventory row per schedule/seat that does not have one yet.
	tag, err := tx.Exec(ctx, `
		INSERT INTO schedule_seats (schedule_id, seat_id)
		SELECT s.id, st.id
		FROM schedules s
		JOIN coaches c ON c.train_id = s.train_id
		JOIN seats st  ON st.coach_id = c.id
		WHERE NOT EXISTS (
			SELECT 1 FROM schedule_seats ss
			WHERE ss.schedule_id = s.id AND ss.seat_id = st.id
		)
		ON CONFLICT (schedule_id, seat_id) DO NOTHING`)
	if err != nil {
		return stats, fmt.Errorf("seed schedule_seats: %w", err)
	}
	stats.Schedules = insertedSchedules

	// Keep the denormalised total in sync if coaches/seats were added since the
	// schedule was first created.
	if _, err := tx.Exec(ctx, `
		UPDATE schedules s
		SET total_seats = (
			SELECT count(*)
			FROM seats st
			JOIN coaches c ON c.id = st.coach_id
			WHERE c.train_id = s.train_id
		)
		WHERE s.total_seats <> (
			SELECT count(*)
			FROM seats st
			JOIN coaches c ON c.id = st.coach_id
			WHERE c.train_id = s.train_id
		)`); err != nil {
		return stats, fmt.Errorf("sync total_seats: %w", err)
	}

	if err := ensureUser(ctx, tx, "Demo Penumpang", "demo@jalur.id", demoPassword); err != nil {
		return stats, err
	}
	// The load test uses its own account so that demo order history stays clean.
	if err := ensureUser(ctx, tx, "Load Tester", "loadtest@jalur.id", "loadtest1234"); err != nil {
		return stats, err
	}
	if err := tx.Commit(ctx); err != nil {
		return stats, err
	}

	logger.Info("seed complete",
		"stations", stats.Stations, "trains", stats.Trains,
		"new_schedules", stats.Schedules, "inventory_rows_created", tag.RowsAffected())

	if opts.Occupancy {
		booked, err := seedOccupancy(ctx, pool, opts, logger)
		if err != nil {
			return stats, err
		}
		stats.Booked = booked
	}
	return stats, nil
}

func ensureCoach(ctx context.Context, tx pgx.Tx, trainID uuid.UUID, code string, tr trainSpec) (uuid.UUID, error) {
	var coachID uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO coaches (train_id, code, class, rows, cols, aisle_after)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (train_id, code) DO UPDATE
		   SET class = EXCLUDED.class, rows = EXCLUDED.rows,
		       cols = EXCLUDED.cols, aisle_after = EXCLUDED.aisle_after
		RETURNING id`,
		trainID, code, tr.Class, tr.Rows, tr.Cols, tr.AisleAfter,
	).Scan(&coachID)
	return coachID, err
}

func ensureUser(ctx context.Context, tx pgx.Tx, name, email, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO users (name, email, password_hash)
		VALUES ($1, $2, $3)
		ON CONFLICT (email) DO NOTHING`, name, email, string(hash))
	return err
}

// seedOccupancy creates a handful of paid bookings on the next few departures so
// the seat map shows a realistic mix. It runs at most once per database.
func seedOccupancy(ctx context.Context, pool *pgxpool.Pool, opts Options, logger *slog.Logger) (int, error) {
	const ghostEmail = "ghost@jalur.id"

	var existing int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM bookings b JOIN users u ON u.id = b.user_id
		WHERE u.email = $1`, ghostEmail).Scan(&existing); err != nil {
		return 0, err
	}
	if existing > 0 {
		return 0, nil
	}

	ghostHash, err := bcrypt.GenerateFromPassword([]byte(uuid.NewString()), 12)
	if err != nil {
		return 0, err
	}
	var ghostID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (name, email, password_hash)
		VALUES ('Penumpang Lain', $1, $2)
		ON CONFLICT (email) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`, ghostEmail, string(ghostHash),
	).Scan(&ghostID); err != nil {
		return 0, err
	}

	// Target the next departures after a 12 hour buffer so tomorrow's seat maps
	// (the ones people actually open in the demo) show realistic occupancy.
	rows, err := pool.Query(ctx, `
		SELECT id FROM schedules
		WHERE departure_at > now() + interval '12 hours'
		ORDER BY departure_at
		LIMIT 5`)
	if err != nil {
		return 0, err
	}
	scheduleIDs := make([]uuid.UUID, 0, 3)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		scheduleIDs = append(scheduleIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	names := []string{"Ayu Lestari", "Bima Prakoso", "Citra Dewi", "Dimas Saputra", "Eka Wulandari",
		"Fajar Nugroho", "Gita Permata", "Hendra Wijaya", "Indah Sari", "Joko Susilo",
		"Kartika Putri", "Lukman Hakim", "Maya Anggraini", "Naufal Rizki", "Oktavia Ningsih"}

	booked := 0
	for schedIdx, scheduleID := range scheduleIDs {
		var price int64
		var departureAt time.Time
		if err := pool.QueryRow(ctx, `
			SELECT price, departure_at FROM schedules WHERE id = $1`, scheduleID,
		).Scan(&price, &departureAt); err != nil {
			return booked, err
		}

		// Four seats per coach keeps occupancy visually distributed instead of
		// filling the first coach from front to back.
		seatRows, err := pool.Query(ctx, `
			WITH ranked AS (
				SELECT ss.id AS inventory_id, st.id AS seat_id, c.code,
				       row_number() OVER (PARTITION BY c.id ORDER BY st.row_no, st.col_no) AS rn
				FROM schedule_seats ss
				JOIN seats st ON st.id = ss.seat_id
				JOIN coaches c ON c.id = st.coach_id
				WHERE ss.schedule_id = $1 AND ss.status = 'available'
			)
			SELECT inventory_id, seat_id FROM ranked
			WHERE rn <= 4
			ORDER BY code, rn`, scheduleID)
		if err != nil {
			return booked, err
		}
		type inventorySeat struct{ inventoryID, seatID uuid.UUID }
		seats := make([]inventorySeat, 0, 10)
		for seatRows.Next() {
			var s inventorySeat
			if err := seatRows.Scan(&s.inventoryID, &s.seatID); err != nil {
				seatRows.Close()
				return booked, err
			}
			seats = append(seats, s)
		}
		seatRows.Close()

		tx, err := pool.Begin(ctx)
		if err != nil {
			return booked, err
		}
		for i, seat := range seats {
			bookingID := uuid.New()
			code := randcode.New("JLR", 6)
			passengerName := names[(schedIdx*5+i)%len(names)]

			if _, err := tx.Exec(ctx, `
				INSERT INTO bookings (id, code, user_id, schedule_id, status, total_price, expires_at, created_at)
				VALUES ($1, $2, $3, $4, 'paid', $5, $6, now())`,
				bookingID, code, ghostID, scheduleID, price, departureAt,
			); err != nil {
				_ = tx.Rollback(ctx)
				return booked, err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO passengers (booking_id, seat_id, name, id_number)
				VALUES ($1, $2, $3, $4)`,
				bookingID, seat.seatID, passengerName, fmt.Sprintf("31710%09d", 100000000+i),
			); err != nil {
				_ = tx.Rollback(ctx)
				return booked, err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO payments (booking_id, provider, provider_ref, invoice_url, amount, status, paid_at)
				VALUES ($1, 'mock', $2, '', $3, 'paid', now())`,
				bookingID, "seed-"+bookingID.String(), price,
			); err != nil {
				_ = tx.Rollback(ctx)
				return booked, err
			}
			ticketCode := randcode.New("TKT", 12)
			webURL := opts.PublicWebURL
			if webURL == "" {
				webURL = "http://localhost:3000"
			}
			qrPayload := webURL + "/tickets/" + ticketCode
			if _, err := tx.Exec(ctx, `
				INSERT INTO tickets (booking_id, code, qr_payload)
				VALUES ($1, $2, $3)`, bookingID, ticketCode, qrPayload,
			); err != nil {
				_ = tx.Rollback(ctx)
				return booked, err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE schedule_seats
				SET status = 'booked', booking_id = $1, updated_at = now()
				WHERE id = $2`, bookingID, seat.inventoryID,
			); err != nil {
				_ = tx.Rollback(ctx)
				return booked, err
			}
			booked++
		}
		if err := tx.Commit(ctx); err != nil {
			return booked, err
		}
	}

	if booked > 0 {
		logger.Info("demo occupancy created", "paid_bookings", booked)
	}
	return booked, nil
}

func classCode(class string) string {
	switch class {
	case "executive":
		return "EKS"
	case "business":
		return "BIS"
	default:
		return "EKO"
	}
}

func seatPosition(col, cols, aisleAfter int) string {
	if col == 1 || col == cols {
		return "window"
	}
	if col == aisleAfter || col == aisleAfter+1 {
		return "aisle"
	}
	return "middle"
}
