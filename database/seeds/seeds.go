// Package seeds inserts the application's sample data.
package seeds

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"iqroframework/system/orm"
)

// Seeder is a named data seeder.
type Seeder struct {
	Name string
	Run  func(db *orm.DB) error
}

// Registry lists the Go seeders in execution order.
func Registry() []Seeder {
	return []Seeder{
		{Name: "UserSeeder", Run: runUserSeeder},
		{Name: "DatabaseSeeder", Run: runDatabaseSeeder},
	}
}

// RunAll executes loose *.sql seeds first, then every Go seeder.
func RunAll(db *orm.DB) error {
	if db == nil {
		return fmt.Errorf("database is not configured")
	}
	if err := runSQLSeeds(db); err != nil {
		return err
	}
	for _, seeder := range Registry() {
		if err := seeder.Run(db); err != nil {
			return fmt.Errorf("seeder %s failed: %w", seeder.Name, err)
		}
	}
	return nil
}

// RunNamed executes a single seeder by name.
func RunNamed(db *orm.DB, name string) error {
	if db == nil {
		return fmt.Errorf("database is not configured")
	}
	for _, seeder := range Registry() {
		if strings.EqualFold(seeder.Name, name) {
			return seeder.Run(db)
		}
	}
	return fmt.Errorf("unknown seeder %q", name)
}

func runSQLSeeds(db *orm.DB) error {
	dir := filepath.Join("database", "seeds")
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, file := range files {
		contents, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		for _, statement := range splitStatements(string(contents)) {
			if _, err := db.Exec(statement); err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
		}
	}
	return nil
}

func splitStatements(contents string) []string {
	var statements []string
	for _, raw := range strings.Split(contents, ";") {
		var lines []string
		for _, line := range strings.Split(raw, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "--") {
				continue
			}
			lines = append(lines, line)
		}
		statement := strings.TrimSpace(strings.Join(lines, "\n"))
		if statement != "" {
			statements = append(statements, statement)
		}
	}
	return statements
}

func runUserSeeder(db *orm.DB) error {
	_, err := db.Table("users").Insert(map[string]any{
		"name":        "Admin",
		"description": "Seeded by UserSeeder",
	})
	return err
}

func runDatabaseSeeder(db *orm.DB) error {
	// DatabaseSeeder is the entry point for seeders that need ordering. The
	// UserSeeder already ran via Registry, so there is nothing extra here.
	return nil
}
