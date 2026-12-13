package cache

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// SeatLocker is layer 2 of the double-booking defence. It gives the API a fast,
// expiry-aware gate in front of the database:
//
//	SET seat:{schedule}:{seat} {owner} NX EX 900
//
// The multi-seat variant is implemented as a Lua script so acquiring N seats is
// all-or-nothing (otherwise a partial acquisition could leave phantom holds).
// Redis is explicitly *not* authoritative: if any call fails the caller falls
// back to the Postgres row lock.
type SeatLocker struct {
	rdb    *redis.Client
	ttl    time.Duration
	logger *slog.Logger
}

func NewSeatLocker(rdb *redis.Client, ttl time.Duration, logger *slog.Logger) *SeatLocker {
	return &SeatLocker{rdb: rdb, ttl: ttl, logger: logger}
}

// acquireScript only writes if every key is free, then applies the TTL to all of
// them. PX is used because the TTL is supplied in milliseconds.
const acquireScript = `
for i = 1, #KEYS do
	if redis.call('EXISTS', KEYS[i]) == 1 then
		return 0
	end
end
for i = 1, #KEYS do
	redis.call('SET', KEYS[i], ARGV[1], 'PX', ARGV[2])
end
return 1`

// releaseScript deletes only keys still owned by this caller, which prevents a
// slow transaction from releasing somebody else's freshly acquired hold.
const releaseScript = `
local released = 0
for i = 1, #KEYS do
	if redis.call('GET', KEYS[i]) == ARGV[1] then
		released = released + redis.call('DEL', KEYS[i])
	end
end
return released`

// Acquire tries to reserve every seat for owner. It returns (false, nil) when at
// least one seat is already reserved, and (false, err) when Redis itself is
// unavailable — in the latter case callers should proceed with the DB lock.
func (l *SeatLocker) Acquire(ctx context.Context, scheduleID uuid.UUID, seatIDs []uuid.UUID, owner string) (bool, error) {
	if l == nil || l.rdb == nil || len(seatIDs) == 0 {
		return false, fmt.Errorf("seat locker: no redis client")
	}
	keys := l.keys(scheduleID, seatIDs)
	res, err := l.rdb.Eval(ctx, acquireScript, keys, owner, l.ttl.Milliseconds()).Int()
	if err != nil {
		return false, err
	}
	return res == 1, nil
}

// Release is best effort; the keys also carry a TTL as a safety net.
func (l *SeatLocker) Release(ctx context.Context, scheduleID uuid.UUID, seatIDs []uuid.UUID, owner string) {
	if l == nil || l.rdb == nil || len(seatIDs) == 0 {
		return
	}
	if err := l.rdb.Eval(ctx, releaseScript, l.keys(scheduleID, seatIDs), owner).Err(); err != nil && l.logger != nil {
		l.logger.Debug("seat lock release failed", "error", err)
	}
}

// IsHeld powers the "someone else is looking at this seat" hint in the API.
func (l *SeatLocker) IsHeld(ctx context.Context, scheduleID, seatID uuid.UUID) (bool, error) {
	if l == nil || l.rdb == nil {
		return false, fmt.Errorf("seat locker: no redis client")
	}
	n, err := l.rdb.Exists(ctx, seatKey(scheduleID, seatID)).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (l *SeatLocker) keys(scheduleID uuid.UUID, seatIDs []uuid.UUID) []string {
	keys := make([]string, 0, len(seatIDs))
	for _, seatID := range seatIDs {
		keys = append(keys, seatKey(scheduleID, seatID))
	}
	// Sorted keys keep the Lua script deterministic when multiple seats are
	// acquired at once and make logs easier to compare.
	sort.Strings(keys)
	return keys
}

func seatKey(scheduleID, seatID uuid.UUID) string {
	return "seat:" + scheduleID.String() + ":" + seatID.String()
}
