package payment_test

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/prasojo/jalur/backend/internal/booking"
	"github.com/prasojo/jalur/backend/internal/payment"
	"github.com/prasojo/jalur/backend/internal/shared/apperr"
	"github.com/prasojo/jalur/backend/internal/shared/cache"
	"github.com/prasojo/jalur/backend/internal/testutil"
	"github.com/prasojo/jalur/backend/internal/ticket"
)

func setupServices(env *testutil.Env, ttl time.Duration) (*booking.Service, *payment.Service, *ticket.Service) {
	locker := cache.NewSeatLocker(env.Cache.Raw(), ttl, env.Logger)
	bookingSvc := booking.NewService(
		booking.NewRepository(env.Pool), env.Pool, locker, nil, ttl,
		"http://localhost:8080", env.Logger,
	)
	ticketSvc := ticket.NewService(env.Pool, "http://localhost:8080", "http://localhost:3000", env.Logger)
	paymentSvc := payment.NewService(
		env.Pool,
		payment.NewMockProvider("http://localhost:3000"),
		ticketSvc,
		"http://localhost:3000",
		"test-callback-token",
		env.Logger,
	)
	return bookingSvc, paymentSvc, ticketSvc
}

func newBooking(t *testing.T, env *testutil.Env, svc *booking.Service, fx testutil.Fixture, seat int) (booking.Booking, uuid.UUID) {
	t.Helper()
	userID := env.NewUser(t, "payment")
	b, err := svc.Create(context.Background(), userID, booking.CreateRequest{
		ScheduleID: fx.ScheduleID,
		SeatID:     fx.SeatIDs[seat],
		Passenger: booking.PassengerRequest{
			Name:     "Penumpang Bayar",
			IDNumber: "3171012345670009",
		},
	})
	require.NoError(t, err)
	return b, userID
}

// TestWebhookIsIdempotent fires the same Xendit callback 25 times in parallel.
// Exactly one must be processed; the rest must be recorded as duplicates.
func TestWebhookIsIdempotent(t *testing.T) {
	env := testutil.Setup(t)
	fx := env.NewFixture(t, 4)
	bookingSvc, paymentSvc, ticketSvc := setupServices(env, time.Minute)

	b, userID := newBooking(t, env, bookingSvc, fx, 0)
	dto, err := paymentSvc.CreateInvoice(context.Background(), userID, b.ID)
	require.NoError(t, err)
	require.NotEmpty(t, dto.ProviderRef)

	payload, err := json.Marshal(map[string]any{
		"id":          dto.ProviderRef,
		"external_id": b.Code,
		"status":      "PAID",
		"paid_amount": fx.Price,
		"paid_at":     time.Now().Format(time.RFC3339),
	})
	require.NoError(t, err)

	const callbacks = 25
	var processed, duplicates atomic.Int32
	errs := make(chan error, callbacks)
	var wg sync.WaitGroup
	wg.Add(callbacks)
	for i := 0; i < callbacks; i++ {
		go func() {
			defer wg.Done()
			res, err := paymentSvc.HandleXenditCallback(context.Background(), payload, "test-callback-token")
			if err != nil {
				errs <- err
				return
			}
			if res.Duplicate {
				duplicates.Add(1)
			} else {
				processed.Add(1)
			}
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Errorf("callback error: %v", err)
	}
	require.Equal(t, int32(1), processed.Load(), "exactly one callback may mutate the booking")
	require.Equal(t, int32(callbacks-1), duplicates.Load())

	var paymentStatus string
	var ticketCount, eventCount int
	require.NoError(t, env.Pool.QueryRow(context.Background(),
		`SELECT status FROM payments WHERE provider_ref = $1`, dto.ProviderRef).Scan(&paymentStatus))
	require.Equal(t, "paid", paymentStatus)
	require.NoError(t, env.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM tickets WHERE booking_id = $1`, b.ID).Scan(&ticketCount))
	require.Equal(t, 1, ticketCount)
	require.NoError(t, env.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM webhook_events WHERE event_key = $1`, dto.ProviderRef+":PAID").Scan(&eventCount))
	require.Equal(t, 1, eventCount)

	paid, err := bookingSvc.Get(context.Background(), b.ID, userID)
	require.NoError(t, err)
	require.Equal(t, "paid", paid.Status)
	require.NotNil(t, paid.Ticket)

	// The public ticket endpoint must never leak the full KTP/passport number.
	detail, err := ticketSvc.ByCode(context.Background(), paid.Ticket.Code)
	require.NoError(t, err)
	require.NotEqual(t, "3171012345670009", detail.Passenger.IDNumber)
	require.Contains(t, detail.Passenger.IDNumber, "••••")
}

