package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/time/rate"

	"github.com/prasojo/jalur/backend/internal/shared/apperr"
	"github.com/prasojo/jalur/backend/internal/shared/httpx"
)

const RequestIDKey = "request_id"

// RequestID assigns a correlation id to every request and echoes it back.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-ID")
		if id == "" {
			id = uuid.NewString()
		}
		c.Set(RequestIDKey, id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}

// Logging emits one structured line per request. It also installs a child
// logger so handlers and the error helper can add context automatically.
func Logging(base *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		requestID := c.GetString(RequestIDKey)

		logger := base.With(
			"request_id", requestID,
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
		)
		c.Set("logger", logger)

		c.Next()

		attrs := []any{
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", c.ClientIP(),
		}
		if userID, ok := c.Get("user_id"); ok {
			attrs = append(attrs, "user_id", userID)
		}
		if len(c.Errors) > 0 {
			attrs = append(attrs, "errors", c.Errors.String())
		}
		if c.Writer.Status() >= 500 {
			logger.Error("request completed", attrs...)
			return
		}
		logger.Info("request completed", attrs...)
	}
}

// Recovery converts panics into the standard JSON error envelope.
func Recovery(base *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				base.Error("panic recovered",
					"panic", rec,
					"request_id", c.GetString(RequestIDKey),
					"stack", string(debug.Stack()),
				)
				if !c.Writer.Written() {
					c.AbortWithStatusJSON(http.StatusInternalServerError, httpx.ErrorResponse{
						Error: httpx.ErrorBody{
							Code:    "INTERNAL_ERROR",
							Message: "Terjadi kesalahan di server. Coba lagi sebentar.",
						},
					})
				} else {
					c.Abort()
				}
			}
		}()
		c.Next()
	}
}

// CORS allows the configured web origins to call the API with credentials.
func CORS(allowedOrigins []string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		allowed[strings.TrimSpace(origin)] = struct{}{}
	}
	allowAll := false
	for origin := range allowed {
		if origin == "*" {
			allowAll = true
		}
	}

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			_, ok := allowed[origin]
			switch {
			case allowAll:
				c.Header("Access-Control-Allow-Origin", "*")
			case ok:
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
				c.Header("Access-Control-Allow-Credentials", "true")
			}
			c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID, X-Callback-Token")
			c.Header("Access-Control-Max-Age", "86400")
		}

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// RateLimiter is a per-IP token bucket. It is intentionally in-memory: the API is
// expected to run a single replica for this project, and abuse protection can be
// moved to the edge (Vercel/Railway) when scaling horizontally.
type RateLimiter struct {
	mu        sync.Mutex
	buckets   map[string]*bucket
	limit     rate.Limit
	burst     int
	lastSweep time.Time
}

type bucket struct {
	limiter *rate.Limiter
	seen    time.Time
}

func NewRateLimiter(perMinute int, burst int) *RateLimiter {
	return &RateLimiter{
		buckets:   make(map[string]*bucket),
		limit:     rate.Limit(float64(perMinute) / 60.0),
		burst:     burst,
		lastSweep: time.Now(),
	}
}

// Middleware returns a handler bound to a named bucket, e.g. "auth" or "booking".
func (r *RateLimiter) Middleware(name string) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := name + ":" + c.ClientIP()
		now := time.Now()

		r.mu.Lock()
		if now.Sub(r.lastSweep) > 5*time.Minute {
			for k, b := range r.buckets {
				if now.Sub(b.seen) > 10*time.Minute {
					delete(r.buckets, k)
				}
			}
			r.lastSweep = now
		}
		b, ok := r.buckets[key]
		if !ok {
			b = &bucket{limiter: rate.NewLimiter(r.limit, r.burst)}
			r.buckets[key] = b
		}
		b.seen = now
		allowed := b.limiter.Allow()
		r.mu.Unlock()

		if !allowed {
			c.Header("Retry-After", fmt.Sprintf("%d", 60))
			httpx.Fail(c, apperr.TooManyRequests("RATE_LIMITED", "Terlalu banyak percobaan. Coba lagi sebentar."))
			return
		}
		c.Next()
	}
}
