package config

import (
	"path/filepath"
	"testing"
	"time"
)

func TestGatewayConfigValidation(t *testing.T) {
	valid := func() GatewayConfig {
		return GatewayConfig{
			Enabled: true, ImagorURL: "http://imagor:8000", ImagorSecret: "test-secret",
			SourceBaseURL: "http://gateway:8080", RequestTimeout: time.Second,
			Styles: map[string]map[string]GatewaySnapshot{"thumbnail": {"v1": {GatewayStyle: GatewayStyle{Width: 300, Fit: "contain"}, SourceURL: "https://assets.example/media/"}}},
		}
	}
	tests := []struct {
		name   string
		change func(*GatewayConfig)
	}{
		{"missing secret", func(c *GatewayConfig) { c.ImagorSecret = "" }},
		{"unsafe still requires relay secret", func(c *GatewayConfig) { c.ImagorUnsafe = true; c.ImagorSecret = "" }},
		{"unsafe rejects blank secret", func(c *GatewayConfig) { c.ImagorUnsafe = true; c.ImagorSecret = " \t\n" }},
		{"unsafe rejects placeholder secret", func(c *GatewayConfig) { c.ImagorUnsafe = true; c.ImagorSecret = "change-me-in-production" }},
		{"bad imagor", func(c *GatewayConfig) { c.ImagorURL = "file:///etc/passwd" }},
		{"bad relay", func(c *GatewayConfig) { c.SourceBaseURL = "//gateway" }},
		{"bad default source", func(c *GatewayConfig) { c.DefaultSourceURL = "file:///images" }},
		{"timeout", func(c *GatewayConfig) { c.RequestTimeout = -time.Second }},
		{"revision", func(c *GatewayConfig) {
			c.Styles["thumbnail"]["latest"] = GatewaySnapshot{GatewayStyle: GatewayStyle{Width: 300}}
		}},
		{"unbounded dimensions", func(c *GatewayConfig) {
			c.Styles["thumbnail"]["v1"] = GatewaySnapshot{GatewayStyle: GatewayStyle{Width: 100000}}
		}},
		{"invalid format", func(c *GatewayConfig) {
			c.Styles["thumbnail"]["v1"] = GatewaySnapshot{GatewayStyle: GatewayStyle{Width: 300, Format: "svg"}}
		}},
		{"invalid cover", func(c *GatewayConfig) {
			c.Styles["thumbnail"]["v1"] = GatewaySnapshot{GatewayStyle: GatewayStyle{Width: 300, Fit: "cover"}}
		}},
		{"raw filters", func(c *GatewayConfig) {
			c.Styles["thumbnail"]["v1"] = GatewaySnapshot{GatewayStyle: GatewayStyle{Width: 300, Position: "filters:watermark(foo)"}}
		}},
	}
	if err := valid().Validate(); err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid()
			tt.change(&cfg)
			if cfg.Validate() == nil {
				t.Fatal("invalid gateway config accepted")
			}
		})
	}
}

func TestGatewayPathsAndURLs(t *testing.T) {
	for _, raw := range []string{
		"file:///etc/passwd", "https://user:pass@example.com/a", "https://example.com/a#fragment",
		"https://example.com/media/../a.jpg", "https://example.com/media/%252e%252e/a.jpg",
		"https://example.com/media/%5c/a.jpg", "https://example.com/media//a.jpg",
	} {
		if _, err := ParseGatewayURL(raw, true); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	for _, raw := range []string{
		"https://assets.example/media/%E7%8C%AB%20a%23%25.jpg",
		"https://assets.example/media/a.jpg?token=a%2Bb%2Fc%3D&expires=123",
	} {
		u, err := ParseGatewayURL(raw, true)
		if err != nil || u.String() != raw {
			t.Errorf("URL roundtrip: %s: %v", raw, err)
		}
	}
}

func TestLoadStandaloneGatewayConfig(t *testing.T) {
	t.Setenv("IMAGOR_SECRET", "from-environment")
	t.Setenv("GATEWAY_SOURCE_BASE_URL", "http://gateway:8080")
	cfg, err := LoadFor(filepath.Join("..", "..", "config", "config.gateway.yaml"), ValidationRequirements{HTTP: true})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Gateway.ImagorSecret != "from-environment" || cfg.Gateway.SourceBaseURL != "http://gateway:8080" {
		t.Fatal("gateway environment overrides were not loaded")
	}
	if cfg.Gateway.Styles["thumbnail"]["v2"].Position != "top" {
		t.Fatal("versioned styles not loaded")
	}
}
