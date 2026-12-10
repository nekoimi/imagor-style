package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadEnvironmentOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("database:\n  host: from-yaml\n  dbname: imagor_style\njwt:\n  secret: from-yaml\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_HOST", "from-env")
	t.Setenv("DATABASE_NAME", "custom_db")
	t.Setenv("JWT_SECRET", "env-secret")
	t.Setenv("SERVER_READ_TIMEOUT", "45s")
	t.Setenv("SERVER_CONSOLE_DIR", "custom-console/dist")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.Host != "from-env" || cfg.Database.DBName != "custom_db" || cfg.JWT.Secret != "env-secret" || cfg.Server.ReadTimeout != 45*time.Second {
		t.Fatalf("overrides missing: %+v", cfg)
	}
	if cfg.Database.ConnectTimeout != 10*time.Second {
		t.Fatal("database defaults missing")
	}
	if cfg.Server.ConsoleDir != "custom-console/dist" {
		t.Fatal("console directory override missing")
	}
}

func TestLoadImagorUnsafe(t *testing.T) {
	for _, tt := range []struct {
		name, yaml, env string
		want            bool
		invalid         bool
	}{
		{name: "default"},
		{name: "yaml enabled", yaml: "gateway:\n  imagor_unsafe: true\n", want: true},
		{name: "yaml disabled", yaml: "gateway:\n  imagor_unsafe: false\n"},
		{name: "env enabled without yaml key", env: "true", want: true},
		{name: "env enables yaml", yaml: "gateway:\n  imagor_unsafe: false\n", env: "true", want: true},
		{name: "env disables yaml", yaml: "gateway:\n  imagor_unsafe: true\n", env: "false"},
		{name: "invalid boolean", env: "invalid", invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GATEWAY_IMAGOR_UNSAFE", tt.env)
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte("server:\n  enabled: false\n"+tt.yaml), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadFor(path, ValidationRequirements{})
			if tt.invalid {
				if err == nil {
					t.Fatal("invalid boolean accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Gateway.ImagorUnsafe != tt.want {
				t.Fatalf("imagor_unsafe = %v, want %v", cfg.Gateway.ImagorUnsafe, tt.want)
			}
		})
	}
}

func TestLoadProjectConfigs(t *testing.T) {
	t.Setenv("DATABASE_HOST", "postgres")
	t.Setenv("DATABASE_PORT", "5432")
	t.Setenv("DATABASE_USER", "postgres")
	t.Setenv("DATABASE_PASSWORD", "postgres")
	t.Setenv("DATABASE_NAME", "imagor_style")
	t.Setenv("JWT_SECRET", "production-secret")
	for _, name := range []string{"config.dev.yaml", "config.test.yaml", "config.prod.yaml"} {
		if _, err := Load(filepath.Join("..", "..", "config", name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLoadConsoleDeploymentConfig(t *testing.T) {
	t.Setenv("JWT_SECRET", "deployment-test-jwt-secret")
	t.Setenv("IMAGOR_SECRET", "deployment-test-imagor-secret")
	t.Setenv("GATEWAY_PUBLIC_URL", "https://img.example.com")
	cfg, err := Load(filepath.Join("..", "..", "config", "config.deploy.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Mode != "release" || cfg.Server.Host != "0.0.0.0" || cfg.Database.Driver != "sqlite" || !cfg.Database.AutoMigrate || cfg.Database.Path != "/app/data/imagor-style.db" {
		t.Fatal("deployment must initialize persistent SQLite in release mode")
	}
	if !cfg.Gateway.Enabled || cfg.Gateway.SourceBaseURL != "http://app:8080" || cfg.Gateway.ImagorURL != "http://imagor:8000" || cfg.Gateway.PublicURL != "https://img.example.com" || cfg.Gateway.AllowPrivateSources {
		t.Fatal("deployment must use internal imagor/source URLs and explicit public URL")
	}
}
