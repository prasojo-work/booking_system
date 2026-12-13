package schedule

import (
	"context"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/prasojo/jalur/backend/internal/shared/apperr"
	"github.com/prasojo/jalur/backend/internal/shared/httpx"
)

type Service struct {
	repo *Repository
	loc  *time.Location
}

func NewService(repo *Repository, loc *time.Location) *Service {
	return &Service{repo: repo, loc: loc}
}

func (s *Service) Search(ctx context.Context, p SearchParams) ([]Schedule, time.Time, error) {
	p.Origin = strings.ToUpper(strings.TrimSpace(p.Origin))
	p.Destination = strings.ToUpper(strings.TrimSpace(p.Destination))
	p.Class = strings.ToLower(strings.TrimSpace(p.Class))
	p.Sort = strings.ToLower(strings.TrimSpace(p.Sort))

	if p.Origin == "" || p.Destination == "" {
		return nil, time.Time{}, apperr.BadRequest("MISSING_ROUTE", "Stasiun asal dan tujuan wajib dipilih.")
	}
	if p.Origin == p.Destination {
		return nil, time.Time{}, apperr.BadRequest("SAME_STATION", "Stasiun asal dan tujuan tidak boleh sama.")
	}
	switch p.Class {
	case "", "executive", "business", "economy":
	default:
		return nil, time.Time{}, apperr.BadRequest("INVALID_CLASS", "Kelas kereta tidak dikenal.")
	}
	switch p.Sort {
	case "", "departure", "price", "duration":
	default:
		return nil, time.Time{}, apperr.BadRequest("INVALID_SORT", "Urutan tidak dikenal.")
	}

	now := time.Now().In(s.loc)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.loc)
	if p.Date != "" {
		parsed, err := time.ParseInLocation("2006-01-02", p.Date, s.loc)
		if err != nil {
			return nil, time.Time{}, apperr.BadRequest("INVALID_DATE", "Format tanggal harus YYYY-MM-DD.")
		}
		day = parsed
	}
	if day.Before(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.loc)) {
		return nil, time.Time{}, apperr.BadRequest("PAST_DATE", "Tanggal keberangkatan sudah lewat.")
	}
	if day.After(now.AddDate(0, 0, 90)) {
		return nil, time.Time{}, apperr.BadRequest("DATE_TOO_FAR", "Pencarian dibatasi 90 hari ke depan.")
	}

	schedules, err := s.repo.Search(ctx, p, day, day.AddDate(0, 0, 1))
	if err != nil {
		return nil, time.Time{}, apperr.Internal(err)
	}
	return schedules, day, nil
}

func (s *Service) SeatMap(ctx context.Context, id uuid.UUID) (SeatMap, error) {
	seatMap, err := s.repo.SeatMap(ctx, id)
	if err != nil {
		return SeatMap{}, err
	}
	return seatMap, nil
}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Search handles GET /schedules?origin=GMR&destination=BDG&date=2026-12-14.
func (h *Handler) Search(c *gin.Context) {
	params := SearchParams{
		Origin:      c.Query("origin"),
		Destination: c.Query("destination"),
		Date:        c.Query("date"),
		Class:       c.Query("class"),
		Sort:        c.Query("sort"),
	}
	schedules, day, err := h.svc.Search(c.Request.Context(), params)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.List(c, schedules, gin.H{
		"count":       len(schedules),
		"date":        day.Format("2006-01-02"),
		"origin":      strings.ToUpper(strings.TrimSpace(params.Origin)),
		"destination": strings.ToUpper(strings.TrimSpace(params.Destination)),
		"timezone":    h.svc.loc.String(),
	})
}

// Detail handles GET /schedules/:id.
func (h *Handler) Detail(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, apperr.BadRequest("INVALID_ID", "ID jadwal tidak valid."))
		return
	}
	sched, err := h.svc.repo.ByID(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, sched)
}

// Seats handles GET /schedules/:id/seats and returns the full coach layout.
func (h *Handler) Seats(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, apperr.BadRequest("INVALID_ID", "ID jadwal tidak valid."))
		return
	}
	seatMap, err := h.svc.SeatMap(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, seatMap)
}
