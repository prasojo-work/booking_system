package booking_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/prasojo/jalur/backend/internal/booking"
	"github.com/prasojo/jalur/backend/internal/shared/apperr"
	"github.com/prasojo/jalur/backend/internal/shared/cache"
	"github.com/prasojo/jalur/backend/internal/testutil"
)

func newService(env *testutil.Env, ttl time.Duration, locker *cache.SeatLocker) *booking.Service {
	return booking.NewService(
		booking.NewRepository(env.Pool),
		env.Pool,
		locker,
		nil,
		ttl,
		"http://localhost:8080",
		env.Logger,
	)
}

func request(fixture testutil.Fixture, seat int) booking.CreateRequest {
	return booking.CreateRequest{
		ScheduleID: fixture.ScheduleID,
		SeatID:     fixture.SeatIDs[seat],
		Passenger: booking.PassengerRequest{
			Name:     "Penumpang Uji",
			IDNumber: "3171012345670001",
		},
	}
}

// TestConcurrentHoldExactlyOneWinner is the headline correctness test: 100
// parallel requests for the same seat must yield one booking and 99 conflicts.
func TestConcurrentHoldExactlyOneWinner(t *testing.T) {
	env := testutil.Setup(t)
	fixture := env.NewFixture(t, 4)
	locker := cache.NewSeatLocker(env.Cache.Raw(), time.Minute, env.Logger)
	svc := newService(env, time.Minute, locker)

	req := request(fixture, 0)
	const attempts = 100
	users := make([]uuid.UUID, attempts)
	for i := range users {
		users[i] = env.NewUser(t, "concurrency")
	}

	ctx := context.Background()
	start := make(chan struct{})
	errs := make(chan error, attempts)
	var wg sync.WaitGroup
	wg.Add(attempts)
	for i := 0; i < attempts; i++ {
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := svc.Create(ctx, users[i], req)
			errs <- err
		}(i)
	}
	close(start)
	wg.Wait()
	close(errs)

	success, conflicts := 0, 0
	for err := range errs {
		if err == nil {
			success++
			continue
		}
		appErr, ok := apperr.As(err)
		require.Truef(t, ok, "expected a typed API error, got %v", err)
		require.Equalf(t, "SEAT_TAKEN", appErr.Code, "unexpected error: %v", err)
		conflicts++
	}

	require.Equal(t, 1, success, "exactly one request must win the seat")
	require.Equal(t, attempts-1, conflicts, "every other request must receive 409 SEAT_TAKEN")

	var status string
	var bookingID uuid.UUID
	require.NoError(t, env.Pool.QueryRow(context.Background(), `
		SELECT status, booking_id FROM schedule_seats
		WHERE schedule_id = $1 AND seat_id = $2`,
		fixture.ScheduleID, fixture.SeatIDs[0],
	).Scan(&status, &bookingID))
	require.Equal(t, "held", status)
	require.NotEqual(t, uuid.Nil, bookingID, "winning hold must be linked to a booking")

	var bookingCount int
	require.NoError(t, env.Pool.QueryRow(context.Background(), `
		SELECT count(*) FROM bookings WHERE schedule_id = $1`, fixture.ScheduleID,
	).Scan(&bookingCount))
	require.Equal(t, 1, bookingCount, "losers must roll back their booking rows")
}

// TestConcurrentHoldWithoutRedis proves the DB row lock is sufficient on its
// own: with no cache client at all, 50 racers still produce exactly one winner.
func TestConcurrentHoldWithoutRedis(t *testing.T) {
	env := testutil.Setup(t)
	fixture := env.NewFixture(t, 4)

	// A nil Redis client makes SeatLocker.Acquire return an error, which the
	// service treats as "cache unavailable, use Postgres".
	locker := cache.NewSeatLocker(nil, time.Minute, env.Logger)
	svc := newService(env, time.Minute, locker)

	req := request(fixture, 0)
	const attempts = 50
	users := make([]uuid.UUID, attempts)
	for i := range users {
		users[i] = env.NewUser(t, "no-redis")
	}

	ctx := context.Background()
	start := make(chan struct{})
	errs := make(chan error, attempts)
	var wg sync.WaitGroup
	wg.Add(attempts)
	for i := 0; i < attempts; i++ {
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := svc.Create(ctx, users[i], req)
			errs <- err
		}(i)
	}
	close(start)
	wg.Wait()
	close(errs)

	success := 0
	for err := range errs {
		if err == nil {
			success++
			continue
		}
		appErr, ok := apperr.As(err)
		require.True(t, ok, "unexpected error type: %v", err)
		require.Equal(t, "SEAT_TAKEN", appErr.Code)
	}
	require.Equal(t, 1, success, "Postgres alone must prevent double booking")
}

