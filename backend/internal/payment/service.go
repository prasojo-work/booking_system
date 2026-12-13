package payment

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/prasojo/jalur/backend/internal/shared/apperr"
	"github.com/prasojo/jalur/backend/internal/shared/database"
	"github.com/prasojo/jalur/backend/internal/ticket"
)

type DTO struct {
	ID          uuid.UUID  `json:"id"`
	Provider    string     `json:"provider"`
	Status      string     `json:"status"`
	ProviderRef string     `json:"provider_ref"`
	InvoiceURL  string     `json:"invoice_url"`
	Amount      int64      `json:"amount"`
	ExpiresAt   time.Time  `json:"expires_at"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
}

type Service struct {
	pool          *pgxpool.Pool
	provider      Provider
	tickets       *ticket.Service
	publicWebURL  string
	callbackToken string
	logger        *slog.Logger
}

func NewService(
	pool *pgxpool.Pool,
	provider Provider,
	tickets *ticket.Service,
	publicWebURL string,
	callbackToken string,
	logger *slog.Logger,
) *Service {
	return &Service{
		pool:          pool,
		provider:      provider,
		tickets:       tickets,
		publicWebURL:  strings.TrimRight(publicWebURL, "/"),
		callbackToken: callbackToken,
		logger:        logger,
	}
}

func (s *Service) ProviderName() string { return s.provider.Name() }

type bookingPaymentInfo struct {
	ID          uuid.UUID
	Code        string
	Status      string
	TotalPrice  int64
	ExpiresAt   time.Time
	DepartureAt time.Time
	UserName    string
	UserEmail   string
	TrainName   string
	OriginCity  string
	DestCity    string
}

func (s *Service) loadBooking(ctx context.Context, bookingID, userID uuid.UUID) (bookingPaymentInfo, error) {
	var info bookingPaymentInfo
	err := s.pool.QueryRow(ctx, `
		SELECT b.id, b.code, b.status, b.total_price, b.expires_at, s.departure_at,
		       u.name, u.email, t.name, o.city, d.city
		FROM bookings b
		JOIN schedules s ON s.id = b.schedule_id
		JOIN users u     ON u.id = b.user_id
		JOIN trains t    ON t.id = s.train_id
		JOIN stations o  ON o.id = s.origin_id
		JOIN stations d  ON d.id = s.destination_id
		WHERE b.id = $1 AND b.user_id = $2`, bookingID, userID,
	).Scan(
		&info.ID, &info.Code, &info.Status, &info.TotalPrice, &info.ExpiresAt, &info.DepartureAt,
		&info.UserName, &info.UserEmail, &info.TrainName, &info.OriginCity, &info.DestCity,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return bookingPaymentInfo{}, apperr.NotFound("BOOKING_NOT_FOUND", "Pesanan tidak ditemukan.")
	}
	if err != nil {
		return bookingPaymentInfo{}, apperr.Internal(err)
	}
	return info, nil
}

// CreateInvoice creates (or reuses) the invoice for a pending booking. The
// partial unique index on pending payments makes concurrent clicks safe: only
// one invoice row can exist, so the API is effectively idempotent per booking.
func (s *Service) CreateInvoice(ctx context.Context, userID, bookingID uuid.UUID) (DTO, error) {
	info, err := s.loadBooking(ctx, bookingID, userID)
	if err != nil {
		return DTO{}, err
	}
	switch info.Status {
	case "paid":
		return DTO{}, apperr.Conflict("BOOKING_ALREADY_PAID", "Pesanan ini sudah dibayar.")
	case "pending":
	default:
		return DTO{}, apperr.Conflict("BOOKING_NOT_PAYABLE", "Pesanan ini tidak bisa dibayar lagi.")
	}
	if !info.ExpiresAt.After(time.Now()) {
		return DTO{}, apperr.Conflict("BOOKING_EXPIRED", "Batas waktu pembayaran sudah habis. Silakan pesan ulang.")
	}

	if existing, ok, err := s.pendingPayment(ctx, bookingID, info.ExpiresAt); err != nil {
		return DTO{}, err
	} else if ok {
		return existing, nil
	}

	description := fmt.Sprintf("Tiket %s %s → %s (%s)", info.TrainName, info.OriginCity, info.DestCity, info.Code)
	if len(description) > 250 {
		description = description[:250]
	}

	invoice, err := s.provider.CreateInvoice(ctx, InvoiceRequest{
		BookingID:       bookingID,
		BookingCode:     info.Code,
		Amount:          info.TotalPrice,
		Description:     description,
		CustomerName:    info.UserName,
		CustomerEmail:   info.UserEmail,
		ExpiresAt:       info.ExpiresAt,
		SuccessRedirect: s.publicWebURL + "/payment/" + bookingID.String() + "?status=success",
		FailureRedirect: s.publicWebURL + "/payment/" + bookingID.String() + "?status=failed",
	})
	if err != nil {
		s.logger.Error("payment provider failed to create invoice", "error", err, "booking_id", bookingID)
		return DTO{}, apperr.New(http.StatusBadGateway, "PAYMENT_PROVIDER_ERROR",
			"Gagal membuat tagihan pembayaran. Coba lagi.").Wrap(err)
	}

	paymentID := uuid.New()
	_, err = s.pool.Exec(ctx, `
		INSERT INTO payments (id, booking_id, provider, provider_ref, invoice_url, amount, status, raw_payload)
		VALUES ($1, $2, $3, $4, $5, $6, 'pending', $7)`,
		paymentID, bookingID, s.provider.Name(), invoice.ID, invoice.URL, info.TotalPrice, string(invoice.Raw),
	)
	if err != nil {
		if database.IsUniqueViolation(err) {
			// A concurrent request won the race; return its invoice.
			if existing, ok, lookupErr := s.pendingPayment(ctx, bookingID, info.ExpiresAt); lookupErr == nil && ok {
				return existing, nil
			}
		}
		s.logger.Error("failed to persist payment", "error", err, "booking_id", bookingID)
		return DTO{}, apperr.Internal(err)
	}

	s.logger.Info("invoice created",
		"booking_id", bookingID, "payment_id", paymentID,
		"provider", s.provider.Name(), "provider_ref", invoice.ID)

	return DTO{
		ID:          paymentID,
		Provider:    s.provider.Name(),
		Status:      "pending",
		ProviderRef: invoice.ID,
		InvoiceURL:  invoice.URL,
		Amount:      info.TotalPrice,
		ExpiresAt:   info.ExpiresAt,
	}, nil
}

func (s *Service) pendingPayment(ctx context.Context, bookingID uuid.UUID, expiresAt time.Time) (DTO, bool, error) {
	var dto DTO
	var paidAt time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT id, provider, status, provider_ref, invoice_url, amount,
		       COALESCE(paid_at, to_timestamp(0))
		FROM payments
		WHERE booking_id = $1 AND status = 'pending'
		ORDER BY created_at DESC
		LIMIT 1`, bookingID,
	).Scan(&dto.ID, &dto.Provider, &dto.Status, &dto.ProviderRef, &dto.InvoiceURL, &dto.Amount, &paidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return DTO{}, false, nil
	}
	if err != nil {
		return DTO{}, false, apperr.Internal(err)
	}
	dto.ExpiresAt = expiresAt
	if paidAt.Unix() > 0 {
		dto.PaidAt = &paidAt
	}
	return dto, true, nil
}

