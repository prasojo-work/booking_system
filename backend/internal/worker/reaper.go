// Package worker hosts background loops. The only job today is the seat hold
// reaper, but keeping it separate from HTTP wiring makes the lifecycle explicit.
package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/prasojo/jalur/backend/internal/shared/cache"
)

type Expirer interface {
	ExpireDue(ctx context.Context) (int, error)
}

// Reaper releases seats whose hold TTL has passed. It runs on every replica but
// takes a short Redis lock so only one replica does the work at a time. If Redis
// is down every replica runs; the conditional UPDATE inside ExpireDue guarantees
// that a booking is still expired exactly once.
type Reaper struct {
	expirer  Expirer
	cache    *cache.Client
	interval time.Duration
	logger   *slog.Logger
}

func NewReaper(expirer Expirer, cacheClient *cache.Client, interval time.Duration, logger *slog.Logger) *Reaper {
	return &Reaper{expirer: expirer, cache: cacheClient, interval: interval, logger: logger}
}

func (r *Reaper) Run(ctx context.Context) {
	// Expire anything that died while the process was restarting.
	r.tick(ctx)

	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			r.logger.Info("seat reaper stopped")
			return
		case <-ticker.C:
			r.tick(ctx)
		}
	}
}

func (r *Reaper) tick(ctx context.Context) {
	lockKey := "jalur:reaper:lock"
	lockToken := ""

	if r.cache != nil {
		lockCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		token, ok, err := r.cache.TryLock(lockCtx, lockKey, 2*r.interval)
		cancel()
		if err != nil {
			// Redis unavailable: all replicas may run. Correctness still holds.
			r.logger.Warn("reaper lock unavailable; running without distributed lock", "error", err)
		} else if !ok {
			return
		} else {
			lockToken = token
		}
	}

	if lockToken != "" {
		defer func() {
			unlockCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			r.cache.Unlock(unlockCtx, lockKey, lockToken)
		}()
	}

	start := time.Now()
	count, err := r.expirer.ExpireDue(ctx)
	if err != nil {
		r.logger.Error("seat reaper failed", "error", err)
		return
	}
	if count > 0 {
		r.logger.Info("seat reaper released expired holds",
			"bookings", count, "duration_ms", time.Since(start).Milliseconds())
	}
}
