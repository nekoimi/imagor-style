package user

import (
	"github.com/nekoimi/imagor-style/internal/framework"
	"github.com/nekoimi/imagor-style/internal/pkg/resp"
	"github.com/nekoimi/imagor-style/internal/repository"
)

type Module struct{}

func NewModule() *Module {
	return &Module{}
}

func (m *Module) Name() string {
	return "user"
}

func (m *Module) Register(ctx *framework.ModuleContext) error {
	userRepo := repository.NewUserRepository(ctx.DB)
	userService := NewService(userRepo)
	userHandler := NewHandler(userService, ctx.Logger)

	users := ctx.Protected.Group("/users")
	users.GET("/profile", resp.Handle(userHandler.GetProfile, ctx.Logger))

	return nil
}
