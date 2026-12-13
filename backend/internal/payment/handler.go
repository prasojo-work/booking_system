package payment

import (
	"io"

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

// CreateInvoice handles POST /bookings/:id/pay.
func (h *Handler) CreateInvoice(c *gin.Context) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		httpx.Fail(c, apperr.Unauthorized("UNAUTHENTICATED", "Silakan masuk terlebih dahulu."))
		return
	}
	bookingID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, apperr.BadRequest("INVALID_ID", "ID pesanan tidak valid."))
		return
	}
	payment, err := h.svc.CreateInvoice(c.Request.Context(), userID, bookingID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, payment)
}

// MockPay handles POST /bookings/:id/mock-pay. It exists only in mock mode and
// behaves like a successful provider callback.
func (h *Handler) MockPay(c *gin.Context) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		httpx.Fail(c, apperr.Unauthorized("UNAUTHENTICATED", "Silakan masuk terlebih dahulu."))
		return
	}
	bookingID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, apperr.BadRequest("INVALID_ID", "ID pesanan tidak valid."))
		return
	}
	if err := h.svc.MockPay(c.Request.Context(), userID, bookingID); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"paid": true})
}

// XenditCallback handles POST /webhooks/xendit.
func (h *Handler) XenditCallback(c *gin.Context) {
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		httpx.Fail(c, apperr.BadRequest("INVALID_BODY", "Tidak bisa membaca payload callback."))
		return
	}
	token := c.GetHeader("x-callback-token")

	result, err := h.svc.HandleXenditCallback(c.Request.Context(), raw, token)
	if err != nil {
		httpx.Fail(c, err)
		return
	}

	// Always 200 for duplicates and ignored events: payment providers treat any
	// non-2xx as "retry", and retries cannot change the outcome.
	c.JSON(200, gin.H{
		"status":    "ok",
		"duplicate": result.Duplicate,
		"ignored":   result.Ignored,
	})
}
