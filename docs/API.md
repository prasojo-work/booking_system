# Jalur API

Base URL: `http://localhost:8080/api/v1` (local) · all timestamps are RFC 3339 with
timezone information, dates in requests use `YYYY-MM-DD` in `Asia/Jakarta`.

## Response envelope

Success:

```json
{ "data": { }, "meta": { } }
```

Error:

```json
{
  "error": {
    "code": "SEAT_TAKEN",
    "message": "Kursi ini sedang ditahan penumpang lain. Pilih kursi lain.",
    "details": null
  }
}
```

Common status codes:

| Status | Meaning |
|---|---|
| 200 | OK |
| 201 | Created (register, booking) |
| 400 | Invalid body / query |
| 401 | Missing or invalid JWT / callback token |
| 404 | Resource not found |
| 409 | State conflict (seat taken, already paid, booking expired) |
| 422 | Validation failure (amount mismatch, departure too close) |
| 429 | Per-IP rate limit |
| 502 | Upstream payment provider failure |

Error codes: `SEAT_TAKEN`, `SEAT_NOT_IN_SCHEDULE`, `SCHEDULE_DEPARTED`,
`BOOKING_EXPIRED`, `BOOKING_ALREADY_PAID`, `PAYMENT_NOT_CREATED`,
`AMOUNT_MISMATCH`, `INVALID_CALLBACK_TOKEN`, `INVALID_CREDENTIALS`,
`EMAIL_TAKEN`, `INVALID_TOKEN`, `RATE_LIMITED`, …

## Auth

### `POST /auth/register`

```json
{ "name": "Rani Pratiwi", "email": "rani@example.com", "password": "rahasia123" }
```

Response `201`:

```json
{
  "data": {
    "token": "eyJ...",
    "user": { "id": "uuid", "name": "Rani Pratiwi", "email": "rani@example.com", "created_at": "..." }
  }
}
```

### `POST /auth/login`

```json
{ "email": "demo@jalur.id", "password": "demo1234" }
```

Returns the same shape as register.

### `GET /auth/me` (auth)

```json
{ "data": { "user": { "id": "…", "name": "…", "email": "…" } } }
```

Send `Authorization: Bearer <token>` on every protected request.

## Stations

### `GET /stations`

```json
{
  "data": [
    { "id": "uuid", "code": "GMR", "name": "Gambir", "city": "Jakarta" }
  ]
}
```

## Schedules

### `GET /schedules?origin=GMR&destination=BDG&date=2026-12-14&class=executive&sort=price`

| Param | Required | Notes |
|---|---|---|
| `origin` | yes | Station code |
| `destination` | yes | Station code |
| `date` | no | Defaults to today (API). Web defaults to tomorrow. |
| `class` | no | `executive`, `business`, `economy` |
| `sort` | no | `departure` (default), `price`, `duration` |

`available_seats` excludes seats that are booked or whose hold is still active.

```json
{
  "data": [
    {
      "id": "uuid",
      "departure_at": "2026-12-14T06:30:00+07:00",
      "arrival_at": "2026-12-14T09:30:00+07:00",
      "duration_minutes": 180,
      "price": 250000,
      "train": { "code": "ARPAR", "name": "Argo Parahyangan", "class": "executive" },
      "origin": { "code": "GMR", "name": "Gambir", "city": "Jakarta" },
      "destination": { "code": "BDG", "name": "Bandung", "city": "Bandung" },
      "available_seats": 70,
      "total_seats": 80
    }
  ],
  "meta": { "count": 1, "date": "2026-12-14", "origin": "GMR", "destination": "BDG" }
}
```

### `GET /schedules/:id`

Single schedule in the same shape as above.

### `GET /schedules/:id/seats`

Full coach layout for the seat map.

```json
{
  "data": {
    "schedule": { "...": "..." },
    "coaches": [
      {
        "id": "uuid",
        "code": "EKS-1",
        "class": "executive",
        "rows": 10,
        "cols": 4,
        "aisle_after": 2,
        "seats": [
          {
            "id": "uuid",
            "number": "1A",
            "row": 1,
            "col": 1,
            "position": "window",
            "status": "booked"
          }
        ]
      }
    ],
    "summary": { "available": 70, "held": 0, "booked": 10, "total": 80 }
  }
}
```

