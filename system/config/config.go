package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Config is the typed application configuration. It is assembled from the
// process environment by Load.
type Config struct {
	App      AppConfig
	Database DatabaseConfig
	Cache    CacheConfig
	Storage  StorageConfig
	Session  SessionConfig
	Queue    QueueConfig
	Log      LogConfig
	View     ViewConfig
}

type AppConfig struct {
	Name  string
	Env   string
	Debug bool
	URL   string
	Key   string
	Port  string
}

type DatabaseConfig struct {
	Connection  string
	Host        string
	Port        string
	Database    string
	Username    string
	Password    string
	Path        string
	DSN         string
	ForeignKeys bool
}

type CacheConfig struct {
	Driver string
	Prefix string
	Path   string
	Redis  RedisConfig
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

type StorageConfig struct {
	Disk string
	Path string
	URL  string
	S3   S3Config
}

type S3Config struct {
	Key       string
	Secret    string
	Region    string
	Bucket    string
	Endpoint  string
	UseSSL    bool
	PublicURL string
}

type SessionConfig struct {
	Cookie   string
	Lifetime int // minutes
	Secure   bool
	SameSite string
}

type QueueConfig struct {
	Connection string
}

type LogConfig struct {
	Level string
	Path  string
}

type ViewConfig struct {
	Path  string
	Cache bool
}

// Load builds a Config from the current environment.
func Load() *Config {
	return &Config{
		App: AppConfig{
			Name:  Get("APP_NAME", "Iqro"),
			Env:   Get("APP_ENV", "production"),
			Debug: Bool("APP_DEBUG", false),
			URL:   strings.TrimRight(Get("APP_URL", "http://127.0.0.1:8080"), "/"),
			Key:   Get("APP_KEY", ""),
			Port:  Get("PORT", Get("APP_PORT", "8080")),
		},
		Database: DatabaseConfig{
			Connection:  Get("DB_CONNECTION", "sqlite"),
			Host:        Get("DB_HOST", "127.0.0.1"),
			Port:        Get("DB_PORT", defaultDBPort(Get("DB_CONNECTION", "sqlite"))),
			Database:    Get("DB_DATABASE", "iqro"),
			Username:    Get("DB_USERNAME", "root"),
			Password:    Get("DB_PASSWORD", ""),
			Path:        Get("DB_PATH", "database/database.sqlite"),
			DSN:         Get("DB_DSN", ""),
			ForeignKeys: Bool("DB_FOREIGN_KEYS", true),
		},
		Cache: CacheConfig{
			Driver: Get("CACHE_DRIVER", "file"),
			Prefix: Get("CACHE_PREFIX", "iqro"),
			Path:   Get("CACHE_PATH", "storage/cache"),
			Redis: RedisConfig{
				Addr:     Get("REDIS_HOST", "127.0.0.1") + ":" + Get("REDIS_PORT", "6379"),
				Password: Get("REDIS_PASSWORD", ""),
				DB:       Int("REDIS_DB", 0),
			},
		},
		Storage: StorageConfig{
			Disk: Get("STORAGE_DISK", "local"),
			Path: Get("STORAGE_PATH", "storage/app"),
			URL:  strings.TrimRight(Get("STORAGE_URL", "/storage"), "/"),
			S3: S3Config{
				Key:       Get("S3_KEY", Get("AWS_ACCESS_KEY_ID", "")),
				Secret:    Get("S3_SECRET", Get("AWS_SECRET_ACCESS_KEY", "")),
				Region:    Get("S3_REGION", "us-east-1"),
				Bucket:    Get("S3_BUCKET", ""),
				Endpoint:  Get("S3_ENDPOINT", ""),
				UseSSL:    Bool("S3_USE_SSL", true),
				PublicURL: strings.TrimRight(Get("S3_PUBLIC_URL", ""), "/"),
			},
		},
		Session: SessionConfig{
			Cookie:   Get("SESSION_COOKIE", "iqro_session"),
			Lifetime: Int("SESSION_LIFETIME", 120),
			Secure:   Bool("SESSION_SECURE", false),
			SameSite: Get("SESSION_SAME_SITE", "lax"),
		},
		Queue: QueueConfig{Connection: Get("QUEUE_CONNECTION", "sync")},
		Log: LogConfig{
			Level: Get("LOG_LEVEL", "info"),
			Path:  Get("LOG_PATH", "storage/logs/app.log"),
		},
		View: ViewConfig{
			Path:  Get("VIEW_PATH", "app/views"),
			Cache: Bool("VIEW_CACHE", false),
		},
	}
}

// IsProduction reports whether the app runs in production.
func (c *Config) IsProduction() bool { return c.App.Env == "production" }

// IsLocal reports whether the app runs locally.
func (c *Config) IsLocal() bool { return c.App.Env == "local" }

// DatabaseDSN returns the driver name and DSN for the configured connection.
func (c *Config) DatabaseDSN() (string, string, error) {
	if c.Database.DSN != "" {
		return normalizeDriver(c.Database.Connection), c.Database.DSN, nil
	}
	switch normalizeDriver(c.Database.Connection) {
	case "sqlite":
		path := c.Database.Path
		if path == "" {
			path = ":memory:"
		}
		if path != ":memory:" && !strings.HasPrefix(path, "file:") {
			if err := os.MkdirAll(dirOf(path), 0o755); err != nil {
				return "", "", err
			}
		}
		dsn := path
		if strings.HasPrefix(dsn, ":memory:") {
			dsn = "file::memory:?cache=shared"
		}
		if c.Database.ForeignKeys {
			if strings.Contains(dsn, "?") {
				dsn += "&_pragma=foreign_keys(1)"
			} else {
				dsn += "?_pragma=foreign_keys(1)"
			}
		}
		return "sqlite", dsn, nil
	case "mysql", "mariadb":
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&charset=utf8mb4&loc=Local",
			c.Database.Username, c.Database.Password, c.Database.Host, c.Database.Port, c.Database.Database)
		return "mysql", dsn, nil
	case "pgsql", "postgres", "postgresql":
		sslmode := "disable"
		if c.IsProduction() {
			sslmode = "require"
		}
		dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
			c.Database.Host, c.Database.Port, c.Database.Username, c.Database.Password, c.Database.Database, sslmode)
		return "postgres", dsn, nil
	default:
		return "", "", fmt.Errorf("unsupported database connection %q", c.Database.Connection)
	}
}

