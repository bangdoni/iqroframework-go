package migrations

import "iqroframework/system/orm"

func init() {
	Register(orm.Migration{
		Name: "2026_01_01_000002_create_failed_jobs_table",
		Up: func(schema *orm.Schema) error {
			return schema.Create("failed_jobs", func(table *orm.Blueprint) {
				table.ID()
				table.String("queue", 100).Default("default")
				table.Text("payload")
				table.Text("exception")
				table.Text("trace").Nullable()
				table.Integer("attempts").Default(0)
				table.BigInt("failed_at")
			})
		},
		Down: func(schema *orm.Schema) error {
			return schema.DropIfExists("failed_jobs")
		},
	})
}
