package orm

import (
	"fmt"
	"sort"
	"time"
)

// Migration is a named pair of up/down operations.
type Migration struct {
	Name string
	Up   func(*Schema) error
	Down func(*Schema) error
}

// MigrationStatus describes whether a migration has run.
type MigrationStatus struct {
	Name  string
	Ran   bool
	Batch int
}

// Migrator applies and rolls back migrations, tracking batches in a table.
type Migrator struct {
	DB    *DB
	Table string
}

// NewMigrator creates a migrator.
func NewMigrator(db *DB) *Migrator {
	return &Migrator{DB: db, Table: "migrations"}
}

// EnsureTable creates the migrations bookkeeping table.
func (m *Migrator) EnsureTable() error {
	exists, err := m.DB.HasTable(m.Table)
	if err != nil || exists {
		return err
	}
	return m.DB.Schema().Create(m.Table, func(blueprint *Blueprint) {
		blueprint.ID()
		blueprint.String("migration", 255).Unique()
		blueprint.Integer("batch")
		blueprint.Timestamp("ran_at").Nullable()
	})
}

type ranMigration struct {
	Name  string
	Batch int
}

func (m *Migrator) ran() ([]ranMigration, error) {
	records, err := m.DB.Table(m.Table).OrderBy("id", "asc").Get()
	if err != nil {
		return nil, err
	}
	out := make([]ranMigration, 0, len(records))
	for _, record := range records {
		out = append(out, ranMigration{Name: record.String("migration"), Batch: int(record.Int("batch"))})
	}
	return out, nil
}

// Run applies every pending migration in the supplied order.
func (m *Migrator) Run(migrations []Migration) ([]string, error) {
	if err := m.EnsureTable(); err != nil {
		return nil, err
	}
	ranList, err := m.ran()
	if err != nil {
		return nil, err
	}
	ran := map[string]bool{}
	batch := 0
	for _, item := range ranList {
		ran[item.Name] = true
		if item.Batch > batch {
			batch = item.Batch
		}
	}
	batch++
	applied := []string{}
	schema := m.DB.Schema()
	for _, migration := range migrations {
		if ran[migration.Name] || migration.Up == nil {
			continue
		}
		if err := migration.Up(schema); err != nil {
			return applied, fmt.Errorf("migration %s failed: %w", migration.Name, err)
		}
		if _, err := m.DB.Table(m.Table).Insert(map[string]any{
			"migration": migration.Name,
			"batch":     batch,
			"ran_at":    time.Now().UTC(),
		}); err != nil {
			return applied, err
		}
		applied = append(applied, migration.Name)
	}
	return applied, nil
}

// Rollback reverts the most recent batches.
func (m *Migrator) Rollback(migrations []Migration, steps int) ([]string, error) {
	if err := m.EnsureTable(); err != nil {
		return nil, err
	}
	if steps <= 0 {
		steps = 1
	}
	ranList, err := m.ran()
	if err != nil {
		return nil, err
	}
	if len(ranList) == 0 {
		return nil, nil
	}
	batches := map[int]bool{}
	maxBatch := 0
	for _, item := range ranList {
		batches[item.Batch] = true
		if item.Batch > maxBatch {
			maxBatch = item.Batch
		}
	}
	targets := []ranMigration{}
	for step := 0; step < steps; step++ {
		batch := maxBatch - step
		if !batches[batch] {
			continue
		}
		for _, item := range ranList {
			if item.Batch == batch {
				targets = append(targets, item)
			}
		}
	}
	byName := map[string]Migration{}
	for _, migration := range migrations {
		byName[migration.Name] = migration
	}
	sort.SliceStable(targets, func(i, j int) bool { return targets[i].Name > targets[j].Name })
	schema := m.DB.Schema()
	rolledBack := []string{}
	for _, target := range targets {
		migration, ok := byName[target.Name]
		if !ok {
			continue
		}
		if migration.Down != nil {
			if err := migration.Down(schema); err != nil {
				return rolledBack, fmt.Errorf("rollback of %s failed: %w", target.Name, err)
			}
		}
		if _, err := m.DB.Table(m.Table).Where("migration", target.Name).Delete(); err != nil {
			return rolledBack, err
		}
		rolledBack = append(rolledBack, target.Name)
	}
	return rolledBack, nil
}

// Reset rolls back every migration.
func (m *Migrator) Reset(migrations []Migration) ([]string, error) {
	if err := m.EnsureTable(); err != nil {
		return nil, err
	}
	ranList, err := m.ran()
	if err != nil {
		return nil, err
	}
	batches := map[int]bool{}
	for _, item := range ranList {
		batches[item.Batch] = true
	}
	return m.Rollback(migrations, len(batches))
}

// Fresh drops all tables and re-runs every migration.
func (m *Migrator) Fresh(migrations []Migration) ([]string, error) {
	tables, err := m.DB.ListTables()
	if err != nil {
		return nil, err
	}
	for _, table := range tables {
		if _, err := m.DB.Exec("DROP TABLE IF EXISTS " + m.DB.Quote(table)); err != nil {
			return nil, err
		}
	}
	return m.Run(migrations)
}

// Status reports the state of every known migration.
func (m *Migrator) Status(migrations []Migration) ([]MigrationStatus, error) {
	if err := m.EnsureTable(); err != nil {
		return nil, err
	}
	ranList, err := m.ran()
	if err != nil {
		return nil, err
	}
	state := map[string]int{}
	for _, item := range ranList {
		state[item.Name] = item.Batch
	}
	out := make([]MigrationStatus, 0, len(migrations))
	for _, migration := range migrations {
		batch, ok := state[migration.Name]
		out = append(out, MigrationStatus{Name: migration.Name, Ran: ok, Batch: batch})
	}
	return out, nil
}
