// Package migrations registers the application's database migrations.
package migrations

import (
	"sort"

	"iqroframework/system/orm"
)

var registry []orm.Migration

// Register adds a migration to the global registry. Migration files call it
// from an init function, so adding a file is enough to make it run.
func Register(migration orm.Migration) {
	registry = append(registry, migration)
}

// All returns every registered migration ordered by name (creation time).
func All() []orm.Migration {
	out := append([]orm.Migration{}, registry...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