// MockPay is only available when PAYMENT_PROVIDER=mock. It settles the pending
// invoice exactly like a webhook would, which keeps local demos fully offline.
func (s *Service) MockPay(ctx context.Context, userID, bookingID uuid.UUID) error {
	if s.provider.Name() != "mock" {
		return apperr.NotFound("MOCK_PAY_DISABLED", "Simulasi pembayaran hanya tersedia pada mode mock.")
	}
	info, err := s.loadBooking(ctx, bookingID, userID)
	if err != nil {
		return err
	}
	if info.Status == "paid" {
		return nil
	}
	if info.Status != "pending" {
		return apperr.Conflict("BOOKING_NOT_PAYABLE", "Pesanan ini tidak bisa dibayar lagi.")
	}

	var paymentRef string
	var payStatus string
	var amount int64
	err = s.pool.QueryRow(ctx, `
		SELECT provider_ref, status, amount
		FROM payments WHERE booking_id = $1
		ORDER BY created_at DESC LIMIT 1`, bookingID,
	).Scan(&paymentRef, &payStatus, &amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.Conflict("PAYMENT_NOT_CREATED", "Buat tagihan pembayaran terlebih dahulu.")
	}
	if err != nil {
		return apperr.Internal(err)
	}
	if payStatus == "paid" {
		return nil
	}
	if payStatus != "pending" {
		return apperr.Conflict("PAYMENT_NOT_PENDING", "Tagihan pembayaran ini sudah tidak aktif.")
	}

	late := false
	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		outcome, err := s.markPaidTx(ctx, tx, bookingID, paymentRef, amount, []byte(`{"provider":"mock","status":"PAID"}`))
		if err != nil {
			return err
		}
		late = outcome.LatePayment
		return nil
	})
	if err != nil {
		return err
	}
	if late {
		return apperr.Conflict("BOOKING_EXPIRED", "Batas waktu pesanan sudah habis; pembayaran akan direfund.")
	}
	return nil
}

