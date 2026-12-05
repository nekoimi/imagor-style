package auth

import (
	"github.com/gin-gonic/gin"

	"github.com/nekoimi/imagor-style/internal/pkg/errcode"
)

type Handler struct {
	authService Service
}

func NewHandler(authService Service) *Handler {
	return &Handler{authService: authService}
}

// Login godoc
// @Summary      User login
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      auth.LoginRequest  true  "Login request"
// @Success      200   {object}  resp.JsonResponse{data=auth.AuthResponse}
// @Failure      400   {object}  resp.JsonResponse
// @Failure      401   {object}  resp.JsonResponse
// @Router       /auth/login [post]
func (h *Handler) Login(c *gin.Context) (any, error) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, errcode.NewWithDetail(errcode.Validation, err.Error())
	}

	return h.authService.Login(c.Request.Context(), req)
}
