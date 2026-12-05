package app

import (
	"github.com/nekoimi/imagor-style/internal/framework"
	"github.com/nekoimi/imagor-style/internal/modules/auth"
	"github.com/nekoimi/imagor-style/internal/modules/gateway"
	"github.com/nekoimi/imagor-style/internal/modules/management"
	"github.com/nekoimi/imagor-style/internal/modules/user"
)

func registeredModules() []framework.Module {
	return []framework.Module{auth.NewModule(), &gateway.Module{}, &management.Module{}, user.NewModule()}
}
