package config

import (
	"fmt"
	"github.com/spf13/viper"
	"strings"
	"time"
)

func Load(configPath string) (*Config, error) {
	return LoadFor(configPath, ValidationRequirements{HTTP: true, Database: true, Auth: true})
}

func LoadFor(configPath string, requirements ValidationRequirements) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(configPath)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	for key, name := range map[string]string{
		"database.driver": "DATABASE_DRIVER", "database.path": "DATABASE_PATH",
		"database.host": "DATABASE_HOST", "database.port": "DATABASE_PORT",
		"database.user": "DATABASE_USER", "database.password": "DATABASE_PASSWORD",
		"database.dbname": "DATABASE_NAME", "database.connect_timeout": "DATABASE_CONNECT_TIMEOUT",
		"database.sslmode": "DATABASE_SSLMODE",
		"jwt.secret":       "JWT_SECRET", "server.timezone": "TZ", "snowflake.node_id": "SNOWFLAKE_NODE_ID",
		"gateway.imagor_url": "IMAGOR_URL", "gateway.imagor_secret": "IMAGOR_SECRET",
		"gateway.imagor_unsafe":   "GATEWAY_IMAGOR_UNSAFE",
		"gateway.public_url":      "GATEWAY_PUBLIC_URL",
		"gateway.source_base_url": "GATEWAY_SOURCE_BASE_URL", "gateway.default_source_url": "GATEWAY_DEFAULT_SOURCE_URL", "gateway.allow_private_sources": "GATEWAY_ALLOW_PRIVATE_SOURCES",
		"gateway.enabled": "GATEWAY_ENABLED", "gateway.request_timeout": "GATEWAY_REQUEST_TIMEOUT",
		"server.console_dir": "SERVER_CONSOLE_DIR",
		"server.port":        "SERVER_PORT", "server.read_timeout": "SERVER_READ_TIMEOUT",
		"server.read_header_timeout": "SERVER_READ_HEADER_TIMEOUT", "server.write_timeout": "SERVER_WRITE_TIMEOUT",
		"server.idle_timeout": "SERVER_IDLE_TIMEOUT",
	} {
		if err := v.BindEnv(key, name); err != nil {
			return nil, err
		}
	}
	if err := v.ReadInConfig(); err != nil {
		return nil, err
	}
	cfg := DefaultConfig()
	if err := v.Unmarshal(cfg); err != nil {
		return nil, err
	}
	if err := cfg.ValidateFor(requirements); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}
	return cfg, nil
}

func DefaultConfig() *Config {
	return &Config{
		Gateway: GatewayConfig{ImagorURL: "http://localhost:8000", SourceBaseURL: "http://localhost:8080", RequestTimeout: 30 * time.Second},
		Server: ServerConfig{ConsoleDir: "web/dist", Enabled: true, Port: "8080", Mode: "debug", Timezone: "Asia/Shanghai", ShutdownTimeout: 10,
			ReadTimeout: 2 * time.Minute, ReadHeaderTimeout: 10 * time.Second, WriteTimeout: 2 * time.Minute, IdleTimeout: 60 * time.Second},
		Database: DatabaseConfig{Driver: "postgres", Path: "data/imagor-style.db", Host: "localhost", Port: "5432", User: "postgres", Password: "postgres", DBName: "imagor_style",
			SSLMode: "disable", MaxOpenConns: 25, MaxIdleConns: 10, ConnMaxLifetime: 30, ConnectTimeout: 10 * time.Second},
		JWT:       JWTConfig{Secret: "change-me-in-production", ExpireHours: 72},
		Snowflake: SnowflakeConfig{NodeID: 1},
		RateLimit: RateLimitConfig{RPS: 100, Burst: 200},
	}
}
