# ADR 0001 — Seat hold: PostgreSQL row lock + Redis gate

- **Status:** Accepted
- **Date:** 2026-12-13
- **Deciders:** Backend

## Context

A train seat is a finite resource scoped to one schedule. Two customers can tap the
same seat within the same millisecond. A naive `SELECT` then `UPDATE` is a
read-modify-write race and will eventually sell the same seat twice:

```go
// Broken: two concurrent requests both see "available".
seat := repo.Find(scheduleID, seatID)
if seat.Status == "available" {
    repo.Update(seat, "held")
}
```

The system also needs time-based holds. A held seat must return to inventory after
15 minutes even if the customer closes the tab and never pays.

## Decision

Use **defence in depth** with PostgreSQL as the single source of truth:

1. **Redis gate (fast path).** Before opening a transaction, acquire all seat keys
   atomically with a Lua script that behaves like `SET key owner NX PX 900000` for
   every seat. A partial acquisition is impossible.
2. **PostgreSQL row lock (correctness).** Inside the booking transaction, lock the
   inventory row with `SELECT ... FOR UPDATE`, verify it is still available, then
   move it to `held` and attach the booking id. Concurrent transactions queue on
   that row; the loser observes `held` and gets `409 SEAT_TAKEN`.
3. **Reaper (self-healing).** A worker every 30 seconds expires pending bookings
   whose `expires_at` has passed, releases their seats, and deletes the Redis keys.
   The hold path also reclaims an expired hold lazily if the reaper has not run yet.

Because the Redis key is set before the database transaction, a request that dies
mid-flight can leave a phantom key until its TTL expires. When Redis rejects an
acquisition, the API now checks `schedule_seats`. If Postgres says the seat is
actually available (or its hold already expired), the stale key is force-released
and acquisition is retried once. Keys acquired within the last 2 seconds are
treated as an in-flight transaction and rejected immediately, so this check does
not turn the Redis fast path into a database stampede. Postgres remains the final
arbiter, so this can never cause a double booking — it only prevents a false
15-minute lockout.

The `schedule_seats` table has `UNIQUE (schedule_id, seat_id)`, so even a bug that
bypasses the lock cannot create two inventory rows for the same seat.

A hold is represented as a `pending` booking; there is no separate holds table.
This keeps one state machine for expiry, payment, cancellation, and refund.

## Invariants

- One seat per schedule has exactly one row in `schedule_seats`.
- A seat may be `available`, `held`, or `booked`.
- A seat that is `held` is linked to exactly one pending booking.
- A booking can only move `pending → paid | expired | cancelled` and
  `paid → cancelled`. Workers use conditional `UPDATE ... WHERE status = ...`
  so only one actor can perform a transition.
- Payments only transition bookings that are still `pending`; a late payment is
  refunded instead of issuing a ticket (see ADR 0002).

## Consequences

**Positive**

- Correct under concurrency without relying on Redis availability.
- Holds expire without user or admin action.
- The critical section is a single indexed row, so throughput is predictable and
  lock waits are short (the query touches one row).

**Negative / trade-offs**

- Requires a background worker and operational visibility into it.
- Redis is an additional moving part. It is deliberately advisory: if it is down
  the API logs a warning and continues with the DB lock.
- `SELECT ... FOR UPDATE` serialises requests per seat. This is desirable, but a
  hot seat can make requests wait; the load test measures ~65–90 ms p95 for 100
  contenders.

## Alternatives considered

| Alternative | Why not |
|---|---|
| Redis-only lock (`SET NX`) | Redis is not durable/authoritative; a restart or eviction can lose a hold and double-book. |
| `SERIALIZABLE` isolation | Correct but heavier; retries required and conflict handling is less explicit. |
| Application mutex | Does not work across API replicas. |
| Unique partial index alone (`status='held'`) | Cannot express per-user ownership or time-based expiry cleanly. |
| Separate `holds` table | More state to reconcile; a hold is effectively an unpaid booking. |

## Evidence

- `internal/booking/hold_test.go` fires 100 concurrent holds for one seat and
  asserts exactly one success, 99 `SEAT_TAKEN`, and exactly one booking row.
- The same test with a nil Redis client (cache unavailable) still produces one
  winner, proving the database lock is sufficient on its own.
- `backend/cmd/loadtest` reproduces the result over HTTP and is wired into the
  README proof.
- Expiry tests use a 400 ms TTL, assert the reaper releases the seat, and book it
  again from a second account.