// Refund refunds the latest paid payment of a booking. Calling it twice is safe:
// the payment is marked refunded and a repeat call is a no-op.
func (s *Service) Refund(ctx context.Context, bookingID uuid.UUID, reason string) error {
	var paymentID uuid.UUID
	var providerRef string
	var amount int64
	var status string
	err := s.pool.QueryRow(ctx, `
		SELECT id, provider_ref, amount, status
		FROM payments WHERE booking_id = $1
		ORDER BY created_at DESC LIMIT 1`, bookingID,
	).Scan(&paymentID, &providerRef, &amount, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.Conflict("PAYMENT_NOT_FOUND", "Tidak ada pembayaran untuk pesanan ini.")
	}
	if err != nil {
		return apperr.Internal(err)
	}
	if status == "refunded" {
		return nil
	}
	if status != "paid" {
		return apperr.Conflict("PAYMENT_NOT_PAID", "Pembayaran belum diterima, tidak ada yang perlu direfund.")
	}

	if err := s.provider.Refund(ctx, RefundRequest{
		InvoiceID:      providerRef,
		Amount:         amount,
		Reason:         reason,
		IdempotencyKey: "refund-" + paymentID.String(),
	}); err != nil {
		return err
	}

	if _, err := s.pool.Exec(ctx, `
		UPDATE payments SET status = 'refunded', updated_at = now()
		WHERE id = $1 AND status = 'paid'`, paymentID); err != nil {
		return apperr.Internal(err)
	}
	s.logger.Info("payment refunded", "booking_id", bookingID, "payment_id", paymentID, "amount", amount)
	return nil
}

type callbackPayload struct {
	ID            string `json:"id"`
	ExternalID    string `json:"external_id"`
	Status        string `json:"status"`
	PaidAmount    int64  `json:"paid_amount"`
	PaymentMethod string `json:"payment_method"`
	PaidAt        string `json:"paid_at"`
}

type CallbackResult struct {
	Duplicate   bool
	Ignored     bool
	LatePayment bool
}

type markOutcome struct {
	AlreadyPaid bool
	LatePayment bool
	Ticket      *ticket.Issued
}

