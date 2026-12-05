package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nekoimi/imagor-style/internal/config"
	"github.com/nekoimi/imagor-style/internal/gateway"
	"github.com/nekoimi/imagor-style/internal/middleware"
	"github.com/nekoimi/imagor-style/internal/pkg/idgen"
	"github.com/nekoimi/imagor-style/internal/pkg/logger"
)

func main() {
	configPath := flag.String("config", "config/config.gateway.yaml", "path to config file")
	flag.Parse()
	if err := run(*configPath); err != nil {
		log.Fatal(err)
	}
}

func run(configPath string) error {
	cfg, err := config.LoadFor(configPath, config.ValidationRequirements{HTTP: true})
	if err != nil {
		return err
	}
	if err := idgen.Init(cfg.Snowflake.NodeID); err != nil {
		return err
	}
	g, err := gateway.New(cfg.Gateway)
	if err != nil {
		return err
	}
	logger, err := logger.NewLogger(cfg.Server.Mode)
	if err != nil {
		return err
	}
	defer func() { _ = logger.Sync() }()
	gin.SetMode(cfg.Server.Mode)
	router := gin.New()
	router.Use(middleware.Recovery(logger), middleware.RequestID(), middleware.RequestLogger(logger))
	router.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	router.NoRoute(gin.WrapH(g))
	server := &http.Server{
		Addr: ":" + cfg.Server.Port, Handler: router,
		ReadTimeout: cfg.Server.ReadTimeout, ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
		WriteTimeout: cfg.Server.WriteTimeout, IdleTimeout: cfg.Server.IdleTimeout,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErr := make(chan error, 1)
	go func() { serverErr <- server.ListenAndServe() }()
	select {
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}
