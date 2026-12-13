# ADR 0003 — Payment provider abstraction and offline demo mode

- **Status:** Accepted
- **Date:** 2026-12-13
- **Deciders:** Backend

## Context

The project must be runnable by a reviewer without a Xendit account or API keys,
while still demonstrating a real gateway integration. Hard-coding Xendit into the
booking flow would make local demos, CI, and screenshots depend on external
credentials and a public webhook URL.

## Decision

Define a narrow provider interface and select the implementation from
`PAYMENT_PROVIDER`:

```go
type Provider interface {
    Name() string
    CreateInvoice(ctx, InvoiceRequest) (Invoice, error)
    Refund(ctx, RefundRequest) error
}
```

- `PAYMENT_PROVIDER=xendit` uses the real Invoice API (`POST /v2/invoices`) and
  refund API with the secret key from the environment. Callbacks are verified
  with `XENDIT_CALLBACK_TOKEN`.
- `PAYMENT_PROVIDER=mock` (default) creates a local invoice whose URL points at
  the app's payment page. The page exposes a **"Simulasikan pembayaran"** button
  that calls `POST /bookings/:id/mock-pay`; the endpoint is only registered for
  mock mode, requires an authenticated owner, and runs the same settlement path
  as the webhook.
- Both implementations return the same domain shape (`provider_ref`,
  `invoice_url`, amount, expiry), so the booking and ticket code does not know
  which gateway is in use.

## Security notes

- The mock endpoint is not a bypass: it requires a valid JWT, the booking must
  belong to that user, and the booking must have a pending invoice. It does not
  exist when the provider is Xendit.
- Callback token verification happens before any parsing or database work.
- Amounts are compared with the booking total before a ticket is issued.
- In production, the API refuses to boot with the example JWT secret or the
  example Xendit callback token (`config.validate`).

## Consequences

**Positive**

- The full flow (search → hold → pay → ticket) works offline and in CI.
- Swapping providers is a configuration change, not a code change.
- Xendit-specific details are isolated to `internal/payment/xendit.go`.

**Negative / trade-offs**

- The mock provider is not a real payment; the demo must never be presented as
  charging money.
- The Xendit refund call is a thin integration and has not been exercised against
  live production credentials in this repository. Sandbox behaviour and API
  versioning should be re-verified before real use.
- Refund reconciliation for failed provider calls is manual by design (see ADR
  0002).
