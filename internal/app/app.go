package app

import (
	"context"
	"fmt"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/nekoimi/imagor-style/internal/config"
	userdomain "github.com/nekoimi/imagor-style/internal/domain/user"
	"github.com/nekoimi/imagor-style/internal/framework"
	"github.com/nekoimi/imagor-style/internal/management"
	"github.com/nekoimi/imagor-style/internal/pkg/database"
	"github.com/nekoimi/imagor-style/internal/pkg/idgen"
	"github.com/nekoimi/imagor-style/internal/pkg/logger"
	"github.com/nekoimi/imagor-style/internal/pkg/timeutil"
	httptransport "github.com/nekoimi/imagor-style/internal/transport/http"
)

type App struct {
	Engine     *gin.Engine
	Config     *config.Config
	Logger     *zap.Logger
	DB         *gorm.DB
	HTTPServer *http.Server
	runtimeErr chan error
}

func Initialize(configPath string) (*App, func(), error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, nil, fmt.Errorf("load config: %w", err)
	}
	if err := timeutil.SetGlobalLocation(cfg.Server.Timezone); err != nil {
		return nil, nil, err
	}
	if err := idgen.Init(cfg.Snowflake.NodeID); err != nil {
		return nil, nil, err
	}
	log, err := logger.NewLogger(cfg.Server.Mode)
	if err != nil {
		return nil, nil, err
	}
	var db *gorm.DB
	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			if db != nil {
				if sqlDB, err := db.DB(); err == nil {
					if err := sqlDB.Close(); err != nil {
						log.Warn("close database", zap.Error(err))
					}
				}
			}
			_ = log.Sync()
		})
	}
	db, err = database.Open(cfg.Database, log, cfg.Server.Mode)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	if cfg.Database.Driver == "sqlite" && cfg.Database.AutoMigrate {
		if err := db.AutoMigrate(&userdomain.User{}, &management.Row{}); err != nil {
			cleanup()
			return nil, nil, err
		}
	}
	health := framework.NewHealthRegistry()
	health.Register("database", func(ctx context.Context) error {
		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		return sqlDB.PingContext(ctx)
	})
	router := httptransport.SetupRouter(cfg, log, health)
	moduleCtx := &framework.ModuleContext{Config: cfg, Logger: log, DB: db, Router: router.Engine, API: router.API, Protected: router.Protected}
	if err := framework.RegisterModules(moduleCtx, registeredModules()...); err != nil {
		cleanup()
		return nil, nil, err
	}
	return &App{Engine: router.Engine, Config: cfg, Logger: log, DB: db, runtimeErr: make(chan error, 1)}, cleanup, nil
}
