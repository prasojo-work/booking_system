# ADR 0002 — Payment webhooks: exactly-once effects

- **Status:** Accepted
- **Date:** 2026-12-13
- **Deciders:** Backend

## Context

Xendit (and every serious payment provider) retries callbacks. A single payment
can produce `PAID`, then `SETTLED`, and the same event can arrive concurrently
when the provider retries due to a timeout. The handler must be idempotent:
a duplicated callback must never issue a second ticket, double-book a seat, or
flip a cancelled booking back to paid.

A second, subtler race exists between the payment and the hold reaper. The
customer may pay exactly as the 15-minute hold expires. If the reaper wins, the
seat is released and may be resold; if the payment wins, the seat is booked. The
system must never end up with one ticket and zero seats.

## Decision

Process callbacks inside a **single database transaction** that also records the
event:

```sql
BEGIN;
INSERT INTO webhook_events (provider, event_key, payload)
VALUES ('xendit', $1, $2)
ON CONFLICT (provider, event_key) DO NOTHING;   -- 0 rows => duplicate, stop
-- lock payment + booking rows, check amount, confirm seat still held,
-- move seat to booked, booking to paid, insert ticket
COMMIT;
```

- `event_key` is `invoice_id + ":" + status`.
- The unique constraint is the idempotency barrier. Concurrent duplicates block
  on the insert, then observe the conflict and return `200` without mutating
  anything.
- `payments.provider_ref` is globally unique, so one invoice cannot be attached
  to two bookings.
- A partial unique index (`payments_one_pending_per_booking`) guarantees one
  active invoice per booking even if the user double-clicks "Pay".
- The callback token is compared with `crypto/subtle.ConstantTimeCompare`.
- The paid amount is validated against the booking total before settling.
- If the booking is already `paid`, the handler is a no-op.
- If the booking was `expired`/`cancelled`, or its seat is no longer held, money
  is recorded and the payment is refunded asynchronously. **No ticket is issued.**

Ticket issuance itself is idempotent at the database level:
`INSERT ... ON CONFLICT (booking_id) DO UPDATE ... RETURNING`, so a replay is
harmless even if it reaches that code path.

## Consequences

**Positive**

- Exactly-once side effects without a distributed transaction with Xendit.
- Unknown invoices are acknowledged with 200 (to stop retries) but kept in
  `webhook_events` for auditing.
- Amount tampering cannot settle a booking.
- Late payments are handled explicitly and tested.

**Negative / trade-offs**

- A callback that fails mid-transaction rolls back the event row, so Xendit will
  retry — which is the desired behaviour.
- The asynchronous refund is best-effort; if the provider is down it must be
  reconciled. The payment remains `paid` and the logs flag the failure.
- `SETTLED` and `PAID` are treated as the same settlement moment; later lifecycle
  events are recorded but do not change the ticket.

## Evidence

- `TestWebhookIsIdempotent`: 25 concurrent identical callbacks → one processed,
  24 duplicates, exactly one ticket and one `webhook_events` row.
- `TestWebhookRejectsAmountMismatch`: a callback with a smaller amount leaves the
  booking pending and returns `422 AMOUNT_MISMATCH`.
- `TestLatePaymentIsRefunded`: after the reaper releases the seat, a paid
  callback produces a `LatePayment` outcome, no ticket, and a refund.
- `TestWebhookRejectsInvalidToken`: wrong callback token returns 401.
