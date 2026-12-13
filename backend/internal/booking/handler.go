package booking

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/prasojo/jalur/backend/internal/auth"
	"github.com/prasojo/jalur/backend/internal/shared/apperr"
	"github.com/prasojo/jalur/backend/internal/shared/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Create handles POST /bookings — hold a seat and open a pending booking.
func (h *Handler) Create(c *gin.Context) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		httpx.Fail(c, apperr.Unauthorized("UNAUTHENTICATED", "Silakan masuk terlebih dahulu."))
		return
	}

	var req CreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, apperr.BadRequest("INVALID_BODY", "Data pesanan tidak lengkap."))
		return
	}
	if req.ScheduleID == uuid.Nil || req.SeatID == uuid.Nil {
		httpx.Fail(c, apperr.BadRequest("INVALID_BODY", "Jadwal dan kursi wajib dipilih."))
		return
	}

	booking, err := h.svc.Create(c.Request.Context(), userID, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.Created(c, booking)
}

// Get handles GET /bookings/:id.
func (h *Handler) Get(c *gin.Context) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		httpx.Fail(c, apperr.Unauthorized("UNAUTHENTICATED", "Silakan masuk terlebih dahulu."))
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, apperr.BadRequest("INVALID_ID", "ID pesanan tidak valid."))
		return
	}
	booking, err := h.svc.Get(c.Request.Context(), id, userID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, booking)
}

// List handles GET /bookings — the current user's order history.
func (h *Handler) List(c *gin.Context) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		httpx.Fail(c, apperr.Unauthorized("UNAUTHENTICATED", "Silakan masuk terlebih dahulu."))
		return
	}
	limit := 50
	if raw := c.Query("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	if limit < 1 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	bookings, err := h.svc.List(c.Request.Context(), userID, limit)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.List(c, bookings, gin.H{"count": len(bookings)})
}

// Cancel handles POST /bookings/:id/cancel.
func (h *Handler) Cancel(c *gin.Context) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		httpx.Fail(c, apperr.Unauthorized("UNAUTHENTICATED", "Silakan masuk terlebih dahulu."))
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, apperr.BadRequest("INVALID_ID", "ID pesanan tidak valid."))
		return
	}
	booking, err := h.svc.Cancel(c.Request.Context(), id, userID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, booking)
}
