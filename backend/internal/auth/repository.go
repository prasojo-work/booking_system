package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/prasojo/jalur/backend/internal/shared/database"
)

type User struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, name, email, passwordHash string) (User, error) {
	var user User
	err := r.pool.QueryRow(ctx, `
		INSERT INTO users (name, email, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, name, email, created_at`,
		name, normalizeEmail(email), passwordHash,
	).Scan(&user.ID, &user.Name, &user.Email, &user.CreatedAt)
	return user, err
}

// ByEmail returns both the public user and the password hash for login.
func (r *Repository) ByEmail(ctx context.Context, email string) (User, string, error) {
	var user User
	var passwordHash string
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, email, created_at, password_hash
		FROM users WHERE email = $1`,
		normalizeEmail(email),
	).Scan(&user.ID, &user.Name, &user.Email, &user.CreatedAt, &passwordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, "", nil
	}
	return user, passwordHash, err
}

func (r *Repository) ByID(ctx context.Context, id uuid.UUID) (User, error) {
	var user User
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, email, created_at FROM users WHERE id = $1`, id,
	).Scan(&user.ID, &user.Name, &user.Email, &user.CreatedAt)
	return user, err
}

func (r *Repository) IsUniqueViolation(err error) bool { return database.IsUniqueViolation(err) }

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
