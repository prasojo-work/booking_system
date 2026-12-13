package schedule

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/prasojo/jalur/backend/internal/shared/apperr"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const scheduleSelect = `
SELECT s.id, s.departure_at, s.arrival_at, s.price, s.total_seats,
       t.code, t.name, t.class,
       o.code, o.name, o.city,
       d.code, d.name, d.city,
       (SELECT count(*)
          FROM schedule_seats ss
         WHERE ss.schedule_id = s.id
           AND (ss.status = 'available'
                OR (ss.status = 'held' AND ss.hold_expires_at <= now()))
       ) AS available_seats
FROM schedules s
JOIN trains t   ON t.id = s.train_id
JOIN stations o ON o.id = s.origin_id
JOIN stations d ON d.id = s.destination_id`

func (r *Repository) Search(ctx context.Context, p SearchParams, start, end time.Time) ([]Schedule, error) {
	query := strings.Builder{}
	query.WriteString(scheduleSelect)
	query.WriteString(`
WHERE o.code = $1
  AND d.code = $2
  AND s.departure_at >= $3
  AND s.departure_at <  $4
  AND s.departure_at > now()`)
	args := []any{p.Origin, p.Destination, start, end}

	if p.Class != "" {
		args = append(args, p.Class)
		query.WriteString(fmt.Sprintf(" AND t.class = $%d", len(args)))
	}

	switch p.Sort {
	case "price":
		query.WriteString(" ORDER BY s.price ASC, s.departure_at ASC")
	case "duration":
		query.WriteString(" ORDER BY (s.arrival_at - s.departure_at) ASC, s.departure_at ASC")
	default:
		query.WriteString(" ORDER BY s.departure_at ASC, s.price ASC")
	}
	query.WriteString(" LIMIT 60")

	rows, err := r.pool.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Schedule, 0, 16)
	for rows.Next() {
		s, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) ByID(ctx context.Context, id uuid.UUID) (Schedule, error) {
	row := r.pool.QueryRow(ctx, scheduleSelect+" WHERE s.id = $1", id)
	s, err := scanSchedule(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Schedule{}, apperr.NotFound("SCHEDULE_NOT_FOUND", "Jadwal tidak ditemukan.")
	}
	return s, err
}

func (r *Repository) SeatMap(ctx context.Context, scheduleID uuid.UUID) (SeatMap, error) {
	sched, err := r.ByID(ctx, scheduleID)
	if err != nil {
		return SeatMap{}, err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT c.id, c.code, c.class, c.rows, c.cols, c.aisle_after,
		       st.id, st.number, st.row_no, st.col_no, st.position,
		       ss.status, ss.hold_expires_at
		FROM schedule_seats ss
		JOIN seats st   ON st.id = ss.seat_id
		JOIN coaches c  ON c.id = st.coach_id
		WHERE ss.schedule_id = $1
		ORDER BY c.code, st.row_no, st.col_no`, scheduleID)
	if err != nil {
		return SeatMap{}, err
	}
	defer rows.Close()

	coaches := make([]Coach, 0, 4)
	coachIndex := map[uuid.UUID]int{}
	summary := SeatSummary{}
	now := time.Now()

	for rows.Next() {
		var coach Coach
		var seat Seat
		var rawStatus string
		var holdExpiresAt *time.Time

		if err := rows.Scan(
			&coach.ID, &coach.Code, &coach.Class, &coach.Rows, &coach.Cols, &coach.AisleAfter,
			&seat.ID, &seat.Number, &seat.Row, &seat.Col, &seat.Position,
			&rawStatus, &holdExpiresAt,
		); err != nil {
			return SeatMap{}, err
		}

		// Expired holds are shown as available immediately instead of waiting
		// for the reaper tick; the DB row is reclaimed by the worker shortly.
		seat.Status = SeatStatus(rawStatus)
		if seat.Status == SeatHeld && (holdExpiresAt == nil || !holdExpiresAt.After(now)) {
			seat.Status = SeatAvailable
		}
		if seat.Status == SeatHeld && holdExpiresAt != nil {
			seat.HoldExpiresAt = holdExpiresAt
		}

		switch seat.Status {
		case SeatAvailable:
			summary.Available++
		case SeatHeld:
			summary.Held++
		case SeatBooked:
			summary.Booked++
		}
		summary.Total++

		idx, ok := coachIndex[coach.ID]
		if !ok {
			coach.Seats = make([]Seat, 0, coach.Rows*coach.Cols)
			coaches = append(coaches, coach)
			idx = len(coaches) - 1
			coachIndex[coach.ID] = idx
		}
		coaches[idx].Seats = append(coaches[idx].Seats, seat)
	}
	if err := rows.Err(); err != nil {
		return SeatMap{}, err
	}

	return SeatMap{Schedule: sched, Coaches: coaches, Summary: summary}, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSchedule(row rowScanner) (Schedule, error) {
	var s Schedule
	departureAt := time.Time{}
	arrivalAt := time.Time{}
	err := row.Scan(
		&s.ID, &departureAt, &arrivalAt, &s.Price, &s.TotalSeats,
		&s.Train.Code, &s.Train.Name, &s.Train.Class,
		&s.Origin.Code, &s.Origin.Name, &s.Origin.City,
		&s.Destination.Code, &s.Destination.Name, &s.Destination.City,
		&s.AvailableSeats,
	)
	if err != nil {
		return Schedule{}, err
	}
	s.DepartureAt = departureAt
	s.ArrivalAt = arrivalAt
	s.DurationMinutes = int(arrivalAt.Sub(departureAt).Minutes())
	return s, nil
}
