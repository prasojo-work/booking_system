-- Jalur train booking — initial schema.
--
-- Design notes:
--   * schedule_seats is the inventory ledger: one row per physical seat per
--     schedule. It is the source of truth for availability and is protected by
--     SELECT ... FOR UPDATE inside the booking transaction.
--   * bookings owns the state machine: pending -> paid -> cancelled, or
--     pending -> expired when the hold TTL runs out.
--   * payments.provider_ref is UNIQUE so a provider invoice can never be
--     attached to two bookings, and webhook_events makes callbacks idempotent.

CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    name          text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE stations (
    id   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code text NOT NULL UNIQUE,
    name text NOT NULL,
    city text NOT NULL
);

CREATE TABLE trains (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code       text NOT NULL UNIQUE,
    name       text NOT NULL,
    class      text NOT NULL CHECK (class IN ('executive', 'business', 'economy')),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE coaches (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    train_id    uuid NOT NULL REFERENCES trains (id) ON DELETE CASCADE,
    code        text NOT NULL,
    class       text NOT NULL CHECK (class IN ('executive', 'business', 'economy')),
    rows        int  NOT NULL CHECK (rows > 0),
    cols        int  NOT NULL CHECK (cols BETWEEN 2 AND 6),
    aisle_after int  NOT NULL CHECK (aisle_after > 0 AND aisle_after < cols),
    UNIQUE (train_id, code)
);

CREATE TABLE seats (
    id       uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    coach_id uuid NOT NULL REFERENCES coaches (id) ON DELETE CASCADE,
    number   text NOT NULL,
    row_no   int  NOT NULL CHECK (row_no > 0),
    col_no   int  NOT NULL CHECK (col_no > 0),
    position text NOT NULL CHECK (position IN ('window', 'middle', 'aisle')),
    UNIQUE (coach_id, number),
    UNIQUE (coach_id, row_no, col_no)
);

CREATE TABLE schedules (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    train_id       uuid NOT NULL REFERENCES trains (id) ON DELETE CASCADE,
    origin_id      uuid NOT NULL REFERENCES stations (id),
    destination_id uuid NOT NULL REFERENCES stations (id),
    departure_at   timestamptz NOT NULL,
    arrival_at     timestamptz NOT NULL,
    price          bigint NOT NULL CHECK (price > 0),
    total_seats    int NOT NULL DEFAULT 0,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CHECK (arrival_at > departure_at),
    CHECK (origin_id <> destination_id),
    -- Makes the seed script idempotent: re-running it never duplicates a trip.
    UNIQUE (train_id, origin_id, destination_id, departure_at)
);

CREATE INDEX schedules_search_idx ON schedules (origin_id, destination_id, departure_at);

CREATE TABLE bookings (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code        text NOT NULL UNIQUE,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    schedule_id uuid NOT NULL REFERENCES schedules (id) ON DELETE RESTRICT,
    status      text NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending', 'paid', 'cancelled', 'expired')),
    total_price bigint NOT NULL CHECK (total_price >= 0),
    expires_at  timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    cancelled_at timestamptz
);

CREATE INDEX bookings_user_idx ON bookings (user_id, created_at DESC);
CREATE INDEX bookings_expiry_idx ON bookings (expires_at) WHERE status = 'pending';

CREATE TABLE passengers (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    booking_id  uuid NOT NULL UNIQUE REFERENCES bookings (id) ON DELETE CASCADE,
    seat_id     uuid NOT NULL REFERENCES seats (id),
    name        text NOT NULL,
    id_number   text NOT NULL
);

-- The inventory ledger. UNIQUE(schedule_id, seat_id) is what makes double
-- booking impossible even if the application-level lock is bypassed.
CREATE TABLE schedule_seats (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id    uuid NOT NULL REFERENCES schedules (id) ON DELETE CASCADE,
    seat_id        uuid NOT NULL REFERENCES seats (id) ON DELETE CASCADE,
    status         text NOT NULL DEFAULT 'available'
                   CHECK (status IN ('available', 'held', 'booked')),
    hold_expires_at timestamptz,
    booking_id     uuid REFERENCES bookings (id) ON DELETE SET NULL,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (schedule_id, seat_id),
    CHECK ((status = 'available' AND booking_id IS NULL) OR status <> 'available')
);

CREATE INDEX schedule_seats_schedule_idx ON schedule_seats (schedule_id, status);
CREATE INDEX schedule_seats_booking_idx ON schedule_seats (booking_id);
CREATE INDEX schedule_seats_held_idx ON schedule_seats (hold_expires_at)
    WHERE status = 'held';

CREATE TABLE payments (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    booking_id   uuid NOT NULL REFERENCES bookings (id) ON DELETE RESTRICT,
    provider     text NOT NULL CHECK (provider IN ('xendit', 'mock')),
    provider_ref text NOT NULL UNIQUE,
    invoice_url  text NOT NULL DEFAULT '',
    amount       bigint NOT NULL CHECK (amount > 0),
    status       text NOT NULL DEFAULT 'pending'
                 CHECK (status IN ('pending', 'paid', 'expired', 'failed', 'refunded')),
    paid_at      timestamptz,
    raw_payload  jsonb,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX payments_booking_idx ON payments (booking_id);

CREATE TABLE tickets (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    booking_id     uuid NOT NULL UNIQUE REFERENCES bookings (id) ON DELETE CASCADE,
    code           text NOT NULL UNIQUE,
    qr_payload     text NOT NULL,
    issued_at      timestamptz NOT NULL DEFAULT now(),
    invalidated_at timestamptz
);

-- Exactly-once processing of provider callbacks. The UNIQUE constraint is the
-- idempotency barrier: concurrent duplicates block on the insert and only one
-- transaction gets the row.
CREATE TABLE webhook_events (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    provider    text NOT NULL,
    event_key   text NOT NULL,
    payload     jsonb NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, event_key)
);
