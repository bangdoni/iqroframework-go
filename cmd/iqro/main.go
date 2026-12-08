// Command iqro is the application's command line interface.
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"iqroframework/app"
	"iqroframework/bootstrap"
	"iqroframework/database/migrations"
	"iqroframework/database/seeds"
	"iqroframework/system/console"
	"iqroframework/system/orm"
	"iqroframework/system/security"
)

func main() {
	kernel := console.New()
	registerCommands(kernel)
	os.Exit(kernel.Run(context.Background(), os.Args[1:]))
}

func registerCommands(kernel *console.Kernel) {
	kernel.Register(&console.Command{
		Name:        "serve",
		Description: "Start the HTTP server",
		Usage:       "iqro serve",
		Run:         runServe,
	})

	kernel.Register(&console.Command{
		Name:        "migrate",
		Description: "Run pending database migrations",
		Usage:       "iqro migrate",
		Run:         runMigrate,
	})
	kernel.Register(&console.Command{
		Name:        "migrate:rollback",
		Description: "Roll back the last migration batch",
		Usage:       "iqro migrate:rollback [--step=1]",
		Run:         runMigrateRollback,
	})
	kernel.Register(&console.Command{
		Name:        "migrate:reset",
		Description: "Roll back every migration",
		Usage:       "iqro migrate:reset",
		Run:         runMigrateReset,
	})
	kernel.Register(&console.Command{
		Name:        "migrate:fresh",
		Description: "Drop all tables and run every migration",
		Usage:       "iqro migrate:fresh",
		Run:         runMigrateFresh,
	})
	kernel.Register(&console.Command{
		Name:        "migrate:status",
		Description: "Show the status of every migration",
		Usage:       "iqro migrate:status",
		Run:         runMigrateStatus,
	})
	kernel.Register(&console.Command{
		Name:        "db:seed",
		Description: "Run database seeders",
		Usage:       "iqro db:seed [--class=UserSeeder]",
		Run:         runSeed,
	})

	kernel.Register(&console.Command{
		Name:        "cache:clear",
		Description: "Flush the cache",
		Usage:       "iqro cache:clear",
		Run:         runCacheClear,
	})
	kernel.Register(&console.Command{
		Name:        "cache:forget",
		Description: "Remove a single cache key",
		Usage:       "iqro cache:forget <key>",
		Run:         runCacheForget,
	})

	kernel.Register(&console.Command{
		Name:        "route:list",
		Description: "List every registered route",
		Usage:       "iqro route:list",
		Run:         runRouteList,
	})
	kernel.Register(&console.Command{
		Name:        "middleware:list",
		Description: "List the framework middleware",
		Usage:       "iqro middleware:list",
		Run:         runMiddlewareList,
	})

	kernel.Register(&console.Command{
		Name:        "queue:work",
		Description: "Process queued jobs",
		Usage:       "iqro queue:work [--once] [--sleep=1]",
		Run:         runQueueWork,
	})

	kernel.Register(&console.Command{
		Name:        "key:generate",
		Description: "Generate and store an APP_KEY",
		Usage:       "iqro key:generate",
		Run:         runKeyGenerate,
	})

	kernel.Register(&console.Command{
		Name:        "make:controller",
		Description: "Generate a controller",
		Usage:       "iqro make:controller Name",
		Run:         runMakeController,
	})
	kernel.Register(&console.Command{
		Name:        "make:model",
		Description: "Generate a model",
		Usage:       "iqro make:model Name",
		Run:         runMakeModel,
	})
	kernel.Register(&console.Command{
		Name:        "make:migration",
		Description: "Generate a migration",
		Usage:       "iqro make:migration create_things_table",
		Run:         runMakeMigration,
	})
	kernel.Register(&console.Command{
		Name:        "make:middleware",
		Description: "Generate a middleware",
		Usage:       "iqro make:middleware Name",
		Run:         runMakeMiddleware,
	})

	kernel.Register(&console.Command{
		Name:        "test",
		Description: "Run the Go test suite",
		Usage:       "iqro test [go test flags]",
		Run:         runTest,
	})
}

// withApp builds the container for commands that need application services.
func withApp(fn func(*app.Container) error) error {
	container, err := bootstrap.New()
	if err != nil {
		return err
	}
	return fn(container)
}

func requireDB(container *app.Container) (*orm.DB, error) {
	if container.DB != nil {
		return container.DB, nil
	}
	if container.DBErr != nil {
		return nil, fmt.Errorf("database unavailable: %w", container.DBErr)
	}
	return nil, errors.New("database is not configured")
}

