-- One active invoice per booking.
--
-- Two rapid "Bayar" clicks could otherwise race past the "is there a pending
-- payment?" check and create two Xendit invoices. The partial unique index turns
-- that race into a constraint violation, which the service treats as a signal to
-- return the invoice that already exists. Older invoices may be expired/refunded,
-- hence the partial predicate rather than a plain UNIQUE(booking_id).
CREATE UNIQUE INDEX payments_one_pending_per_booking
    ON payments (booking_id)
    WHERE status = 'pending';
