package config

import (
	"fmt"
	"strings"
	"time"
)

type ValidationRequirements struct{ HTTP, Database, Auth bool }

func (c *Config) Validate() error {
	return c.ValidateFor(ValidationRequirements{HTTP: true, Database: true, Auth: true})
}

func (c *Config) ValidateFor(requirements ValidationRequirements) error {
	if c == nil {
		return fmt.Errorf("config is nil")
	}
	if c.Server.Mode != "debug" && c.Server.Mode != "release" && c.Server.Mode != "test" {
		return fmt.Errorf("unsupported server mode %q", c.Server.Mode)
	}
	if requirements.Database {
		if c.Database.Driver != "postgres" && c.Database.Driver != "sqlite" {
			return fmt.Errorf("database driver must be postgres or sqlite")
		}
		if c.Database.Driver == "sqlite" && c.Database.Path == "" {
			return fmt.Errorf("sqlite database path is required")
		}
		if c.Database.Driver == "postgres" && (isPlaceholder(c.Database.Host) || isPlaceholder(c.Database.Port) || isPlaceholder(c.Database.User) || isPlaceholder(c.Database.DBName)) {
			return fmt.Errorf("database host, port, user and dbname are required")
		}
		if c.Database.ConnectTimeout <= 0 {
			return fmt.Errorf("database connect_timeout must be positive")
		}
	}
	if requirements.Auth {
		if c.Server.Mode == "release" && isPlaceholder(c.JWT.Secret) {
			return fmt.Errorf("jwt secret must be set in release mode")
		}
		if c.JWT.ExpireHours <= 0 {
			return fmt.Errorf("jwt expire_hours must be positive")
		}
	}
	if requirements.HTTP {
		if !c.Server.Enabled {
			return fmt.Errorf("http runtime is disabled")
		}
		if c.Server.Port == "" {
			return fmt.Errorf("server port is required")
		}
		if c.Server.ShutdownTimeout <= 0 {
			return fmt.Errorf("server shutdown_timeout must be positive")
		}
		if c.Server.ReadTimeout <= 0 || c.Server.ReadHeaderTimeout <= 0 || c.Server.WriteTimeout <= 0 || c.Server.IdleTimeout <= 0 {
			return fmt.Errorf("server timeouts must be positive")
		}
		if _, err := time.LoadLocation(c.Server.Timezone); err != nil {
			return fmt.Errorf("invalid server timezone: %w", err)
		}
		if c.RateLimit.Enabled && (c.RateLimit.RPS <= 0 || c.RateLimit.Burst <= 0) {
			return fmt.Errorf("rate limit values must be positive")
		}
		if err := c.Gateway.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func isPlaceholder(value string) bool {
	value = strings.TrimSpace(value)
	return value == "" || value == "change-me-in-production" || strings.Contains(value, "${")
}