func TestWebhookRejectsInvalidToken(t *testing.T) {
	env := testutil.Setup(t)
	_, paymentSvc, _ := setupServices(env, time.Minute)

	payload := []byte(`{"id":"inv_x","external_id":"JLR-XXXX","status":"PAID"}`)
	_, err := paymentSvc.HandleXenditCallback(context.Background(), payload, "wrong-token")
	require.Error(t, err)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, "INVALID_CALLBACK_TOKEN", appErr.Code)
}

func TestWebhookRejectsAmountMismatch(t *testing.T) {
	env := testutil.Setup(t)
	fx := env.NewFixture(t, 4)
	bookingSvc, paymentSvc, _ := setupServices(env, time.Minute)

	b, userID := newBooking(t, env, bookingSvc, fx, 1)
	dto, err := paymentSvc.CreateInvoice(context.Background(), userID, b.ID)
	require.NoError(t, err)

	payload, _ := json.Marshal(map[string]any{
		"id":          dto.ProviderRef,
		"external_id": b.Code,
		"status":      "PAID",
		"paid_amount": 1000, // far below the invoice
	})

	_, err = paymentSvc.HandleXenditCallback(context.Background(), payload, "test-callback-token")
	require.Error(t, err)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, "AMOUNT_MISMATCH", appErr.Code)

	var bookingStatus, paymentStatus string
	require.NoError(t, env.Pool.QueryRow(context.Background(),
		`SELECT status FROM bookings WHERE id = $1`, b.ID).Scan(&bookingStatus))
	require.Equal(t, "pending", bookingStatus, "a mismatched payment must not settle the booking")
	require.NoError(t, env.Pool.QueryRow(context.Background(),
		`SELECT status FROM payments WHERE provider_ref = $1`, dto.ProviderRef).Scan(&paymentStatus))
	require.Equal(t, "pending", paymentStatus)
}

// TestLatePaymentIsRefunded simulates the money-arrives-after-hold-expired race.
func TestLatePaymentIsRefunded(t *testing.T) {
	env := testutil.Setup(t)
	fx := env.NewFixture(t, 4)
	ttl := 400 * time.Millisecond
	bookingSvc, paymentSvc, _ := setupServices(env, ttl)

	b, userID := newBooking(t, env, bookingSvc, fx, 2)
	dto, err := paymentSvc.CreateInvoice(context.Background(), userID, b.ID)
	require.NoError(t, err)

	time.Sleep(500 * time.Millisecond)
	n, err := bookingSvc.ExpireDue(context.Background())
	require.NoError(t, err)
	require.GreaterOrEqual(t, n, 1)

	payload, _ := json.Marshal(map[string]any{
		"id":          dto.ProviderRef,
		"external_id": b.Code,
		"status":      "PAID",
		"paid_amount": fx.Price,
	})
	res, err := paymentSvc.HandleXenditCallback(context.Background(), payload, "test-callback-token")
	require.NoError(t, err)
	require.True(t, res.LatePayment, "payment after expiry must be flagged as late")

	paid, err := bookingSvc.Get(context.Background(), b.ID, userID)
	require.NoError(t, err)
	require.Equal(t, "expired", paid.Status, "the booking must stay expired")
	require.Nil(t, paid.Ticket, "a late payment must never issue a ticket")

	// The refund is best-effort and asynchronous; poll briefly.
	require.Eventually(t, func() bool {
		var status string
		if err := env.Pool.QueryRow(context.Background(),
			`SELECT status FROM payments WHERE provider_ref = $1`, dto.ProviderRef).Scan(&status); err != nil {
			return false
		}
		return status == "refunded"
	}, 5*time.Second, 100*time.Millisecond, "late payment must be refunded")
}
