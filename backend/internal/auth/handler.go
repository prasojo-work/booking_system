package auth

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/prasojo/jalur/backend/internal/shared/apperr"
	"github.com/prasojo/jalur/backend/internal/shared/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

type registerRequest struct {
	Name     string `json:"name" binding:"required"`
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type loginRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (h *Handler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, apperr.BadRequest("INVALID_BODY", "Data pendaftaran tidak lengkap."))
		return
	}
	result, err := h.svc.Register(c.Request.Context(), req.Name, req.Email, req.Password)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.Created(c, result)
}

func (h *Handler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, apperr.BadRequest("INVALID_BODY", "Email dan kata sandi wajib diisi."))
		return
	}
	result, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, result)
}

func (h *Handler) Me(c *gin.Context) {
	user, ok := CurrentUser(c)
	if !ok {
		httpx.Fail(c, apperr.Unauthorized("UNAUTHENTICATED", "Silakan masuk terlebih dahulu."))
		return
	}
	httpx.OK(c, gin.H{"user": user})
}

// RequireAuth rejects requests without a valid bearer token.
func (s *Service) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, ok := bearerToken(c)
		if !ok {
			httpx.Fail(c, apperr.Unauthorized("UNAUTHENTICATED", "Silakan masuk terlebih dahulu."))
			return
		}
		user, err := s.Authenticate(c.Request.Context(), raw)
		if err != nil {
			httpx.Fail(c, err)
			return
		}
		setCurrentUser(c, user)
		c.Next()
	}
}

// OptionalAuth attaches the user when a valid token is present, but never blocks.
func (s *Service) OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if raw, ok := bearerToken(c); ok {
			if user, err := s.Authenticate(c.Request.Context(), raw); err == nil {
				setCurrentUser(c, user)
			}
		}
		c.Next()
	}
}

func bearerToken(c *gin.Context) (string, bool) {
	header := c.GetHeader("Authorization")
	if header == "" {
		return "", false
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
		return "", false
	}
	return strings.TrimSpace(parts[1]), true
}

func setCurrentUser(c *gin.Context, user User) {
	c.Set("user", user)
	c.Set("user_id", user.ID)
}

func CurrentUser(c *gin.Context) (User, bool) {
	v, ok := c.Get("user")
	if !ok {
		return User{}, false
	}
	user, ok := v.(User)
	return user, ok
}

func CurrentUserID(c *gin.Context) (uuid.UUID, bool) {
	user, ok := CurrentUser(c)
	return user.ID, ok && user.ID != uuid.Nil
}
