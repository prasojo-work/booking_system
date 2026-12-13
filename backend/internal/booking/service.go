package booking

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/prasojo/jalur/backend/internal/shared/apperr"
	"github.com/prasojo/jalur/backend/internal/shared/cache"
	"github.com/prasojo/jalur/backend/internal/shared/database"
	"github.com/prasojo/jalur/backend/internal/shared/randcode"
)

const departureCutoff = 10 * time.Minute

// Refunder is implemented by the payment service. Declaring the dependency as an
// interface keeps the booking state machine ignorant of the payment provider and
// avoids an import cycle.
type Refunder interface {
	Refund(ctx context.Context, bookingID uuid.UUID, reason string) error
}

type Service struct {
	repo         *Repository
	pool         *pgxpool.Pool
	seatLocks    *cache.SeatLocker
	refunder     Refunder
	holdTTL      time.Duration
	publicAPIURL string
	logger       *slog.Logger
}

func NewService(
	repo *Repository,
	pool *pgxpool.Pool,
	seatLocks *cache.SeatLocker,
	refunder Refunder,
	holdTTL time.Duration,
	publicAPIURL string,
	logger *slog.Logger,
) *Service {
	return &Service{
		repo:         repo,
		pool:         pool,
		seatLocks:    seatLocks,
		refunder:     refunder,
		holdTTL:      holdTTL,
		publicAPIURL: strings.TrimRight(publicAPIURL, "/"),
		logger:       logger,
	}
}

