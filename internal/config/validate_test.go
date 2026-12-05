package config

import (
	"strings"
	"testing"
)

func TestValidateRejectsReleaseSecretPlaceholder(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Server.Mode = "release"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "jwt secret") {
		t.Fatalf("expected jwt secret error, got %v", err)
	}
}

func TestStandaloneGatewayDoesNotRequireAuthOrDatabase(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Server.Mode = "release"
	cfg.JWT.Secret = ""
	cfg.Database.Host = ""
	if err := cfg.ValidateFor(ValidationRequirements{HTTP: true}); err != nil {
		t.Fatal(err)
	}
}

func TestValidateHTTPSettings(t *testing.T) {
	for _, change := range []func(*Config){
		func(c *Config) { c.Server.ReadTimeout = 0 },
		func(c *Config) { c.Server.Timezone = "invalid/timezone" },
		func(c *Config) { c.RateLimit.Enabled = true; c.RateLimit.RPS = 0 },
	} {
		cfg := DefaultConfig()
		change(cfg)
		if cfg.Validate() == nil {
			t.Fatal("invalid HTTP configuration accepted")
		}
	}
}
