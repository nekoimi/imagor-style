package management

import (
	"context"
	"fmt"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/nekoimi/imagor-style/internal/framework"
	"github.com/nekoimi/imagor-style/internal/management"
)

type Module struct{}

func (m *Module) Name() string { return "management" }
func (m *Module) Register(ctx *framework.ModuleContext) error {
	store := management.NewStore(ctx.DB, ctx.Config.Gateway)
	if err := store.Initialize(); err != nil {
		return err
	}
	if ctx.DB != nil {
		credentials, err := store.BootstrapAdmin(context.Background())
		if err != nil {
			return fmt.Errorf("initialize administrator: %w", err)
		}
		if credentials != nil {
			// Write only to the startup console, never to API responses or application log fields.
			fmt.Fprintf(os.Stderr, "\n初始管理员账号: %s\n初始管理员密码: %s\n请保存密码；后续启动保留已有账号，不再显示密码。\n\n", credentials.Account, credentials.Password)
		}
	}
	handler := management.NewHandler(store)
	handler.Register(ctx.Protected, ctx.Logger)
	if ctx.DB != nil && ctx.Config.Gateway.Enabled {
		ctx.Router.NoRoute(gin.WrapH(handler))
	}
	return nil
}
