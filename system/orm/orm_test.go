package orm

import (
	"testing"
)

func testDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open("sqlite", "file:orm-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec("DROP TABLE IF EXISTS posts"); err != nil {
		t.Fatal(err)
	}
	if err := db.Schema().Create("posts", func(table *Blueprint) {
		table.ID()
		table.String("title", 200)
		table.Text("body").Nullable()
		table.Integer("views").Default(0)
	}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestQueryBuilderCrud(t *testing.T) {
	db := testDB(t)

	id, err := db.Table("posts").InsertGetID(map[string]any{
		"title": "Hello",
		"body":  "World",
	})
	if err != nil {
		t.Fatal(err)
	}
	if id <= 0 {
		t.Fatalf("expected a positive id, got %d", id)
	}

	record, err := db.Table("posts").Find(id)
	if err != nil {
		t.Fatal(err)
	}
	if record.String("title") != "Hello" {
		t.Fatalf("unexpected title %q", record.String("title"))
	}

	affected, err := db.Table("posts").Where("id", id).Update(map[string]any{
		"title": "Updated",
		"views": 3,
	})
	if err != nil || affected != 1 {
		t.Fatalf("update failed: affected=%d err=%v", affected, err)
	}

	count, err := db.Table("posts").Count()
	if err != nil || count != 1 {
		t.Fatalf("expected count 1, got %d (%v)", count, err)
	}

	records, err := db.Table("posts").Where("views", ">", 1).OrderBy("id", "desc").Get()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Int("views") != 3 {
		t.Fatalf("unexpected records: %#v", records)
	}

	deleted, err := db.Table("posts").Where("id", id).Delete()
	if err != nil || deleted != 1 {
		t.Fatalf("delete failed: deleted=%d err=%v", deleted, err)
	}
	if exists, err := db.Table("posts").Exists(); err != nil || exists {
		t.Fatalf("expected an empty table, exists=%v err=%v", exists, err)
	}
}

func TestModelCreateAndPaginate(t *testing.T) {
	db := testDB(t)
	model := NewModel(db, "posts")
	model.Timestamps = false
	model.Fillable = []string{"title", "body"}

	for _, title := range []string{"A", "B", "C"} {
		if _, err := model.Create(map[string]any{
			"title": title,
			"body":  "body",
			"views": 99, // not fillable, must be dropped
		}); err != nil {
			t.Fatal(err)
		}
	}

	if count, err := model.Count(); err != nil || count != 3 {
		t.Fatalf("expected 3 records, got %d (%v)", count, err)
	}

	page, err := model.Paginate(2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || page.LastPage() != 2 || len(page.Items) != 1 {
		t.Fatalf("unexpected paginator: total=%d last=%d items=%d", page.Total, page.LastPage(), len(page.Items))
	}
	if page.From() != 3 || page.To() != 3 {
		t.Fatalf("unexpected page bounds: from=%d to=%d", page.From(), page.To())
	}
	if page.OnFirstPage() {
		t.Fatal("page 2 should not be the first page")
	}
}

func TestModelUpdateOrCreate(t *testing.T) {
	db := testDB(t)
	model := NewModel(db, "posts")
	model.Timestamps = false

	created, err := model.UpdateOrCreate(
		map[string]any{"title": "Same"},
		map[string]any{"body": "first"},
	)
	if err != nil {
		t.Fatal(err)
	}
	same, err := model.UpdateOrCreate(
		map[string]any{"title": "Same"},
		map[string]any{"body": "second"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if created.Int("id") != same.Int("id") {
		t.Fatalf("expected the same row, got %d and %d", created.Int("id"), same.Int("id"))
	}
	if same.String("body") != "second" {
		t.Fatalf("expected the row to be updated, got %q", same.String("body"))
	}
}

func TestSchemaRollback(t *testing.T) {
	db := testDB(t)
	migrator := NewMigrator(db)
	migrations := []Migration{
		{
			Name: "2026_01_01_000000_create_widgets_table",
			Up: func(schema *Schema) error {
				return schema.Create("widgets", func(table *Blueprint) {
					table.ID()
					table.String("name", 50)
				})
			},
			Down: func(schema *Schema) error { return schema.DropIfExists("widgets") },
		},
	}
	if _, err := migrator.Run(migrations); err != nil {
		t.Fatal(err)
	}
	if exists, err := db.HasTable("widgets"); err != nil || !exists {
		t.Fatalf("expected widgets table, exists=%v err=%v", exists, err)
	}
	statuses, err := migrator.Status(migrations)
	if err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 1 || !statuses[0].Ran {
		t.Fatalf("unexpected statuses: %#v", statuses)
	}
	if _, err := migrator.Rollback(migrations, 1); err != nil {
		t.Fatal(err)
	}
	if exists, err := db.HasTable("widgets"); err != nil || exists {
		t.Fatalf("expected widgets table to be dropped, exists=%v err=%v", exists, err)
	}
}