func runServe(_ context.Context, kernel *console.Kernel, _ []string) error {
	return withApp(func(container *app.Container) error {
		if container.DB == nil {
			kernel.Println("Warning: database is unavailable; /health will report an error.")
			if container.DBErr != nil {
				kernel.Println("Reason:", container.DBErr)
			}
		}
		return bootstrap.Serve(container)
	})
}

func runMigrate(_ context.Context, kernel *console.Kernel, _ []string) error {
	return withApp(func(container *app.Container) error {
		db, err := requireDB(container)
		if err != nil {
			return err
		}
		migrator := orm.NewMigrator(db)
		applied, err := migrator.Run(migrations.All())
		if err != nil {
			return err
		}
		if len(applied) == 0 {
			kernel.Println("Nothing to migrate.")
			return nil
		}
		for _, name := range applied {
			kernel.Println("Migrated:", name)
		}
		kernel.Printf("Applied %d migration(s).\n", len(applied))
		return nil
	})
}

func runMigrateRollback(_ context.Context, kernel *console.Kernel, args []string) error {
	return withApp(func(container *app.Container) error {
		db, err := requireDB(container)
		if err != nil {
			return err
		}
		steps := 1
		if value := console.Flag(args, "step", ""); value != "" {
			if _, err := fmt.Sscanf(value, "%d", &steps); err != nil || steps < 1 {
				return fmt.Errorf("invalid --step value %q", value)
			}
		}
		rolledBack, err := orm.NewMigrator(db).Rollback(migrations.All(), steps)
		if err != nil {
			return err
		}
		if len(rolledBack) == 0 {
			kernel.Println("Nothing to roll back.")
			return nil
		}
		for _, name := range rolledBack {
			kernel.Println("Rolled back:", name)
		}
		kernel.Printf("Rolled back %d migration(s).\n", len(rolledBack))
		return nil
	})
}

func runMigrateReset(_ context.Context, kernel *console.Kernel, _ []string) error {
	return withApp(func(container *app.Container) error {
		db, err := requireDB(container)
		if err != nil {
			return err
		}
		rolledBack, err := orm.NewMigrator(db).Reset(migrations.All())
		if err != nil {
			return err
		}
		for _, name := range rolledBack {
			kernel.Println("Rolled back:", name)
		}
		kernel.Printf("Reset %d migration(s).\n", len(rolledBack))
		return nil
	})
}

func runMigrateFresh(_ context.Context, kernel *console.Kernel, _ []string) error {
	return withApp(func(container *app.Container) error {
		db, err := requireDB(container)
		if err != nil {
			return err
		}
		applied, err := orm.NewMigrator(db).Fresh(migrations.All())
		if err != nil {
			return err
		}
		for _, name := range applied {
			kernel.Println("Migrated:", name)
		}
		kernel.Printf("Rebuilt the schema with %d migration(s).\n", len(applied))
		return nil
	})
}

func runMigrateStatus(_ context.Context, kernel *console.Kernel, _ []string) error {
	return withApp(func(container *app.Container) error {
		db, err := requireDB(container)
		if err != nil {
			return err
		}
		statuses, err := orm.NewMigrator(db).Status(migrations.All())
		if err != nil {
			return err
		}
		kernel.Printf("%-48s %-6s %s\n", "Migration", "Ran", "Batch")
		for _, status := range statuses {
			ran := "No"
			batch := "-"
			if status.Ran {
				ran = "Yes"
				batch = fmt.Sprintf("%d", status.Batch)
			}
			kernel.Printf("%-48s %-6s %s\n", status.Name, ran, batch)
		}
		return nil
	})
}

func runSeed(_ context.Context, kernel *console.Kernel, args []string) error {
	return withApp(func(container *app.Container) error {
		db, err := requireDB(container)
		if err != nil {
			return err
		}
		if class := console.Flag(args, "class", ""); class != "" {
			if err := seeds.RunNamed(db, class); err != nil {
				return err
			}
			kernel.Println("Seeded:", class)
			return nil
		}
		if err := seeds.RunAll(db); err != nil {
			return err
		}
		kernel.Println("Database seeded.")
		return nil
	})
}

func runCacheClear(_ context.Context, kernel *console.Kernel, _ []string) error {
	return withApp(func(container *app.Container) error {
		if container.Cache == nil {
			return errors.New("cache is not configured")
		}
		if !container.Cache.Flush() {
			return errors.New("cache could not be flushed")
		}
		kernel.Println("Cache cleared.")
		return nil
	})
}

