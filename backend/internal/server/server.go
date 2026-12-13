package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/prasojo/jalur/backend/internal/auth"
	"github.com/prasojo/jalur/backend/internal/booking"
	"github.com/prasojo/jalur/backend/internal/payment"
	"github.com/prasojo/jalur/backend/internal/schedule"
	"github.com/prasojo/jalur/backend/internal/shared/cache"
	"github.com/prasojo/jalur/backend/internal/shared/config"
	"github.com/prasojo/jalur/backend/internal/shared/middleware"
	"github.com/prasojo/jalur/backend/internal/station"
	"github.com/prasojo/jalur/backend/internal/ticket"
)

type Deps struct {
	Config      *config.Config
	Logger      *slog.Logger
	Pool        *pgxpool.Pool
	Cache       *cache.Client
	Auth        *auth.Service
	AuthHandler *auth.Handler
	Station     *station.Handler
	Schedule    *schedule.Handler
	Booking     *booking.Handler
	Payment     *payment.Handler
	Ticket      *ticket.Handler
}

// New wires the HTTP layer. Routing is intentionally flat and explicit: it makes
// the public surface of the API obvious when reviewing the project.
func New(deps Deps) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	// By default no reverse proxy is trusted, so rate limiting keys on the real
	// peer address. Deployments behind a platform proxy must opt in explicitly
	// via TRUSTED_PROXIES, otherwise every user shares the proxy IP for limits.
	if len(deps.Config.TrustedProxies) > 0 {
		if err := router.SetTrustedProxies(deps.Config.TrustedProxies); err != nil {
			deps.Logger.Error("invalid TRUSTED_PROXIES; falling back to direct peer IP", "error", err)
			_ = router.SetTrustedProxies(nil)
		}
	} else {
		_ = router.SetTrustedProxies(nil)
	}
	router.HandleMethodNotAllowed = true

	router.Use(
		middleware.RequestID(),
		middleware.Logging(deps.Logger),
		middleware.Recovery(deps.Logger),
		middleware.CORS(deps.Config.CORSOrigins),
	)

	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "jalur-api"})
	})
	router.GET("/readyz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		dbOK := deps.Pool.Ping(ctx) == nil
		redisOK := deps.Cache != nil && deps.Cache.Ping(ctx) == nil
		status := http.StatusOK
		if !dbOK {
			// Database is the source of truth: without it the API is not ready.
			status = http.StatusServiceUnavailable
		}
		c.JSON(status, gin.H{
			"status": map[bool]string{true: "ok", false: "degraded"}[dbOK],
			"checks": gin.H{"postgres": dbOK, "redis": redisOK},
		})
	})

	authLimiter := middleware.NewRateLimiter(deps.Config.RateLimitAuthPerMin, deps.Config.RateLimitAuthBurst)
	writeLimiter := middleware.NewRateLimiter(deps.Config.RateLimitWritePerMin, deps.Config.RateLimitWriteBurst)
	paymentLimiter := middleware.NewRateLimiter(deps.Config.RateLimitPaymentPerMin, deps.Config.RateLimitPaymentBurst)

	api := router.Group("/api/v1")
	{
		api.POST("/auth/register", authLimiter.Middleware("auth"), deps.AuthHandler.Register)
		api.POST("/auth/login", authLimiter.Middleware("auth"), deps.AuthHandler.Login)
		api.GET("/auth/me", deps.Auth.RequireAuth(), deps.AuthHandler.Me)

		api.GET("/stations", deps.Station.List)
		api.GET("/schedules", deps.Schedule.Search)
		api.GET("/schedules/:id", deps.Schedule.Detail)
		api.GET("/schedules/:id/seats", deps.Schedule.Seats)

		api.GET("/tickets/:code", deps.Ticket.Get)
		api.GET("/tickets/:code/qr.png", deps.Ticket.QR)

		// Provider callback: authenticated by x-callback-token, not JWT.
		api.POST("/webhooks/xendit", deps.Payment.XenditCallback)
	}

	secured := api.Group("", deps.Auth.RequireAuth())
	{
		secured.POST("/bookings", writeLimiter.Middleware("booking"), deps.Booking.Create)
		secured.GET("/bookings", deps.Booking.List)
		secured.GET("/bookings/:id", deps.Booking.Get)
		secured.POST("/bookings/:id/cancel", writeLimiter.Middleware("booking"), deps.Booking.Cancel)
		secured.POST("/bookings/:id/pay", paymentLimiter.Middleware("payment"), deps.Payment.CreateInvoice)
		secured.POST("/bookings/:id/mock-pay", paymentLimiter.Middleware("payment"), deps.Payment.MockPay)
	}

	router.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
			"code":    "NOT_FOUND",
			"message": "Endpoint tidak ditemukan.",
		}})
	})
	router.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"error": gin.H{
			"code":    "METHOD_NOT_ALLOWED",
			"message": "Metode HTTP tidak didukung untuk endpoint ini.",
		}})
	})

	return router
}
