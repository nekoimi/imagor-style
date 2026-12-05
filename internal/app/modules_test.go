package app

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/nekoimi/imagor-style/internal/config"
	"github.com/nekoimi/imagor-style/internal/framework"
	"github.com/nekoimi/imagor-style/internal/pkg/idgen"
	httptransport "github.com/nekoimi/imagor-style/internal/transport/http"
	"go.uber.org/zap"
)

func TestApplicationModules(t *testing.T) {
	want := []string{"auth", "gateway", "management", "user"}
	modules := registeredModules()
	if len(modules) != len(want) {
		t.Fatalf("unexpected modules: %v", modules)
	}
	for i, module := range modules {
		if module.Name() != want[i] {
			t.Errorf("module %d: %s, want %s", i, module.Name(), want[i])
		}
	}
}

func TestRetainedRoutesAndSwagger(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	cfg.Server.Mode = "test"
	logger := zap.NewNop()
	router := httptransport.SetupRouter(cfg, logger, framework.NewHealthRegistry())
	ctx := &framework.ModuleContext{Config: cfg, Logger: logger, Router: router.Engine, API: router.API, Protected: router.Protected}
	if err := framework.RegisterModules(ctx, registeredModules()...); err != nil {
		t.Fatal(err)
	}
	for _, route := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/health", 200},
		{"GET", "/v1/users/profile", 401},
		{"POST", "/v1/auth/register", 404},
		{"GET", "/v1/setup", 404},
		{"POST", "/v1/setup", 404},
		{"POST", "/v1/upload", 404},
		{"GET", "/ws/v1/chat", 404},
	} {
		response := httptest.NewRecorder()
		router.Engine.ServeHTTP(response, httptest.NewRequest(route.method, route.path, nil))
		if response.Code != route.want {
			t.Errorf("%s %s: got %d, want %d", route.method, route.path, response.Code, route.want)
		}
	}
	response := httptest.NewRecorder()
	router.Engine.ServeHTTP(response, httptest.NewRequest("GET", "/swagger/doc.json", nil))
	var document struct {
		Paths map[string]json.RawMessage `json:"paths"`
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &document) != nil {
		t.Fatalf("Swagger is unavailable: %d %s", response.Code, response.Body.String())
	}
	if len(document.Paths) < 2 || document.Paths["/auth/login"] == nil || document.Paths["/users/profile"] == nil {
		t.Fatalf("Swagger still contains retired routes: %v", document.Paths)
	}
	if document.Paths["/setup"] != nil {
		t.Fatal("Swagger still advertises public administrator setup")
	}
}