func normalizeDriver(driver string) string {
	switch strings.ToLower(driver) {
	case "mariadb":
		return "mysql"
	case "postgresql", "pgsql":
		return "postgres"
	case "sqlite3":
		return "sqlite"
	}
	return strings.ToLower(driver)
}

func defaultDBPort(connection string) string {
	switch normalizeDriver(connection) {
	case "mysql":
		return "3306"
	case "postgres":
		return "5432"
	}
	return ""
}

func dirOf(path string) string {
	if index := strings.LastIndexAny(path, `/\`); index >= 0 {
		return path[:index]
	}
	return "."
}

// AppURL joins the application URL with a path.
func (c *Config) AppURL(path string) string {
	if path == "" {
		return c.App.URL
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if c.App.URL == "" {
		return path
	}
	return c.App.URL + path
}

// CookieDomain is reserved for future multi-domain deployments.
func (c *Config) CookieDomain() string {
	if value := Get("SESSION_DOMAIN", ""); value != "" {
		return value
	}
	if parsed, err := url.Parse(c.App.URL); err == nil {
		return parsed.Hostname()
	}
	return ""
}

// CacheTTLSeconds converts a duration in minutes to seconds.
func MinutesToSeconds(minutes string) int {
	value, err := strconv.Atoi(minutes)
	if err != nil || value < 0 {
		return 0
	}
	return value * 60
}
