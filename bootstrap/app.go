// Package bootstrap wires the application container together for the HTTP
// server and the CLI.
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	stdhttp "net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"iqroframework/app"
	"iqroframework/app/models"
	"iqroframework/routes"
	"iqroframework/system/auth"
	bootcache "iqroframework/system/cache"
	"iqroframework/system/config"
	"iqroframework/system/events"
	"iqroframework/system/health"
	iqhttp "iqroframework/system/http"
	"iqroframework/system/log"
	"iqroframework/system/middleware"
	"iqroframework/system/orm"
	"iqroframework/system/queue"
	"iqroframework/system/session"
	"iqroframework/system/storage"
	"iqroframework/system/view"
)

// Root returns the project root by walking up from the working directory until
// it finds go.mod.
func Root() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	current := dir
	for depth := 0; depth < 6; depth++ {
		if info, err := os.Stat(filepath.Join(current, "go.mod")); err == nil && !info.IsDir() {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	return dir
}

// New builds the application container. Database failures are reported on
// Container.DBErr so commands such as key:generate can still run.
func New() (*app.Container, error) {
	if err := os.Chdir(Root()); err != nil {
		return nil, err
	}
	_ = config.LoadEnv()

	cfg := config.Load()
	logger := log.New(cfg.Log.Level, cfg.Log.Path)

	for _, dir := range []string{
		"storage",
		filepath.Join("storage", "app"),
		filepath.Join("storage", "cache"),
		filepath.Join("storage", "logs"),
		"database",
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create %s: %w", dir, err)
		}
	}

	container := &app.Container{
		Config: cfg,
		Log:    logger,
		Events: events.New(),
		Health: health.NewRegistry(),
	}

	// Database.
	if driver, dsn, err := cfg.DatabaseDSN(); err != nil {
		container.DBErr = err
		logger.Warn("database configuration failed", map[string]any{"error": err.Error()})
	} else if db, err := orm.Open(driver, dsn); err != nil {
		container.DBErr = err
		logger.Warn("database connection failed", map[string]any{"error": err.Error()})
	} else {
		container.DB = db
		container.Users = models.NewUser(db)
	}

	// Cache.
	cacheManager, err := bootcache.NewManager(cfg.Cache.Driver, cfg.Cache.Path, cfg.Cache.Prefix, bootcache.RedisOptions{
		Addr:     cfg.Cache.Redis.Addr,
		Password: cfg.Cache.Redis.Password,
		DB:       cfg.Cache.Redis.DB,
	})
	if err != nil {
		return nil, err
	}
	container.Cache = cacheManager

	// Storage.
	storageManager, err := storage.NewManager(cfg.Storage.Disk, cfg.Storage.Path, cfg.Storage.URL, storage.S3Options{
		Key:       cfg.Storage.S3.Key,
		Secret:    cfg.Storage.S3.Secret,
		Region:    cfg.Storage.S3.Region,
		Bucket:    cfg.Storage.S3.Bucket,
		Endpoint:  cfg.Storage.S3.Endpoint,
		UseSSL:    cfg.Storage.S3.UseSSL,
		PublicURL: cfg.Storage.S3.PublicURL,
	})
	if err != nil {
		return nil, err
	}
	container.Storage = storageManager

	// Sessions and auth.
	container.Sessions = session.NewManager(session.Options{
		Cookie:   cfg.Session.Cookie,
		Lifetime: time.Duration(cfg.Session.Lifetime) * time.Minute,
		Secure:   cfg.Session.Secure,
		SameSite: sameSite(cfg.Session.SameSite),
		Path:     "/",
	})
	container.Auth = auth.NewManager(models.NewProvider(container.Users))

	// Validation database adapter.
	if container.DB != nil {
		container.Validator = validationDB{db: container.DB}
	}

	// Queue.
	registry := queue.NewRegistry()
	queueManager, err := queue.NewManager(cfg.Queue.Connection, container.DB, registry, logger)
	if err != nil {
		logger.Warn("queue configuration failed", map[string]any{"error": err.Error()})
	} else {
		container.Queue = queueManager
	}

	// Views.
	engine := view.New(cfg.View.Path)
	engine.AppName = cfg.App.Name
	engine.AppURL = cfg.App.URL
	engine.Debug = cfg.App.Debug
	engine.Env = config.Get
	container.Views = engine

	// Router and global middleware.
	router := iqhttp.NewRouter()
	engine.URL = router.URL
	container.Router = router

	router.Use(
		middleware.Recover(logger, cfg.App.Debug),
		middleware.RequestID(),
		middleware.Logger(logger),
		middleware.SecurityHeaders(),
	)

	// Health probes.
	container.Health.Add("database", func(ctx context.Context) error {
		if container.DB == nil {
			if container.DBErr != nil {
				return container.DBErr
			}
			return errors.New("database is not configured")
		}
		return container.DB.PingContext(ctx)
	})
	container.Health.Add("storage", func(_ context.Context) error {
		path := filepath.Join(Root(), "storage")
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("storage directory [%s] is not available", path)
		}
		probe, err := os.CreateTemp(path, ".health-*")
		if err != nil {
			return fmt.Errorf("storage directory [%s] is not writable", path)
		}
		name := probe.Name()
		_ = probe.Close()
		_ = os.Remove(name)
		return nil
	})

	routes.Register(container)

	return container, nil
}

func sameSite(value string) stdhttp.SameSite {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "strict":
		return stdhttp.SameSiteStrictMode
	case "none":
		return stdhttp.SameSiteNoneMode
	default:
		return stdhttp.SameSiteLaxMode
	}
}

type validationDB struct {
	db *orm.DB
}

func (v validationDB) Unique(table, column string, value any, exceptID string) (bool, error) {
	if v.db == nil {
		return false, nil
	}
	query := v.db.Table(table).Where(column, value)
	if exceptID != "" {
		query = query.Where("id", "!=", exceptID)
	}
	count, err := query.Count()
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (v validationDB) Exists(table, column string, value any) (bool, error) {
	if v.db == nil {
		return false, nil
	}
	count, err := v.db.Table(table).Where(column, value).Count()
	if err != nil {
		return false, err
	}
	return count > 0, nil
}
