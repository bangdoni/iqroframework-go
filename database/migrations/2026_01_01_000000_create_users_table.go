package migrations

import "iqroframework/system/orm"

func init() {
	Register(orm.Migration{
		Name: "2026_01_01_000000_create_users_table",
		Up: func(schema *orm.Schema) error {
			return schema.Create("users", func(table *orm.Blueprint) {
				table.ID()
				table.String("name", 100).Nullable()
				table.Text("description").Nullable()
			})
		},
		Down: func(schema *orm.Schema) error {
			return schema.DropIfExists("users")
		},
	})
}
