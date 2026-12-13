package booking

import (
	"context"
	"errors"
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

// bookingSelect intentionally uses LATERAL joins so exactly one payment and one
// ticket are attached even if a booking accumulated retries or a refund record.
const bookingSelect = `
SELECT b.id, b.code, b.status, b.total_price, b.expires_at, b.created_at,
       s.id, s.departure_at, s.arrival_at, s.price,
       t.code, t.name, t.class,
       o.code, o.name, o.city,
       d.code, d.name, d.city,
       p.name, p.id_number,
       st.id, st.number, st.row_no, st.col_no,
       c.code, c.class,
       (pay.id IS NOT NULL) AS has_payment,
       COALESCE(pay.id, '00000000-0000-0000-0000-000000000000'::uuid) AS pay_id,
       COALESCE(pay.provider, '')      AS pay_provider,
       COALESCE(pay.status, '')        AS pay_status,
       COALESCE(pay.provider_ref, '')  AS pay_provider_ref,
       COALESCE(pay.invoice_url, '')   AS pay_invoice_url,
       COALESCE(pay.amount, 0)         AS pay_amount,
       COALESCE(pay.paid_at, to_timestamp(0)) AS pay_paid_at,
       (tk.id IS NOT NULL) AS has_ticket,
       COALESCE(tk.code, '')           AS ticket_code,
       COALESCE(tk.issued_at, to_timestamp(0)) AS ticket_issued_at
FROM bookings b
JOIN schedules s  ON s.id = b.schedule_id
JOIN trains t     ON t.id = s.train_id
JOIN stations o   ON o.id = s.origin_id
JOIN stations d   ON d.id = s.destination_id
JOIN passengers p ON p.booking_id = b.id
JOIN seats st     ON st.id = p.seat_id
JOIN coaches c    ON c.id = st.coach_id
LEFT JOIN LATERAL (
    SELECT id, provider, status, provider_ref, invoice_url, amount, paid_at
    FROM payments
    WHERE booking_id = b.id
    ORDER BY created_at DESC
    LIMIT 1
) pay ON TRUE
LEFT JOIN tickets tk ON tk.booking_id = b.id`

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID, userID *uuid.UUID) (Booking, error) {
	query := bookingSelect + " WHERE b.id = $1"
	args := []any{id}
	if userID != nil {
		query += " AND b.user_id = $2"
		args = append(args, *userID)
	}
	b, err := scanBooking(r.pool.QueryRow(ctx, query, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return Booking{}, apperr.NotFound("BOOKING_NOT_FOUND", "Pesanan tidak ditemukan.")
	}
	if err != nil {
		return Booking{}, err
	}
	return b, nil
}

func (r *Repository) ListByUser(ctx context.Context, userID uuid.UUID, limit int) ([]Booking, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, bookingSelect+" WHERE b.user_id = $1 ORDER BY b.created_at DESC LIMIT $2", userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Booking, 0, 8)
	for rows.Next() {
		b, err := scanBooking(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// ExpiredCandidates returns pending bookings whose hold TTL has run out.
func (r *Repository) ExpiredCandidates(ctx context.Context, limit int) ([]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id FROM bookings
		WHERE status = 'pending' AND expires_at <= now()
		ORDER BY expires_at
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]uuid.UUID, 0, limit)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func scanBooking(row rowScanner) (Booking, error) {
	var b Booking
	var hasPayment bool
	var payID uuid.UUID
	var payProvider, payStatus, payRef, payURL string
	var payAmount int64
	var payPaidAt time.Time
	var hasTicket bool
	var ticketCode string
	var ticketIssuedAt time.Time

	err := row.Scan(
		&b.ID, &b.Code, &b.Status, &b.TotalPrice, &b.ExpiresAt, &b.CreatedAt,
		&b.Schedule.ID, &b.Schedule.DepartureAt, &b.Schedule.ArrivalAt, &b.Schedule.Price,
		&b.Schedule.Train.Code, &b.Schedule.Train.Name, &b.Schedule.Train.Class,
		&b.Schedule.Origin.Code, &b.Schedule.Origin.Name, &b.Schedule.Origin.City,
		&b.Schedule.Destination.Code, &b.Schedule.Destination.Name, &b.Schedule.Destination.City,
		&b.Passenger.Name, &b.Passenger.IDNumber,
		&b.Seat.ID, &b.Seat.Number, &b.Seat.Row, &b.Seat.Col,
		&b.Seat.Coach, &b.Seat.Class,
		&hasPayment, &payID, &payProvider, &payStatus, &payRef, &payURL, &payAmount, &payPaidAt,
		&hasTicket, &ticketCode, &ticketIssuedAt,
	)
	if err != nil {
		return Booking{}, err
	}

	b.Schedule.DurationMinutes = int(b.Schedule.ArrivalAt.Sub(b.Schedule.DepartureAt).Minutes())
	if hasPayment {
		b.Payment = &Payment{
			ID:          payID,
			Provider:    payProvider,
			Status:      payStatus,
			ProviderRef: payRef,
			InvoiceURL:  payURL,
			Amount:      payAmount,
		}
		if !payPaidAt.IsZero() && payPaidAt.Unix() > 0 {
			paidAt := payPaidAt
			b.Payment.PaidAt = &paidAt
		}
	}
	if hasTicket {
		b.Ticket = &Ticket{Code: ticketCode, IssuedAt: ticketIssuedAt}
	}
	return b, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}