func runCacheForget(_ context.Context, kernel *console.Kernel, args []string) error {
	key := console.Arg(args, 0)
	if key == "" {
		return errors.New("usage: iqro cache:forget <key>")
	}
	return withApp(func(container *app.Container) error {
		if container.Cache == nil {
			return errors.New("cache is not configured")
		}
		container.Cache.Forget(key)
		kernel.Println("Forgot:", key)
		return nil
	})
}

func runRouteList(_ context.Context, kernel *console.Kernel, _ []string) error {
	return withApp(func(container *app.Container) error {
		kernel.Printf("%-6s %-32s %s\n", "Method", "Pattern", "Name")
		for _, route := range container.Router.Routes() {
			kernel.Printf("%-6s %-32s %s\n", route.Method, route.Pattern, route.Name)
		}
		return nil
	})
}

func runMiddlewareList(_ context.Context, kernel *console.Kernel, _ []string) error {
	entries := []struct{ name, description string }{
		{"Session", "Loads and saves the session cookie"},
		{"CSRF", "Rejects unsafe requests without a valid token"},
		{"Auth", "Requires an authenticated user"},
		{"Guest", "Allows only guests; redirects authenticated users"},
		{"Recover", "Converts panics into 500 responses"},
		{"RequestID", "Assigns and echoes X-Request-ID"},
		{"Logger", "Logs every request"},
		{"ParseBody", "Parses and caches the request body"},
		{"CORS", "Adds Access-Control-* headers and answers preflight"},
		{"SecurityHeaders", "Adds defensive response headers"},
		{"HTTPS", "Redirects insecure requests"},
		{"Throttle", "Rate limits by client and route"},
		{"SetHeader", "Sets a static response header"},
	}
	kernel.Printf("%-18s %s\n", "Middleware", "Description")
	for _, entry := range entries {
		kernel.Printf("%-18s %s\n", entry.name, entry.description)
	}
	return nil
}

func runQueueWork(ctx context.Context, kernel *console.Kernel, args []string) error {
	return withApp(func(container *app.Container) error {
		if container.Queue == nil {
			return errors.New("queue is not configured")
		}
		sleep := time.Second
		if value := console.Flag(args, "sleep", ""); value != "" {
			seconds, err := time.ParseDuration(value + "s")
			if err != nil {
				return fmt.Errorf("invalid --sleep value %q", value)
			}
			sleep = seconds
		}

		if console.HasFlag(args, "once") {
			worked, err := container.Queue.RunOnce(ctx)
			if err != nil {
				return err
			}
			if worked {
				kernel.Println("Processed one job.")
			} else {
				kernel.Println("No jobs available.")
			}
			return nil
		}

		runCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
		kernel.Println("Worker started. Press Ctrl+C to stop.")
		err := container.Queue.Work(runCtx, sleep)
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	})
}

func runKeyGenerate(_ context.Context, kernel *console.Kernel, _ []string) error {
	bytes, err := security.RandomBytes(32)
	if err != nil {
		return err
	}
	key := "base64:" + base64.StdEncoding.EncodeToString(bytes)
	root := bootstrap.Root()
	envPath := filepath.Join(root, ".env")

	contents := ""
	if data, err := os.ReadFile(envPath); err == nil {
		contents = string(data)
	}
	contents = setEnvValue(contents, "APP_KEY", key)
	if err := os.WriteFile(envPath, []byte(contents), 0o644); err != nil {
		return err
	}
	kernel.Println("APP_KEY written to .env:")
	kernel.Println(key)
	return nil
}

func setEnvValue(contents, key, value string) string {
	lines := strings.Split(contents, "\n")
	replaced := false
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, key+"=") {
			lines[index] = key + "=" + value
			replaced = true
		}
	}
	if !replaced {
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		lines = append(lines, key+"="+value, "")
	}
	return strings.Join(lines, "\n")
}

func runMakeController(_ context.Context, kernel *console.Kernel, args []string) error {
	name := console.Arg(args, 0)
	if name == "" {
		return errors.New("usage: iqro make:controller Name")
	}
	typeName := pascal(name)
	fileName := snake(strings.TrimSuffix(typeName, "Controller")) + "_controller.go"
	path := filepath.Join("app", "controllers", fileName)
	content := fmt.Sprintf(`package controllers

import (
	iqhttp "iqroframework/system/http"
)

// %s handles requests for the %s resource.
type %s struct {
	Base
}

// Index handles GET requests.
func (c %s) Index(request *iqhttp.Request) *iqhttp.Response {
	return c.Render(request, 200, "%s", map[string]any{
		"title": "%s",
	})
}
`, typeName, typeName, typeName, typeName, snake(strings.TrimSuffix(typeName, "Controller")), typeName)
	return writeGenerated(kernel, path, content)
}

