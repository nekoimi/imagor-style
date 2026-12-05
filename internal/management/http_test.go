package management

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nekoimi/imagor-style/internal/config"
	userdomain "github.com/nekoimi/imagor-style/internal/domain/user"
	"github.com/nekoimi/imagor-style/internal/middleware"
	"github.com/nekoimi/imagor-style/internal/modules/auth"
	"github.com/nekoimi/imagor-style/internal/pkg/database"
	"github.com/nekoimi/imagor-style/internal/pkg/errcode"
	"github.com/nekoimi/imagor-style/internal/pkg/idgen"
	"github.com/nekoimi/imagor-style/internal/pkg/resp"
	"github.com/nekoimi/imagor-style/internal/repository"
	"go.uber.org/zap"
)

func testManagement(t *testing.T, processor string) (*Store, *gin.Engine) {
	t.Helper()
	if err := idgen.Init(1); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	cfg.Database.Driver = "sqlite"
	cfg.Database.Path = filepath.Join(t.TempDir(), "test.db")
	db, err := database.Open(cfg.Database, zap.NewNop(), "test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB, _ := db.DB(); _ = sqlDB.Close() })
	if err := db.AutoMigrate(&userdomain.User{}, &Row{}); err != nil {
		t.Fatal(err)
	}
	cfg.Gateway.Enabled = true
	cfg.Gateway.ImagorSecret = "test-secret"
	cfg.Gateway.ImagorURL = processor
	store := NewStore(db, cfg.Gateway)
	if err := store.Initialize(); err != nil {
		t.Fatal(err)
	}
	gin.SetMode("test")
	router := gin.New()
	router.Use(middleware.Recovery(zap.NewNop()))
	api := router.Group("/v1")
	protected := api.Group("")
	protected.Use(middleware.JWTAuth("test-secret"))
	h := NewHandler(store)
	h.Register(protected, zap.NewNop())
	router.NoRoute(gin.WrapH(h))
	login := auth.NewHandler(auth.NewService(repository.NewUserRepository(db), "test-secret", cfg.Gateway.RequestTimeout))
	api.POST("/auth/login", resp.Handle(login.Login, zap.NewNop()))
	return store, router
}

func doJSON(t *testing.T, router http.Handler, method, path, token string, body any, want int) json.RawMessage {
	t.Helper()
	data, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s: want %d got %d: %s", method, path, want, w.Code, w.Body.String())
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &envelope)
	return envelope.Data
}

func setupAdmin(t *testing.T, store *Store, router http.Handler) string {
	t.Helper()
	credentials, err := store.BootstrapAdmin(context.Background())
	if err != nil || credentials == nil {
		t.Fatalf("bootstrap failed: %v", err)
	}
	raw := doJSON(t, router, "POST", "/v1/auth/login", "", map[string]any{"account": credentials.Account, "password": credentials.Password}, 200)
	var result struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || result.Token == "" {
		t.Fatalf("login failed: %s", raw)
	}
	return result.Token
}

func TestBootstrapPersistsUserProfile(t *testing.T) {
	store, router := testManagement(t, "http://localhost:8000")
	setupAdmin(t, store, router)
	var user userdomain.User
	if err := store.DB.First(&user).Error; err != nil {
		t.Fatal(err)
	}
	if user.CreatedAt.IsZero() {
		t.Fatal("created_at missing")
	}
}

func TestConcurrentCatalogWrites(t *testing.T) {
	store, _ := testManagement(t, "http://localhost:8000")
	results := make(chan error, 2)
	barrier := make(chan struct{})
	var ready sync.WaitGroup
	ready.Add(2)
	for range 2 {
		go func() {
			_, err := store.Mutate(context.Background(), 1, func(c *Catalog) error { ready.Done(); <-barrier; return nil })
			results <- err
		}()
	}
	ready.Wait()
	close(barrier)
	winners := 0
	for range 2 {
		err := <-results
		if err == nil {
			winners++
			continue
		}
		var app *errcode.AppError
		if !errors.As(err, &app) || app.Code != errcode.Conflict {
			t.Fatalf("unexpected concurrent write error: %v", err)
		}
	}
	if winners != 1 {
		t.Fatalf("expected one committed write, got %d", winners)
	}

}
