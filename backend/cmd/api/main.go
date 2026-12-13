package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prasojo/jalur/backend/internal/auth"
	"github.com/prasojo/jalur/backend/internal/booking"
	"github.com/prasojo/jalur/backend/internal/payment"
	"github.com/prasojo/jalur/backend/internal/schedule"
	"github.com/prasojo/jalur/backend/internal/seed"
	"github.com/prasojo/jalur/backend/internal/server"
	"github.com/prasojo/jalur/backend/internal/shared/cache"
	"github.com/prasojo/jalur/backend/internal/shared/config"
	"github.com/prasojo/jalur/backend/internal/shared/database"
	"github.com/prasojo/jalur/backend/internal/station"
	"github.com/prasojo/jalur/backend/internal/ticket"
	"github.com/prasojo/jalur/backend/internal/worker"
	"github.com/prasojo/jalur/backend/migrations"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api stopped with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := newLogger(cfg.Env)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := database.WaitFor(ctx, pool, 20, time.Second); err != nil {
		return err
	}
	logger.Info("postgres connected")

	if cfg.AutoMigrate {
		applied, err := database.Migrate(ctx, pool, migrations.FS, logger)
		if err != nil {
			return err
		}
		if len(applied) == 0 {
			logger.Info("database schema up to date")
		}
	}

	if cfg.AutoSeed {
		stats, err := seed.Run(ctx, pool, seed.Options{
			Location:     cfg.Timezone,
			Occupancy:    cfg.SeedOccupancy,
			PublicWebURL: cfg.PublicWebURL,
			Logger:       logger,
		})
		if err != nil {
			return err
		}
		logger.Info("demo data ready", "stations", stats.Stations, "trains", stats.Trains, "booked_demo_seats", stats.Booked)
	}

	cacheClient, err := cache.New(ctx, cfg.RedisURL, logger)
	if err != nil {
		// A malformed URL is a configuration bug and should fail fast; a *down*
		// Redis does not, which is handled inside cache.New.
		return err
	}
	defer cacheClient.Close()

	var provider payment.Provider
	switch cfg.PaymentProvider {
	case "xendit":
		provider = payment.NewXenditProvider(cfg.XenditSecretKey, cfg.XenditBaseURL, logger)
		logger.Info("payment provider configured", "provider", "xendit")
	default:
		provider = payment.NewMockProvider(cfg.PublicWebURL)
		logger.Warn("payment provider configured", "provider", "mock", "hint", "set PAYMENT_PROVIDER=xendit for real invoices")
	}

	// Repositories
	authRepo := auth.NewRepository(pool)
	stationRepo := station.NewRepository(pool)
	scheduleRepo := schedule.NewRepository(pool)
	bookingRepo := booking.NewRepository(pool)

	// Services
	authService := auth.NewService(authRepo, cfg.JWTSecret, cfg.JWTTTL, logger)
	scheduleService := schedule.NewService(scheduleRepo, cfg.Timezone)
	ticketService := ticket.NewService(pool, cfg.PublicAPIURL, cfg.PublicWebURL, logger)
	paymentService := payment.NewService(pool, provider, ticketService, cfg.PublicWebURL, cfg.XenditCallbackToken, logger)
	seatLocker := cache.NewSeatLocker(cacheClient.Raw(), cfg.HoldTTL, logger)
	bookingService := booking.NewService(
		bookingRepo, pool, seatLocker, paymentService, cfg.HoldTTL, cfg.PublicAPIURL, logger,
	)

	// Handlers
	router := server.New(server.Deps{
		Config:      cfg,
		Logger:      logger,
		Pool:        pool,
		Cache:       cacheClient,
		Auth:        authService,
		AuthHandler: auth.NewHandler(authService),
		Station:     station.NewHandler(stationRepo),
		Schedule:    schedule.NewHandler(scheduleService),
		Booking:     booking.NewHandler(bookingService),
		Payment:     payment.NewHandler(paymentService),
		Ticket:      ticket.NewHandler(ticketService),
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	reaperCtx, stopReaper := context.WithCancel(context.Background())
	reaperDone := make(chan struct{})
	reaper := worker.NewReaper(bookingService, cacheClient, cfg.ReaperInterval, logger)
	go func() {
		defer close(reaperDone)
		reaper.Run(reaperCtx)
	}()
	// Always stop the worker before the pool/cache are closed (defers run LIFO).
	defer func() {
		stopReaper()
		<-reaperDone
	}()

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("jalur api listening",
			"addr", srv.Addr, "env", cfg.Env,
			"hold_ttl", cfg.HoldTTL.String(), "reaper_interval", cfg.ReaperInterval.String(),
			"payment_provider", cfg.PaymentProvider)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case err := <-serverErr:
		return err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
	logger.Info("api stopped cleanly")
	return nil
}

func newLogger(env string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	if env == "development" {
		opts.Level = slog.LevelDebug
	}

	var handler slog.Handler
	if env == "production" {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}
	return slog.New(handler).With("service", "jalur-api")
}
