package framework

import (
	"github.com/gin-gonic/gin"
	"github.com/nekoimi/imagor-style/internal/config"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type RouterContext struct {
	Engine    *gin.Engine
	API       *gin.RouterGroup
	Protected *gin.RouterGroup
}

type ModuleContext struct {
	Config    *config.Config
	Logger    *zap.Logger
	DB        *gorm.DB
	Router    *gin.Engine
	API       *gin.RouterGroup
	Protected *gin.RouterGroup
}