// Create is the heart of the project: hold one seat and open a pending booking.
//
// Layers:
//  1. Redis NX (multi-key Lua) for a fast, TTL-backed gate. If Redis is down we
//     log and continue — it is an optimisation, never the source of truth.
//  2. Postgres transaction with SELECT ... FOR UPDATE on the schedule_seats row.
//     Exactly one concurrent transaction can flip the row from available to held.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, req CreateRequest) (Booking, error) {
	name := strings.TrimSpace(req.Passenger.Name)
	idNumber := strings.TrimSpace(req.Passenger.IDNumber)
	if len(name) < 2 || len(name) > 80 {
		return Booking{}, apperr.Unprocessable("INVALID_PASSENGER_NAME", "Nama penumpang harus 2–80 karakter.")
	}
	if len(idNumber) < 6 || len(idNumber) > 32 {
		return Booking{}, apperr.Unprocessable("INVALID_PASSENGER_ID", "Nomor identitas harus 6–32 karakter.")
	}

	bookingID := uuid.New()
	owner := bookingID.String()

	redisHeld, err := s.seatLocks.Acquire(ctx, req.ScheduleID, []uuid.UUID{req.SeatID}, owner)
	if err != nil {
		s.logger.Warn("redis seat lock unavailable; continuing with postgres row lock only",
			"error", err, "schedule_id", req.ScheduleID, "seat_id", req.SeatID)
	} else if !redisHeld {
		// A key acquired milliseconds ago belongs to a transaction that is still
		// in flight; reject fast without touching the DB. Only older keys can be
		// leftovers from a crashed request and deserve reconciliation.
		fresh, freshErr := s.seatLocks.HasFreshLock(ctx, req.ScheduleID, []uuid.UUID{req.SeatID}, 2*time.Second)
		if freshErr != nil {
			s.logger.Debug("could not inspect seat lock age", "error", freshErr)
		}
		if fresh {
			return Booking{}, apperr.Conflict("SEAT_TAKEN", "Kursi ini sedang ditahan penumpang lain. Pilih kursi lain.")
		}

		reconciled, reconcileErr := s.reconcileStaleSeatLock(ctx, req.ScheduleID, req.SeatID, owner)
		if reconcileErr != nil {
			s.logger.Warn("could not reconcile stale seat lock",
				"error", reconcileErr, "schedule_id", req.ScheduleID, "seat_id", req.SeatID)
		}
		if !reconciled {
			return Booking{}, apperr.Conflict("SEAT_TAKEN", "Kursi ini sedang ditahan penumpang lain. Pilih kursi lain.")
		}
		s.logger.Info("cleared stale redis seat lock",
			"schedule_id", req.ScheduleID, "seat_id", req.SeatID)
	}

	expiresAt := time.Now().Add(s.holdTTL)
	bookingCode := randcode.New("JLR", 6)

	txErr := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var price int64
		var departureAt time.Time
		var trainID uuid.UUID
		err := tx.QueryRow(ctx, `
			SELECT price, departure_at, train_id
			FROM schedules WHERE id = $1`, req.ScheduleID,
		).Scan(&price, &departureAt, &trainID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("SCHEDULE_NOT_FOUND", "Jadwal tidak ditemukan.")
		}
		if err != nil {
			return err
		}
		if departureAt.Before(time.Now().Add(departureCutoff)) {
			return apperr.Unprocessable("SCHEDULE_DEPARTED", "Jadwal ini sudah terlalu dekat dengan keberangkatan.")
		}

		var seatBelongsToTrain bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM seats st
				JOIN coaches c ON c.id = st.coach_id
				WHERE st.id = $1 AND c.train_id = $2
			)`, req.SeatID, trainID,
		).Scan(&seatBelongsToTrain); err != nil {
			return err
		}
		if !seatBelongsToTrain {
			return apperr.Unprocessable("INVALID_SEAT", "Kursi tidak tersedia pada kereta ini.")
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO bookings (id, code, user_id, schedule_id, status, total_price, expires_at)
			VALUES ($1, $2, $3, $4, 'pending', $5, $6)`,
			bookingID, bookingCode, userID, req.ScheduleID, price, expiresAt,
		); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO passengers (booking_id, seat_id, name, id_number)
			VALUES ($1, $2, $3, $4)`,
			bookingID, req.SeatID, name, idNumber,
		); err != nil {
			return err
		}

		// ---- Critical section -------------------------------------------------
		// The row lock serialises every competing request for this seat. A
		// second request waits here until we commit, then observes 'held' and
		// receives a 409 instead of double-booking the seat.
		var inventoryID uuid.UUID
		var status string
		var holdExpiresAt time.Time
		var existingBookingID uuid.UUID
		err = tx.QueryRow(ctx, `
			SELECT id, status,
			       COALESCE(hold_expires_at, to_timestamp(0)),
			       COALESCE(booking_id, '00000000-0000-0000-0000-000000000000'::uuid)
			FROM schedule_seats
			WHERE schedule_id = $1 AND seat_id = $2
			FOR UPDATE`, req.ScheduleID, req.SeatID,
		).Scan(&inventoryID, &status, &holdExpiresAt, &existingBookingID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Unprocessable("SEAT_NOT_IN_SCHEDULE", "Kursi tidak tersedia pada jadwal ini.")
		}
		if err != nil {
			return err
		}

		if status == "booked" {
			return apperr.Conflict("SEAT_TAKEN", "Kursi ini sudah terjual. Pilih kursi lain.")
		}
		if status == "held" && holdExpiresAt.After(time.Now()) {
			return apperr.Conflict("SEAT_TAKEN", "Kursi ini sedang ditahan penumpang lain. Pilih kursi lain.")
		}
		if status == "held" && existingBookingID != uuid.Nil {
			// The previous hold expired between the last reaper tick and now.
			// Reclaim it lazily so the inventory never stays stuck.
			if _, err := tx.Exec(ctx, `
				UPDATE bookings
				SET status = 'expired', updated_at = now()
				WHERE id = $1 AND status = 'pending' AND expires_at <= now()`, existingBookingID,
			); err != nil {
				return err
			}
		}

		res, err := tx.Exec(ctx, `
			UPDATE schedule_seats
			SET status = 'held', hold_expires_at = $2, booking_id = $3, updated_at = now()
			WHERE id = $1`, inventoryID, expiresAt, bookingID)
		if err != nil {
			return err
		}
		if res.RowsAffected() != 1 {
			return apperr.Conflict("SEAT_TAKEN", "Kursi ini baru saja diambil. Pilih kursi lain.")
		}
		return nil
	})

	if txErr != nil {
		s.seatLocks.Release(ctx, req.ScheduleID, []uuid.UUID{req.SeatID}, owner)
		if _, ok := apperr.As(txErr); ok {
			return Booking{}, txErr
		}
		s.logger.Error("create booking failed", "error", txErr, "schedule_id", req.ScheduleID, "seat_id", req.SeatID)
		return Booking{}, apperr.Internal(txErr)
	}

	booking, err := s.repo.GetByID(ctx, bookingID, &userID)
	if err != nil {
		return Booking{}, err
	}
	s.decorate(&booking)
	s.logger.Info("seat held",
		"booking_id", booking.ID, "booking_code", booking.Code,
		"schedule_id", req.ScheduleID, "seat_id", req.SeatID, "expires_at", expiresAt)
	return booking, nil
}

// reconcileStaleSeatLock compares the advisory Redis lock with the inventory row.
// If the seat is available in Postgres, the Redis key is stale and can be
// replaced. If the seat is genuinely held/booked, the caller keeps the 409.
func (s *Service) reconcileStaleSeatLock(ctx context.Context, scheduleID, seatID uuid.UUID, owner string) (bool, error) {
	var status string
	var holdExpiresAt time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT status, COALESCE(hold_expires_at, to_timestamp(0))
		FROM schedule_seats
		WHERE schedule_id = $1 AND seat_id = $2`, scheduleID, seatID,
	).Scan(&status, &holdExpiresAt)
	if err != nil {
		return false, err
	}
	if status == "booked" || (status == "held" && holdExpiresAt.After(time.Now())) {
		return false, nil
	}

	s.seatLocks.ForceRelease(ctx, scheduleID, []uuid.UUID{seatID})
	return s.seatLocks.Acquire(ctx, scheduleID, []uuid.UUID{seatID}, owner)
}