func runMakeModel(_ context.Context, kernel *console.Kernel, args []string) error {
	name := console.Arg(args, 0)
	if name == "" {
		return errors.New("usage: iqro make:model Name")
	}
	typeName := pascal(name)
	table := snake(typeName) + "s"
	path := filepath.Join("app", "models", snake(typeName)+".go")
	content := fmt.Sprintf(`package models

import (
	"iqroframework/system/orm"
)

// %s is mapped to the %s table.
type %s struct {
	*orm.Model
}

// New%s creates a %s model bound to db.
func New%s(db *orm.DB) *%s {
	model := orm.NewModel(db, "%s")
	model.Timestamps = true
	return &%s{Model: model}
}
`, typeName, table, typeName, typeName, typeName, typeName, typeName, table, typeName)
	return writeGenerated(kernel, path, content)
}

func runMakeMigration(_ context.Context, kernel *console.Kernel, args []string) error {
	name := console.Arg(args, 0)
	if name == "" {
		return errors.New("usage: iqro make:migration create_things_table")
	}
	stamp := time.Now().UTC().Format("2006_01_02_150405")
	base := snake(name)
	path := filepath.Join("database", "migrations", stamp+"_"+base+".go")
	// Derive a table name from create_<table>_table when possible.
	table := strings.TrimSuffix(strings.TrimPrefix(base, "create_"), "_table")
	if table == "" || table == base {
		table = base
	}
	content := fmt.Sprintf(`package migrations

import "iqroframework/system/orm"

func init() {
	Register(orm.Migration{
		Name: "%s_%s",
		Up: func(schema *orm.Schema) error {
			return schema.Create("%s", func(table *orm.Blueprint) {
				table.ID()
				table.Timestamp("created_at").Nullable()
				table.Timestamp("updated_at").Nullable()
			})
		},
		Down: func(schema *orm.Schema) error {
			return schema.DropIfExists("%s")
		},
	})
}
`, stamp, base, table, table)
	return writeGenerated(kernel, path, content)
}

func runMakeMiddleware(_ context.Context, kernel *console.Kernel, args []string) error {
	name := console.Arg(args, 0)
	if name == "" {
		return errors.New("usage: iqro make:middleware Name")
	}
	typeName := pascal(name)
	path := filepath.Join("app", "middleware", snake(typeName)+".go")
	content := fmt.Sprintf(`package middleware

import (
	iqhttp "iqroframework/system/http"
)

// %s is application middleware.
func %s(next iqhttp.Handler) iqhttp.Handler {
	return func(request *iqhttp.Request) *iqhttp.Response {
		return next(request)
	}
}
`, typeName, typeName)
	return writeGenerated(kernel, path, content)
}

func writeGenerated(kernel *console.Kernel, path, content string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return err
	}
	kernel.Println("Created:", path)
	return nil
}

func runTest(ctx context.Context, kernel *console.Kernel, args []string) error {
	commandArgs := append([]string{"test"}, args...)
	if len(args) == 0 {
		commandArgs = append(commandArgs, "./...")
	}
	command := exec.CommandContext(ctx, "go", commandArgs...)
	command.Stdout = kernel.Out
	command.Stderr = kernel.Err
	return command.Run()
}

func snake(value string) string {
	var out strings.Builder
	for index, r := range value {
		if r >= 'A' && r <= 'Z' {
			if index > 0 {
				out.WriteByte('_')
			}
			out.WriteByte(byte(r - 'A' + 'a'))
			continue
		}
		if r == '-' || r == ' ' || r == '\\' || r == '/' {
			out.WriteByte('_')
			continue
		}
		out.WriteRune(r)
	}
	return strings.Trim(out.String(), "_")
}

func pascal(value string) string {
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == '_' || r == '-' || r == ' ' || r == '\\' || r == '/'
	})
	var out strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		out.WriteString(strings.ToUpper(part[:1]))
		if len(part) > 1 {
			out.WriteString(part[1:])
		}
	}
	result := out.String()
	if result == "" {
		result = "Generated"
	}
	if result[0] >= '0' && result[0] <= '9' {
		result = "X" + result
	}
	return result
}
