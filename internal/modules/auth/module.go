package auth

import (
	"github.com/nekoimi/imagor-style/internal/framework"
	"github.com/nekoimi/imagor-style/internal/middleware"
	"github.com/nekoimi/imagor-style/internal/pkg/resp"
	"github.com/nekoimi/imagor-style/internal/repository"
	"time"
)

type Module struct{}

func NewModule() *Module       { return &Module{} }
func (m *Module) Name() string { return "auth" }
func (m *Module) Register(ctx *framework.ModuleContext) error {
	service := NewService(repository.NewUserRepository(ctx.DB), ctx.Config.JWT.Secret, time.Duration(ctx.Config.JWT.ExpireHours)*time.Hour)
	handler := NewHandler(service)
	ctx.API.POST("/auth/login", middleware.RateLimit(1, 10), resp.Handle(handler.Login, ctx.Logger))
	return nil
}
