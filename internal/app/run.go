package app

import (
	"context"
	"errors"
	"fmt"
	"go.uber.org/zap"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"
)

func Run(configPath string) error {
	a, cleanup, err := Initialize(configPath)
	if err != nil {
		return err
	}
	defer cleanup()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	a.startHTTPServer()
	var runtimeErr error
	select {
	case <-ctx.Done():
	case runtimeErr = <-a.runtimeErr:
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Duration(a.Config.Server.ShutdownTimeout)*time.Second)
	defer cancel()
	return errors.Join(runtimeErr, a.HTTPServer.Shutdown(shutdownCtx))
}

func (a *App) startHTTPServer() {
	a.HTTPServer = &http.Server{
		Addr: net.JoinHostPort(a.Config.Server.Host, a.Config.Server.Port), Handler: a.Engine,
		ReadTimeout: a.Config.Server.ReadTimeout, ReadHeaderTimeout: a.Config.Server.ReadHeaderTimeout,
		WriteTimeout: a.Config.Server.WriteTimeout, IdleTimeout: a.Config.Server.IdleTimeout, MaxHeaderBytes: 1 << 20,
	}
	go func() {
		a.Logger.Info("http server starting", zap.String("addr", a.HTTPServer.Addr))
		if err := a.HTTPServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.runtimeErr <- fmt.Errorf("http server failed: %w", err)
		}
	}()
}