// TestExpiryReleasesSeat verifies the reaper path end to end: a hold that is not
// paid within the TTL becomes expired, its seat is released, and another
// passenger can book it.
func TestExpiryReleasesSeat(t *testing.T) {
	env := testutil.Setup(t)
	fixture := env.NewFixture(t, 4)
	ttl := 400 * time.Millisecond

	locker := cache.NewSeatLocker(env.Cache.Raw(), ttl, env.Logger)
	svc := newService(env, ttl, locker)
	req1 := request(fixture, 1)

	firstUser := env.NewUser(t, "expiry")
	first, err := svc.Create(context.Background(), firstUser, req1)
	require.NoError(t, err)
	require.Equal(t, "pending", first.Status)

	time.Sleep(500 * time.Millisecond)

	expired, err := svc.ExpireDue(context.Background())
	require.NoError(t, err)
	require.GreaterOrEqual(t, expired, 1, "at least the stale hold must be expired")

	var status string
	require.NoError(t, env.Pool.QueryRow(context.Background(), `
		SELECT status FROM bookings WHERE id = $1`, first.ID).Scan(&status))
	require.Equal(t, "expired", status)

	var seatStatus string
	var seatBookingID uuid.UUID
	require.NoError(t, env.Pool.QueryRow(context.Background(), `
		SELECT status, COALESCE(booking_id, '00000000-0000-0000-0000-000000000000'::uuid)
		FROM schedule_seats WHERE schedule_id = $1 AND seat_id = $2`,
		fixture.ScheduleID, fixture.SeatIDs[1],
	).Scan(&seatStatus, &seatBookingID))
	require.Equal(t, "available", seatStatus)
	require.Equal(t, uuid.Nil, seatBookingID)

	secondUser := env.NewUser(t, "expiry")
	second, err := svc.Create(context.Background(), secondUser, req1)
	require.NoError(t, err, "the released seat must be bookable again")
	require.Equal(t, "pending", second.Status)
}

// TestStaleRedisLockIsReconciled simulates a crashed request that set the Redis
// key but never committed the DB row. The API must check the source of truth and
// allow the seat to be booked rather than rejecting it for the whole TTL.
func TestStaleRedisLockIsReconciled(t *testing.T) {
	env := testutil.Setup(t)
	fixture := env.NewFixture(t, 4)
	locker := cache.NewSeatLocker(env.Cache.Raw(), time.Minute, env.Logger)
	svc := newService(env, time.Minute, locker)

	ctx := context.Background()
	key := fmt.Sprintf("seat:%s:%s", fixture.ScheduleID, fixture.SeatIDs[0])
	require.NoError(t, env.Cache.Raw().Set(ctx, key, "crashed-request", 5*time.Minute).Err())
	t.Cleanup(func() { _ = env.Cache.Raw().Del(context.Background(), key).Err() })

	booking, err := svc.Create(ctx, env.NewUser(t, "stale-redis"), request(fixture, 0))
	require.NoError(t, err, "a stale Redis key must not block an available seat")
	require.Equal(t, "pending", booking.Status)
}

// TestDoubleBookingWhenHoldExpiredLazily ensures an expired hold is reclaimed by
// the booking path itself even if the reaper has not run yet.
func TestDoubleBookingWhenHoldExpiredLazily(t *testing.T) {
	env := testutil.Setup(t)
	fixture := env.NewFixture(t, 4)
	ttl := 300 * time.Millisecond

	locker := cache.NewSeatLocker(env.Cache.Raw(), ttl, env.Logger)
	svc := newService(env, ttl, locker)
	req2 := request(fixture, 2)

	first, err := svc.Create(context.Background(), env.NewUser(t, "lazy"), req2)
	require.NoError(t, err)

	time.Sleep(400 * time.Millisecond)

	second, err := svc.Create(context.Background(), env.NewUser(t, "lazy"), req2)
	require.NoError(t, err, "an expired hold must be reclaimed even without a reaper tick")

	var firstStatus, secondStatus string
	require.NoError(t, env.Pool.QueryRow(context.Background(), `SELECT status FROM bookings WHERE id=$1`, first.ID).Scan(&firstStatus))
	require.NoError(t, env.Pool.QueryRow(context.Background(), `SELECT status FROM bookings WHERE id=$1`, second.ID).Scan(&secondStatus))
	require.Equal(t, "expired", firstStatus)
	require.Equal(t, "pending", secondStatus)
}
