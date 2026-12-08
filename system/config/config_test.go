package config

import (
	"strings"
	"testing"
)

func TestLoadDefaultsAndTypes(t *testing.T) {
	t.Setenv("APP_NAME", "Iqro Test")
	t.Setenv("APP_ENV", "local")
	t.Setenv("APP_DEBUG", "true")
	t.Setenv("APP_PORT", "9090")
	t.Setenv("SESSION_LIFETIME", "45")
	t.Setenv("REDIS_DB", "2")

	cfg := Load()
	if cfg.App.Name != "Iqro Test" || cfg.App.Env != "local" || !cfg.App.Debug {
		t.Fatalf("unexpected app config %#v", cfg.App)
	}
	if cfg.App.Port != "9090" {
		t.Fatalf("expected port 9090, got %q", cfg.App.Port)
	}
	if cfg.Session.Lifetime != 45 {
		t.Fatalf("expected lifetime 45, got %d", cfg.Session.Lifetime)
	}
	if cfg.Cache.Redis.DB != 2 {
		t.Fatalf("expected redis db 2, got %d", cfg.Cache.Redis.DB)
	}
	if !cfg.IsLocal() || cfg.IsProduction() {
		t.Fatal("expected the local environment")
	}
}

func TestSQLiteDSN(t *testing.T) {
	t.Setenv("DB_CONNECTION", "sqlite")
	t.Setenv("DB_PATH", ":memory:")
	t.Setenv("DB_FOREIGN_KEYS", "true")

	driver, dsn, err := Load().DatabaseDSN()
	if err != nil {
		t.Fatal(err)
	}
	if driver != "sqlite" {
		t.Fatalf("expected sqlite, got %q", driver)
	}
	if !strings.HasPrefix(dsn, "file::memory:?cache=shared") || !strings.Contains(dsn, "foreign_keys(1)") {
		t.Fatalf("unexpected dsn %q", dsn)
	}
}

func TestMySQLDSN(t *testing.T) {
	t.Setenv("DB_CONNECTION", "mariadb")
	t.Setenv("DB_HOST", "db.local")
	t.Setenv("DB_PORT", "3307")
	t.Setenv("DB_DATABASE", "iqro")
	t.Setenv("DB_USERNAME", "app")
	t.Setenv("DB_PASSWORD", "secret")

	driver, dsn, err := Load().DatabaseDSN()
	if err != nil {
		t.Fatal(err)
	}
	if driver != "mysql" {
		t.Fatalf("expected mysql, got %q", driver)
	}
	expected := "app:secret@tcp(db.local:3307)/iqro?parseTime=true&charset=utf8mb4&loc=Local"
	if dsn != expected {
		t.Fatalf("unexpected dsn %q", dsn)
	}
}

func TestUnsupportedDriver(t *testing.T) {
	t.Setenv("DB_CONNECTION", "oracle")
	if _, _, err := Load().DatabaseDSN(); err == nil {
		t.Fatal("expected an unsupported driver error")
	}
}

func TestAppURL(t *testing.T) {
	t.Setenv("APP_URL", "https://example.com/")
	cfg := Load()
	if got := cfg.AppURL("/docs"); got != "https://example.com/docs" {
		t.Fatalf("unexpected url %q", got)
	}
	if got := cfg.AppURL(""); got != "https://example.com" {
		t.Fatalf("unexpected url %q", got)
	}
}