// HandleXenditCallback verifies the callback token, records the event, and then
// applies it at most once. Event insert and state change share one transaction,
// so a duplicate callback either blocks on the unique index or sees 'paid' and
// exits without touching inventory.
func (s *Service) HandleXenditCallback(ctx context.Context, raw []byte, token string) (CallbackResult, error) {
	if subtle.ConstantTimeCompare([]byte(token), []byte(s.callbackToken)) != 1 {
		return CallbackResult{}, apperr.Unauthorized("INVALID_CALLBACK_TOKEN", "Token callback tidak valid.")
	}

	var payload callbackPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return CallbackResult{}, apperr.BadRequest("INVALID_CALLBACK", "Payload callback tidak valid.")
	}
	if payload.ID == "" || payload.Status == "" {
		return CallbackResult{}, apperr.BadRequest("INVALID_CALLBACK", "Payload callback tidak lengkap.")
	}

	eventKey := payload.ID + ":" + strings.ToUpper(payload.Status)
	result := CallbackResult{}
	var lateBookingID uuid.UUID

	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO webhook_events (provider, event_key, payload)
			VALUES ('xendit', $1, $2)
			ON CONFLICT (provider, event_key) DO NOTHING`,
			eventKey, string(raw))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			result.Duplicate = true
			return nil
		}

		var paymentID, bookingID uuid.UUID
		var amount int64
		var payStatus string
		err = tx.QueryRow(ctx, `
			SELECT id, booking_id, amount, status
			FROM payments
			WHERE provider_ref = $1
			FOR UPDATE`, payload.ID,
		).Scan(&paymentID, &bookingID, &amount, &payStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			// Unknown invoice: acknowledge so Xendit stops retrying, but keep the
			// event row for auditing.
			s.logger.Warn("webhook for unknown payment", "provider_ref", payload.ID, "status", payload.Status)
			result.Ignored = true
			return nil
		}
		if err != nil {
			return err
		}

		switch strings.ToUpper(payload.Status) {
		case "PAID", "SETTLED":
			if payStatus == "paid" || payStatus == "refunded" {
				return nil
			}
			if payload.PaidAmount > 0 && payload.PaidAmount != amount {
				return apperr.Unprocessable("AMOUNT_MISMATCH", "Nominal pembayaran tidak sesuai tagihan.")
			}
			outcome, err := s.markPaidTx(ctx, tx, bookingID, payload.ID, amount, raw)
			if err != nil {
				return err
			}
			result.LatePayment = outcome.LatePayment
			if outcome.LatePayment {
				lateBookingID = bookingID
			}
			if outcome.Ticket != nil {
				s.logger.Info("booking paid via webhook",
					"booking_id", bookingID, "payment_id", paymentID, "ticket_code", outcome.Ticket.Code)
			}
			return nil
		case "EXPIRED":
			_, err := tx.Exec(ctx, `
				UPDATE payments SET status = 'expired', updated_at = now()
				WHERE id = $1 AND status = 'pending'`, paymentID)
			return err
		default:
			s.logger.Info("ignoring webhook status", "status", payload.Status, "provider_ref", payload.ID)
			result.Ignored = true
			return nil
		}
	})
	if err != nil {
		return CallbackResult{}, err
	}

	if result.LatePayment && lateBookingID != uuid.Nil {
		// Money was captured after the hold was released. Refund asynchronously
		// (bounded context) so the webhook response is not blocked on the gateway.
		go func(bookingID uuid.UUID) {
			refundCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := s.Refund(refundCtx, bookingID, "late payment after hold expiry"); err != nil {
				s.logger.Error("late payment refund failed", "error", err, "booking_id", bookingID, "provider_ref", payload.ID)
			}
		}(lateBookingID)
	}

	return result, nil
}

// markPaidTx must be called with the payment row already locked. It confirms the
// seat hold, flips the booking to paid, and issues the e-ticket atomically.
func (s *Service) markPaidTx(ctx context.Context, tx pgx.Tx, bookingID uuid.UUID, providerRef string, paymentAmount int64, raw []byte) (markOutcome, error) {
	var status string
	var totalPrice int64
	err := tx.QueryRow(ctx, `
		SELECT status, total_price
		FROM bookings WHERE id = $1 FOR UPDATE`, bookingID,
	).Scan(&status, &totalPrice)
	if errors.Is(err, pgx.ErrNoRows) {
		return markOutcome{}, apperr.NotFound("BOOKING_NOT_FOUND", "Pesanan untuk pembayaran ini tidak ditemukan.")
	}
	if err != nil {
		return markOutcome{}, err
	}

	if status == "paid" {
		return markOutcome{AlreadyPaid: true}, nil
	}

	if paymentAmount != totalPrice {
		return markOutcome{}, apperr.Unprocessable("AMOUNT_MISMATCH", "Nominal pembayaran tidak sesuai dengan total pesanan.")
	}

	if status == "cancelled" || status == "expired" {
		if _, err := tx.Exec(ctx, `
			UPDATE payments SET status = 'paid', paid_at = now(), raw_payload = $2, updated_at = now()
			WHERE provider_ref = $1`, providerRef, string(raw)); err != nil {
			return markOutcome{}, err
		}
		return markOutcome{LatePayment: true}, nil
	}

	// Booking is pending: the seat must still be held by this booking.
	var inventoryID uuid.UUID
	var seatStatus string
	err = tx.QueryRow(ctx, `
		SELECT id, status FROM schedule_seats
		WHERE booking_id = $1
		FOR UPDATE`, bookingID,
	).Scan(&inventoryID, &seatStatus)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && seatStatus != "held") {
		// The hold was released (probably by the reaper) before the payment
		// landed. Capture the payment for auditing and refund it.
		if _, err := tx.Exec(ctx, `
			UPDATE bookings SET status = 'cancelled', cancelled_at = now(), updated_at = now()
			WHERE id = $1 AND status = 'pending'`, bookingID); err != nil {
			return markOutcome{}, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE payments SET status = 'paid', paid_at = now(), raw_payload = $2, updated_at = now()
			WHERE provider_ref = $1`, providerRef, string(raw)); err != nil {
			return markOutcome{}, err
		}
		return markOutcome{LatePayment: true}, nil
	}
	if err != nil {
		return markOutcome{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE schedule_seats
		SET status = 'booked', hold_expires_at = NULL, updated_at = now()
		WHERE id = $1`, inventoryID); err != nil {
		return markOutcome{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE bookings SET status = 'paid', updated_at = now()
		WHERE id = $1`, bookingID); err != nil {
		return markOutcome{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE payments
		SET status = 'paid', paid_at = now(), raw_payload = $2, updated_at = now()
		WHERE provider_ref = $1`, providerRef, string(raw)); err != nil {
		return markOutcome{}, err
	}

	issued, err := s.tickets.IssueTx(ctx, tx, bookingID)
	if err != nil {
		return markOutcome{}, err
	}
	return markOutcome{Ticket: &issued}, nil
}
