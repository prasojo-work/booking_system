package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/prasojo/jalur/backend/internal/shared/apperr"
)

const issuer = "jalur-api"

// dummyPasswordHash is a real bcrypt hash used to equalise timing when the email
// does not exist, so login cannot be used to enumerate accounts.
var dummyPasswordHash, _ = bcrypt.GenerateFromPassword([]byte("jalur-dummy-password"), 12)

type Claims struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	jwt.RegisteredClaims
}

type Service struct {
	repo       *Repository
	secret     []byte
	ttl        time.Duration
	logger     *slog.Logger
	bcryptCost int
}

type AuthResult struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

func NewService(repo *Repository, secret string, ttl time.Duration, logger *slog.Logger) *Service {
	return &Service{
		repo:       repo,
		secret:     []byte(secret),
		ttl:        ttl,
		logger:     logger,
		bcryptCost: 12,
	}
}

func (s *Service) Register(ctx context.Context, name, email, password string) (AuthResult, error) {
	name = strings.TrimSpace(name)
	email = normalizeEmail(email)

	if len(name) < 2 || len(name) > 80 {
		return AuthResult{}, apperr.BadRequest("INVALID_NAME", "Nama harus 2–80 karakter.")
	}
	if _, err := mail.ParseAddress(email); err != nil || !strings.Contains(email, ".") {
		return AuthResult{}, apperr.BadRequest("INVALID_EMAIL", "Format email tidak valid.")
	}
	if len(password) < 8 {
		return AuthResult{}, apperr.BadRequest("WEAK_PASSWORD", "Kata sandi minimal 8 karakter.")
	}
	if len(password) > 72 {
		// bcrypt silently truncates beyond 72 bytes; rejecting is safer.
		return AuthResult{}, apperr.BadRequest("PASSWORD_TOO_LONG", "Kata sandi maksimal 72 karakter.")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.bcryptCost)
	if err != nil {
		return AuthResult{}, apperr.Internal(err)
	}

	user, err := s.repo.Create(ctx, name, email, string(hash))
	if err != nil {
		if s.repo.IsUniqueViolation(err) {
			return AuthResult{}, apperr.Conflict("EMAIL_TAKEN", "Email sudah terdaftar. Silakan masuk.")
		}
		return AuthResult{}, apperr.Internal(err)
	}

	token, err := s.issueToken(user)
	if err != nil {
		return AuthResult{}, apperr.Internal(err)
	}
	s.logger.Info("user registered", "user_id", user.ID)
	return AuthResult{Token: token, User: user}, nil
}

func (s *Service) Login(ctx context.Context, email, password string) (AuthResult, error) {
	user, hash, err := s.repo.ByEmail(ctx, email)
	if err != nil {
		return AuthResult{}, apperr.Internal(err)
	}
	if user.ID == uuid.Nil {
		// Spend roughly the same time as a real comparison to reduce the
		// account-enumeration timing signal.
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(password))
		return AuthResult{}, apperr.Unauthorized("INVALID_CREDENTIALS", "Email atau kata sandi salah.")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return AuthResult{}, apperr.Unauthorized("INVALID_CREDENTIALS", "Email atau kata sandi salah.")
	}

	token, err := s.issueToken(user)
	if err != nil {
		return AuthResult{}, apperr.Internal(err)
	}
	return AuthResult{Token: token, User: user}, nil
}

func (s *Service) Me(ctx context.Context, id uuid.UUID) (User, error) {
	user, err := s.repo.ByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, apperr.Unauthorized("USER_NOT_FOUND", "Sesi tidak valid. Silakan masuk kembali.")
	}
	if err != nil {
		return User{}, apperr.Internal(err)
	}
	return user, nil
}

func (s *Service) issueToken(user User) (string, error) {
	now := time.Now()
	claims := Claims{
		Name:  user.Name,
		Email: user.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   user.ID.String(),
			Audience:  jwt.ClaimStrings{"jalur-web"},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now.Add(-5 * time.Second)),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl)),
			ID:        uuid.NewString(),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
}

// Authenticate validates a raw JWT and returns the matching user.
func (s *Service) Authenticate(ctx context.Context, raw string) (User, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, errors.New("unexpected signing method")
		}
		return s.secret, nil
	}, jwt.WithIssuer(issuer), jwt.WithAudience("jalur-web"), jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		return User{}, apperr.Unauthorized("INVALID_TOKEN", "Sesi tidak valid atau sudah kedaluwarsa. Silakan masuk kembali.")
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return User{}, apperr.Unauthorized("INVALID_TOKEN", "Sesi tidak valid. Silakan masuk kembali.")
	}

	// Fetching the user on every request keeps deactivated accounts honest and
	// makes the middleware independent of claims shape.
	user, err := s.repo.ByID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, apperr.Unauthorized("INVALID_TOKEN", "Sesi tidak valid. Silakan masuk kembali.")
	}
	if err != nil {
		return User{}, apperr.Internal(err)
	}
	return user, nil
}
