package migrations

import "iqroframework/system/orm"

func init() {
	Register(orm.Migration{
		Name: "2026_01_01_000001_create_jobs_table",
		Up: func(schema *orm.Schema) error {
			return schema.Create("jobs", func(table *orm.Blueprint) {
				table.ID()
				table.String("queue", 100).Default("default")
				table.String("job", 255)
				table.Text("payload")
				table.Integer("attempts").Default(0)
				table.BigInt("reserved_at").Nullable()
				table.BigInt("available_at").Nullable()
				table.BigInt("created_at")
				table.Text("last_error").Nullable()
				table.Index("queue", "available_at")
			})
		},
		Down: func(schema *orm.Schema) error {
			return schema.DropIfExists("jobs")
		},
	})
}
