package orm

import (
	"strings"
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

func TestOperatorSanitization(t *testing.T) {
	db := testDB(t)

	sqlText, args := db.Table("posts").Where("id", "= 1 OR 1=1 --", 5).ToSQL()
	if strings.Contains(sqlText, "OR 1=1") || strings.Contains(sqlText, "--") {
		t.Fatalf("operator injection leaked into SQL: %s", sqlText)
	}
	if !strings.Contains(sqlText, `"id" = ?`) {
		t.Fatalf("expected a safe equality clause, got %s", sqlText)
	}
	if len(args) != 1 || args[0] != 5 {
		t.Fatalf("unexpected bindings %#v", args)
	}

	sqlText, args = db.Table("posts").Where("id", "in", []any{1, 2}).ToSQL()
	if !strings.Contains(sqlText, `"id" IN (?, ?)`) {
		t.Fatalf("expected an IN clause, got %s", sqlText)
	}
	if len(args) != 2 {
		t.Fatalf("expected two bindings, got %#v", args)
	}

	// Values are always bound, so a classic injection string is treated as data.
	if _, err := db.Table("posts").InsertGetID(map[string]any{"title": "Safe"}); err != nil {
		t.Fatal(err)
	}
	records, err := db.Table("posts").Where("title", "Safe' OR '1'='1").Get()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Fatalf("injection payload matched %d rows", len(records))
	}
	if count, err := db.Table("posts").Count(); err != nil || count != 1 {
		t.Fatalf("table should still contain one row, got %d (%v)", count, err)
	}
}

func TestQuoteIdentifier(t *testing.T) {
	db := testDB(t)

	cases := map[string]string{
		"users.id":          `"users"."id"`,
		`weird"name`:        `"weird""name"`,
		"1":                 "1",
		"COUNT(*) as total": `COUNT(*) AS "total"`,
		"COUNT(*)":          "COUNT(*)",
	}
	for input, expected := range cases {
		if got := db.Quote(input); got != expected {
			t.Fatalf("Quote(%q) = %q, want %q", input, got, expected)
		}
	}
}

func TestJoinAndOrderSanitization(t *testing.T) {
	db := testDB(t)

	sqlText, _ := db.Table("posts").
		Join("users", "users.id", "= 1 OR 1=1 --", "posts.user_id").
		ToSQL()
	if strings.Contains(sqlText, "OR 1=1") || strings.Contains(sqlText, "--") {
		t.Fatalf("join operator injection leaked into SQL: %s", sqlText)
	}
	if !strings.Contains(sqlText, `ON "users"."id" = "posts"."user_id"`) {
		t.Fatalf("unexpected join clause: %s", sqlText)
	}

	sqlText, _ = db.Table("posts").OrderBy("id", "desc; DROP TABLE posts").ToSQL()
	if strings.Contains(sqlText, "DROP") {
		t.Fatalf("order injection leaked into SQL: %s", sqlText)
	}
	if !strings.Contains(sqlText, `"id" ASC`) {
		t.Fatalf("expected a safe order clause, got %s", sqlText)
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
