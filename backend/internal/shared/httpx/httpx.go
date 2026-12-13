// Package httpx contains the small helpers that keep every handler's JSON shape
// consistent: {"data": ...} on success and {"error": {...}} on failure.
package httpx

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/prasojo/jalur/backend/internal/shared/apperr"
)

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

func Data(c *gin.Context, status int, data any) {
	c.JSON(status, gin.H{"data": data})
}

func OK(c *gin.Context, data any) {
	Data(c, http.StatusOK, data)
}

func Created(c *gin.Context, data any) {
	Data(c, http.StatusCreated, data)
}

func NoContent(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

func List(c *gin.Context, data any, meta gin.H) {
	body := gin.H{"data": data}
	if meta != nil {
		body["meta"] = meta
	}
	c.JSON(http.StatusOK, body)
}

// Fail converts an error into the standard envelope. Unknown errors are logged
// with full context and hidden from the client.
func Fail(c *gin.Context, err error) {
	logger := Logger(c)

	if appErr, ok := apperr.As(err); ok {
		if appErr.Err != nil {
			logger.Error("request failed", "error", appErr.Err, "code", appErr.Code)
		} else {
			logger.Warn("request rejected", "code", appErr.Code, "message", appErr.Message)
		}
		c.AbortWithStatusJSON(appErr.Status, ErrorResponse{Error: ErrorBody{
			Code:    appErr.Code,
			Message: appErr.Message,
			Details: appErr.Details,
		}})
		return
	}

	logger.Error("unhandled error", "error", err)
	c.AbortWithStatusJSON(http.StatusInternalServerError, ErrorResponse{Error: ErrorBody{
		Code:    "INTERNAL_ERROR",
		Message: "Terjadi kesalahan di server. Coba lagi sebentar.",
	}})
}

// Logger returns the request-scoped logger installed by the logging middleware.
func Logger(c *gin.Context) *slog.Logger {
	if v, ok := c.Get("logger"); ok {
		if logger, ok := v.(*slog.Logger); ok {
			return logger
		}
	}
	return slog.Default()
}