Expired holds are reported as `available` immediately; the reaper
materialises the change in the database shortly after.

## Bookings

All booking endpoints require `Authorization: Bearer <token>` and operate only on
the caller's bookings (404 otherwise).

### `POST /bookings`

Holds a seat and creates a pending booking. This is the critical endpoint.

```json
{
  "schedule_id": "uuid",
  "seat_id": "uuid",
  "passenger": { "name": "Rani Pratiwi", "id_number": "3171019876543210" }
}
```

Response `201` with the booking aggregate:

```json
{
  "data": {
    "id": "uuid",
    "code": "JLR-LSJUJ6",
    "status": "pending",
    "total_price": 250000,
    "expires_at": "2026-12-14T10:46:00+07:00",
    "schedule": { "...": "..." },
    "seat": { "id": "uuid", "number": "3C", "coach": "EKS-1", "class": "executive" },
    "passenger": { "name": "Rani Pratiwi", "id_number": "3171019876543210" }
  }
}
```

Conflict `409`:

```json
{ "error": { "code": "SEAT_TAKEN", "message": "Kursi ini sedang ditahan penumpang lain. Pilih kursi lain." } }
```

### `GET /bookings?limit=50`

List the caller's bookings, newest first.

### `GET /bookings/:id`

Booking aggregate including the latest `payment` and `ticket` when present.

### `POST /bookings/:id/cancel`

- Pending: releases the seat, expires the pending payment, marks the booking
  `cancelled`.
- Paid: requests a refund from the provider, releases the seat, invalidates the
  ticket, marks the booking `cancelled`. Only possible before departure.

## Payments

### `POST /bookings/:id/pay`

Creates or reuses the active invoice. Idempotent: repeated calls return the same
pending invoice while it is still valid.

```json
{
  "data": {
    "id": "uuid",
    "provider": "mock",
    "status": "pending",
    "provider_ref": "mockinv-...",
    "invoice_url": "http://localhost:3000/payment/<booking-id>?mock=1",
    "amount": 250000,
    "expires_at": "2026-12-14T10:46:00+07:00"
  }
}
```

### `POST /bookings/:id/mock-pay` (mock mode only)

Settles the pending invoice exactly like a webhook. Returns `{ "paid": true }`.
Only exists when `PAYMENT_PROVIDER=mock`.

### `POST /webhooks/xendit`

Public route, authenticated by the `x-callback-token` header (not JWT).

```json
{
  "id": "xnd_invoice_id",
  "external_id": "JLR-LSJUJ6",
  "status": "PAID",
  "paid_amount": 250000,
  "payment_method": "QRIS",
  "paid_at": "2026-12-14T03:44:00.000Z"
}
```

- `PAID` / `SETTLED` settle the booking and issue the ticket.
- `EXPIRED` expires the pending payment.
- Duplicate events return `200` with `"duplicate": true`.
- Unknown invoice ids return `200` with `"ignored": true` (audited in
  `webhook_events`).
- Wrong token returns `401`.

## Tickets

### `GET /tickets/:code`

Public by unguessable code. Returns the e-ticket with route, passenger, seat,
booking status, validity, and a QR URL. The identity number is **masked** here
(e.g. `3171••••3210`); the authenticated booking endpoint still returns the full
value to its owner.

### `GET /tickets/:code/qr.png`

Returns a PNG QR code. The payload is the public ticket URL, so scanning it opens
the same ticket page.

## Operations

### `GET /healthz`

```json
{ "status": "ok", "service": "jalur-api" }
```

### `GET /readyz`

Checks Postgres (mandatory) and Redis (reported, not fatal):

```json
{ "status": "ok", "checks": { "postgres": true, "redis": true } }
```

## Rate limits

Per-IP token buckets, configurable via environment. Behind a platform proxy set
`TRUSTED_PROXIES` so the real client IP is used:

- auth: 20/min (burst 10)
- writes (create/cancel booking): 60/min (burst 20)
- payments: 30/min (burst 10)

The provided load test starts the API with much higher limits because all
requests originate from one host.