func (s *Service) Get(ctx context.Context, id, userID uuid.UUID) (Booking, error) {
	b, err := s.repo.GetByID(ctx, id, &userID)
	if err != nil {
		return Booking{}, err
	}
	s.decorate(&b)
	return b, nil
}

func (s *Service) List(ctx context.Context, userID uuid.UUID, limit int) ([]Booking, error) {
	bookings, err := s.repo.ListByUser(ctx, userID, limit)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	for i := range bookings {
		s.decorate(&bookings[i])
	}
	return bookings, nil
}

// Cancel releases inventory for a pending booking, or refunds a paid one. Seat
// release and the status transition happen in one transaction so a payment
// callback can never land on a booking whose seat is already back on sale.
func (s *Service) Cancel(ctx context.Context, id, userID uuid.UUID) (Booking, error) {
	current, err := s.repo.GetByID(ctx, id, &userID)
	if err != nil {
		return Booking{}, err
	}
	if current.Status == "cancelled" {
		return current, nil
	}
	if current.Status == "expired" {
		return Booking{}, apperr.Unprocessable("BOOKING_EXPIRED", "Pesanan ini sudah kedaluwarsa.")
	}
	if time.Now().After(current.Schedule.DepartureAt) {
		return Booking{}, apperr.Unprocessable("SCHEDULE_DEPARTED", "Pesanan tidak bisa dibatalkan setelah kereta berangkat.")
	}

	if current.Status == "paid" {
		if s.refunder == nil {
			return Booking{}, apperr.Internal(errors.New("refund provider not configured"))
		}
		if err := s.refunder.Refund(ctx, id, "pembatalan oleh penumpang"); err != nil {
			s.logger.Error("refund failed during cancellation", "error", err, "booking_id", id)
			return Booking{}, apperr.New(http.StatusBadGateway, "REFUND_FAILED",
				"Refund gagal diproses. Coba lagi dalam beberapa saat.").Wrap(err)
		}
	}

	var scheduleID uuid.UUID
	var seatIDs []uuid.UUID

	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM bookings WHERE id = $1 FOR UPDATE`, id).Scan(&status); err != nil {
			return err
		}
		if status == "cancelled" {
			return nil
		}
		if status == "expired" {
			return apperr.Unprocessable("BOOKING_EXPIRED", "Pesanan ini sudah kedaluwarsa.")
		}

		var err error
		scheduleID, seatIDs, err = releaseInventoryTx(ctx, tx, id)
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE bookings SET status = 'cancelled', cancelled_at = now(), updated_at = now()
			WHERE id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE tickets SET invalidated_at = now()
			WHERE booking_id = $1 AND invalidated_at IS NULL`, id); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		if _, ok := apperr.As(err); ok {
			return Booking{}, err
		}
		return Booking{}, apperr.Internal(err)
	}

	s.seatLocks.Release(ctx, scheduleID, seatIDs, id.String())
	s.logger.Info("booking cancelled", "booking_id", id, "was_status", current.Status)

	cancelled, err := s.repo.GetByID(ctx, id, &userID)
	if err != nil {
		return Booking{}, err
	}
	s.decorate(&cancelled)
	return cancelled, nil
}

