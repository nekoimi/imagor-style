//go:build integration

package integration_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"go.uber.org/zap"

	"github.com/nekoimi/imagor-style/internal/config"
	userdomain "github.com/nekoimi/imagor-style/internal/domain/user"
	"github.com/nekoimi/imagor-style/internal/pkg/database"
	"github.com/nekoimi/imagor-style/internal/repository"
)

func TestPostgresMigrationAndUniqueConstraints(t *testing.T) {
	databaseURL := envOrDefault("INTEGRATION_DATABASE_URL", "postgres://postgres:postgres@localhost:5432/imagor_style_test?sslmode=disable")
	m := newMigrator(t, databaseURL)
	if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("reset migrations: %v", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("apply migrations: %v", err)
	}
	t.Cleanup(func() {
		_ = m.Down()
		_, _ = m.Close()
	})

	cfg := config.DefaultConfig().Database
	cfg.Host = "localhost"
	cfg.Port = "5432"
	cfg.User = "postgres"
	cfg.Password = "postgres"
	cfg.DBName = "imagor_style_test"
	db, err := database.NewPostgresDB(cfg, zap.NewNop(), "test")
	if err != nil {
		t.Fatalf("connect database: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql.DB: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	repo := repository.NewUserRepository(db)
	ctx := context.Background()
	first := &userdomain.User{ID: 1, Username: "integration-one", Email: "integration@example.com", Password: "hash"}
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("create first user: %v", err)
	}
	duplicate := &userdomain.User{ID: 2, Username: "integration-two", Email: first.Email, Password: "hash"}
	if err := repo.Create(ctx, duplicate); err == nil {
		t.Fatal("expected duplicate email constraint error")
	}
}

func newMigrator(t *testing.T, databaseURL string) *migrate.Migrate {
	t.Helper()
	migrations, err := fs.Sub(os.DirFS(".."), "migrations")
	if err != nil {
		t.Fatalf("open migrations: %v", err)
	}
	source, err := iofs.New(migrations, ".")
	if err != nil {
		t.Fatalf("create migration source: %v", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, databaseURL)
	if err != nil {
		_ = source.Close()
		t.Fatalf("create migrator: %v", err)
	}
	return m
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
