package station

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/prasojo/jalur/backend/internal/shared/apperr"
	"github.com/prasojo/jalur/backend/internal/shared/httpx"
)

type Station struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	City string `json:"city"`
}

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) List(ctx context.Context) ([]Station, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, code, name, city
		FROM stations
		ORDER BY city, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stations := make([]Station, 0, 24)
	for rows.Next() {
		var s Station
		if err := rows.Scan(&s.ID, &s.Code, &s.Name, &s.City); err != nil {
			return nil, err
		}
		stations = append(stations, s)
	}
	return stations, rows.Err()
}

type Handler struct {
	repo *Repository
}

func NewHandler(repo *Repository) *Handler { return &Handler{repo: repo} }

func (h *Handler) List(c *gin.Context) {
	stations, err := h.repo.List(c.Request.Context())
	if err != nil {
		httpx.Fail(c, apperr.Internal(err))
		return
	}
	httpx.OK(c, stations)
}