// ExpireDue reclaims seats for pending bookings whose hold TTL has passed. It is
// safe to run on every replica: the status update is conditional, so only one
// worker can win a given booking.
func (s *Service) ExpireDue(ctx context.Context) (int, error) {
	candidates, err := s.repo.ExpiredCandidates(ctx, 100)
	if err != nil {
		return 0, err
	}

	expired := 0
	for _, id := range candidates {
		var scheduleID uuid.UUID
		var seatIDs []uuid.UUID
		didExpire := false

		err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
			res, err := tx.Exec(ctx, `
				UPDATE bookings SET status = 'expired', updated_at = now()
				WHERE id = $1 AND status = 'pending' AND expires_at <= now()`, id)
			if err != nil {
				return err
			}
			if res.RowsAffected() == 0 {
				return nil // another worker or a payment won the race
			}

			scheduleID, seatIDs, err = releaseInventoryTx(ctx, tx, id)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE payments SET status = 'expired', updated_at = now()
				WHERE booking_id = $1 AND status = 'pending'`, id); err != nil {
				return err
			}
			didExpire = true
			return nil
		})
		if err != nil {
			s.logger.Error("failed to expire booking", "booking_id", id, "error", err)
			continue
		}
		if didExpire {
			expired++
			s.seatLocks.Release(ctx, scheduleID, seatIDs, id.String())
			s.logger.Info("booking expired; seats released", "booking_id", id, "seats", len(seatIDs))
		}
	}
	return expired, nil
}

// releaseInventoryTx flips every seat owned by the booking back to available and
// expires any still-pending payment. It returns the affected schedule/seat ids so
// the caller can clear the Redis locks after commit.
func releaseInventoryTx(ctx context.Context, tx pgx.Tx, bookingID uuid.UUID) (uuid.UUID, []uuid.UUID, error) {
	var scheduleID uuid.UUID
	rows, err := tx.Query(ctx, `
		SELECT schedule_id, seat_id
		FROM schedule_seats
		WHERE booking_id = $1 AND status IN ('held', 'booked')
		FOR UPDATE`, bookingID)
	if err != nil {
		return uuid.Nil, nil, err
	}
	seatIDs := make([]uuid.UUID, 0, 2)
	for rows.Next() {
		var seatID uuid.UUID
		if err := rows.Scan(&scheduleID, &seatID); err != nil {
			rows.Close()
			return uuid.Nil, nil, err
		}
		seatIDs = append(seatIDs, seatID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return uuid.Nil, nil, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE schedule_seats
		SET status = 'available', booking_id = NULL, hold_expires_at = NULL, updated_at = now()
		WHERE booking_id = $1`, bookingID); err != nil {
		return uuid.Nil, nil, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE payments SET status = 'expired', updated_at = now()
		WHERE booking_id = $1 AND status = 'pending'`, bookingID); err != nil {
		return uuid.Nil, nil, err
	}
	return scheduleID, seatIDs, nil
}

func (s *Service) decorate(b *Booking) {
	if b.Ticket != nil {
		b.Ticket.QRURL = s.publicAPIURL + "/api/v1/tickets/" + b.Ticket.Code + "/qr.png"
	}
}
