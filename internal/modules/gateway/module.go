package gateway

import (
	"github.com/gin-gonic/gin"
	"github.com/nekoimi/imagor-style/internal/framework"
	imagegateway "github.com/nekoimi/imagor-style/internal/gateway"
)

type Module struct{}

func (m *Module) Name() string { return "gateway" }

func (m *Module) Register(ctx *framework.ModuleContext) error {
	if !ctx.Config.Gateway.Enabled || ctx.DB != nil {
		return nil
	}
	gateway, err := imagegateway.New(ctx.Config.Gateway)
	if err != nil {
		return err
	}
	// The image path coexists with static /v1, /health and other routes.
	// Explicit application routes always take priority; unmatched paths reach the
	// gateway without conflicting wildcard parameter names in Gin's route tree.
	ctx.Router.NoRoute(gin.WrapH(gateway))
	return nil
}
