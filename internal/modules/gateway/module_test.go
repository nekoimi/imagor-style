package gateway

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nekoimi/imagor-style/internal/config"
	"github.com/nekoimi/imagor-style/internal/framework"
	"github.com/nekoimi/imagor-style/internal/middleware"
	"github.com/nekoimi/imagor-style/internal/pkg/idgen"
	httptransport "github.com/nekoimi/imagor-style/internal/transport/http"
	"go.uber.org/zap"
)

func TestModuleCoexistsWithApplicationRoutes(t *testing.T) {
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	processor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("image"))
	}))
	defer processor.Close()
	cfg := config.DefaultConfig()
	cfg.Server.Mode = "test"
	cfg.Gateway = config.GatewayConfig{
		Enabled: true, ImagorURL: processor.URL, ImagorSecret: "test-secret",
		SourceBaseURL: "http://gateway:8080", RequestTimeout: time.Second,
		Styles: map[string]map[string]config.GatewaySnapshot{"thumbnail": {"v1": {GatewayStyle: config.GatewayStyle{Width: 300}, SourceURL: "https://assets.example/media/"}}},
	}
	router := httptransport.SetupRouter(cfg, zap.NewNop(), framework.NewHealthRegistry())
	router.Protected.GET("/test", func(c *gin.Context) { c.Status(200) })
	ctx := &framework.ModuleContext{Config: cfg, Router: router.Engine}
	if err := (&Module{}).Register(ctx); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		path string
		want int
	}{
		{"/health", 200}, {"/ready", 200}, {"/v1/test", 401},
		{"/folder/a.jpg?style=thumbnail", 200},
		{"/shop/missing/a.jpg", 404}, {"/unknown", 404},
	} {
		w := httptest.NewRecorder()
		router.Engine.ServeHTTP(w, httptest.NewRequest("GET", tt.path, nil))
		if w.Code != tt.want {
			t.Errorf("%s: %d, want %d", tt.path, w.Code, tt.want)
		}
	}
}

func TestStreamingAbortIsNotRewrittenAsJSON(t *testing.T) {
	router := gin.New()
	router.Use(middleware.Recovery(zap.NewNop()))
	router.GET("/abort", func(c *gin.Context) {
		panic(http.ErrAbortHandler)
	})
	defer func() {
		if recovered := recover(); recovered != http.ErrAbortHandler {
			t.Fatalf("streaming abort was swallowed: %v", recovered)
		}
	}()
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/abort", nil))
}
