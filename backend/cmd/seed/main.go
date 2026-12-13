package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/prasojo/jalur/backend/internal/seed"
	"github.com/prasojo/jalur/backend/internal/shared/config"
	"github.com/prasojo/jalur/backend/internal/shared/database"
	"github.com/prasojo/jalur/backend/migrations"
)

// seedcmd materialises demo data without starting the API. Useful in CI and for
// refreshing schedules: `go run ./cmd/seed`.
func main() {
	occupancy := flag.Bool("occupancy", true, "create a few paid demo bookings so the seat map is not empty")
	migrate := flag.Bool("migrate", true, "apply pending migrations before seeding")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})).With("service", "jalur-seed")

	cfg, err := config.Load()
	if err != nil {
		logger.Error("load config", "error", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("connect database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := database.WaitFor(ctx, pool, 10, time.Second); err != nil {
		logger.Error("wait for database", "error", err)
		os.Exit(1)
	}

	if *migrate {
		if _, err := database.Migrate(ctx, pool, migrations.FS, logger); err != nil {
			logger.Error("migrate", "error", err)
			os.Exit(1)
		}
	}

	stats, err := seed.Run(ctx, pool, seed.Options{
		Location:     cfg.Timezone,
		Occupancy:    *occupancy,
		PublicWebURL: cfg.PublicWebURL,
		Logger:       logger,
	})
	if err != nil {
		logger.Error("seed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nSeed selesai.\n")
	fmt.Printf("  Stasiun          : %d\n", stats.Stations)
	fmt.Printf("  Kereta           : %d\n", stats.Trains)
	fmt.Printf("  Jadwal baru      : %d\n", stats.Schedules)
	fmt.Printf("  Kursi (fisik)    : %d\n", stats.Seats)
	fmt.Printf("  Kursi demo terisi: %d\n", stats.Booked)
	fmt.Printf("\nAkun demo: demo@jalur.id / %s\n\n", "demo1234")
}
