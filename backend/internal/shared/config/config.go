package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds every runtime knob of the API. It is loaded once at startup from
// the environment (optionally seeded from a local .env file) and then passed
// explicitly to the components that need it.
type Config struct {
	Env  string
	Port string

	DatabaseURL string
	RedisURL    string

	JWTSecret string
	JWTTTL    time.Duration

	// HoldTTL is how long a customer may hold a seat before the reaper takes it
	// back. The frontend countdown is driven by the booking's expires_at.
	HoldTTL        time.Duration
	ReaperInterval time.Duration

	CORSOrigins    []string
	TrustedProxies []string

	AutoMigrate   bool
	AutoSeed      bool
	SeedOccupancy bool

	// PaymentProvider is either "mock" (fully offline demo) or "xendit".
	PaymentProvider     string
	XenditSecretKey     string
	XenditCallbackToken string
	XenditBaseURL       string

	PublicAPIURL string
	PublicWebURL string

	// Per-IP rate limits (requests per minute and burst). Raised by the load
	// test harness; production values are intentionally conservative.
	RateLimitAuthPerMin    int
	RateLimitAuthBurst     int
	RateLimitWritePerMin   int
	RateLimitWriteBurst    int
	RateLimitPaymentPerMin int
	RateLimitPaymentBurst  int

	Timezone *time.Location
}

func (c *Config) IsProduction() bool { return c.Env == "production" }

// Load reads configuration from the environment. A .env file in the current
// working directory is loaded if present; real environment variables always win.
func Load() (*Config, error) {
	_ = godotenv.Load()

	tzName := env("APP_TIMEZONE", "Asia/Jakarta")
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		return nil, fmt.Errorf("invalid APP_TIMEZONE %q: %w", tzName, err)
	}

	cfg := &Config{
		Env:                    env("APP_ENV", "development"),
		Port:                   env("PORT", "8080"),
		DatabaseURL:            env("DATABASE_URL", "postgres://app:secret@localhost:5432/train_booking?sslmode=disable"),
		RedisURL:               env("REDIS_URL", "redis://localhost:6379"),
		JWTSecret:              env("JWT_SECRET", "dev-only-insecure-jwt-secret-change-me"),
		JWTTTL:                 duration("JWT_TTL", 24*time.Hour),
		HoldTTL:                duration("HOLD_TTL", 15*time.Minute),
		ReaperInterval:         duration("REAPER_INTERVAL", 30*time.Second),
		CORSOrigins:            splitCSV(env("CORS_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000")),
		AutoMigrate:            boolean("AUTO_MIGRATE", true),
		AutoSeed:               boolean("AUTO_SEED", true),
		SeedOccupancy:          boolean("SEED_DEMO_OCCUPANCY", true),
		PaymentProvider:        strings.ToLower(env("PAYMENT_PROVIDER", "mock")),
		XenditSecretKey:        env("XENDIT_SECRET_KEY", ""),
		XenditCallbackToken:    env("XENDIT_CALLBACK_TOKEN", "dev-callback-token"),
		XenditBaseURL:          env("XENDIT_BASE_URL", "https://api.xendit.co"),
		PublicAPIURL:           strings.TrimRight(env("PUBLIC_API_URL", "http://localhost:8080"), "/"),
		PublicWebURL:           strings.TrimRight(env("PUBLIC_WEB_URL", "http://localhost:3000"), "/"),
		RateLimitAuthPerMin:    integer("RATE_LIMIT_AUTH_PER_MIN", 20),
		RateLimitAuthBurst:     integer("RATE_LIMIT_AUTH_BURST", 10),
		RateLimitWritePerMin:   integer("RATE_LIMIT_BOOKING_PER_MIN", 60),
		RateLimitWriteBurst:    integer("RATE_LIMIT_BOOKING_BURST", 20),
		RateLimitPaymentPerMin: integer("RATE_LIMIT_PAYMENT_PER_MIN", 30),
		RateLimitPaymentBurst:  integer("RATE_LIMIT_PAYMENT_BURST", 10),
		Timezone:               loc,
	}

	// Demo seeding is a development convenience. Never surprise production with
	// demo accounts or faked occupancy unless the operator opts in explicitly.
	if cfg.IsProduction() {
		if _, set := os.LookupEnv("AUTO_SEED"); !set {
			cfg.AutoSeed = false
		}
		if _, set := os.LookupEnv("SEED_DEMO_OCCUPANCY"); !set {
			cfg.SeedOccupancy = false
		}
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) validate() error {
	if c.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	if c.RedisURL == "" {
		return errors.New("REDIS_URL is required")
	}
	if c.HoldTTL < time.Minute {
		return errors.New("HOLD_TTL must be at least 1 minute")
	}
	if c.ReaperInterval < 5*time.Second {
		return errors.New("REAPER_INTERVAL must be at least 5s")
	}
	switch c.PaymentProvider {
	case "mock":
	case "xendit":
		if c.XenditSecretKey == "" {
			return errors.New("XENDIT_SECRET_KEY is required when PAYMENT_PROVIDER=xendit")
		}
		if c.XenditCallbackToken == "" {
			return errors.New("XENDIT_CALLBACK_TOKEN is required when PAYMENT_PROVIDER=xendit")
		}
	default:
		return fmt.Errorf("PAYMENT_PROVIDER must be mock or xendit, got %q", c.PaymentProvider)
	}
	if c.IsProduction() {
		if strings.Contains(c.JWTSecret, "dev-only") || len(c.JWTSecret) < 32 {
			return errors.New("JWT_SECRET must be a strong value (>=32 chars) in production")
		}
		if c.PaymentProvider == "xendit" && c.XenditCallbackToken == "dev-callback-token" {
			return errors.New("XENDIT_CALLBACK_TOKEN must be set to the real token in production")
		}
	}
	return nil
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func boolean(key string, fallback bool) bool {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	v, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return v
}

func duration(key string, fallback time.Duration) time.Duration {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	v, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return v
}

func integer(key string, fallback int) int {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
