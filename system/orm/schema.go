package orm

import (
	"fmt"
	"strconv"
	"strings"
)

// Column describes a table column in a schema blueprint.
type Column struct {
	Name             string
	Type             string
	Length           int
	Precision        int
	Scale            int
	IsNullable       bool
	Primary          bool
	AutoIncrement    bool
	IsUnique         bool
	HasIndex         bool
	DefaultValue     any
	HasDefault       bool
	RawDefault       string
	ReferencesTable  string
	ReferencesColumn string
	DeleteAction     string
	UpdateAction     string
}

// Nullable marks the column nullable.
func (c *Column) Nullable() *Column { c.IsNullable = true; return c }

// Default sets a literal default value.
func (c *Column) Default(value any) *Column {
	c.DefaultValue = value
	c.HasDefault = true
	return c
}

// DefaultRaw sets a raw SQL default such as CURRENT_TIMESTAMP.
func (c *Column) DefaultRaw(expression string) *Column {
	c.RawDefault = expression
	c.HasDefault = true
	return c
}

// Unique adds a unique constraint.
func (c *Column) Unique() *Column { c.IsUnique = true; return c }

// Index adds an index on the column.
func (c *Column) Index() *Column { c.HasIndex = true; return c }

// References declares a foreign key.
func (c *Column) References(table, column string) *Column {
	c.ReferencesTable = table
	c.ReferencesColumn = column
	return c
}

// OnDelete sets the foreign key delete action.
func (c *Column) OnDelete(action string) *Column { c.DeleteAction = action; return c }

// OnUpdate sets the foreign key update action.
func (c *Column) OnUpdate(action string) *Column { c.UpdateAction = action; return c }

// Blueprint collects columns and indexes for a table.
type Blueprint struct {
	Table       string
	Columns     []*Column
	Indexes     []indexDefinition
	Uniques     []indexDefinition
	IfNotExists bool
}

type indexDefinition struct {
	Name    string
	Columns []string
}

// ID adds an auto-incrementing primary key.
func (b *Blueprint) ID(name ...string) *Column {
	column := b.column(firstOr(name, "id"), "id")
	column.Primary = true
	column.AutoIncrement = true
	return column
}

// BigID adds a big auto-incrementing primary key.
func (b *Blueprint) BigID(name ...string) *Column {
	column := b.column(firstOr(name, "id"), "bigid")
	column.Primary = true
	column.AutoIncrement = true
	return column
}

// ForeignID adds an unsigned foreign key column.
func (b *Blueprint) ForeignID(name string) *Column { return b.column(name, "foreignid") }

// String adds a VARCHAR column.
func (b *Blueprint) String(name string, length ...int) *Column {
	column := b.column(name, "string")
	column.Length = 255
	if len(length) > 0 {
		column.Length = length[0]
	}
	return column
}

// Text adds a TEXT column.
func (b *Blueprint) Text(name string) *Column { return b.column(name, "text") }

// Integer adds an INTEGER column.
func (b *Blueprint) Integer(name string) *Column { return b.column(name, "integer") }

// BigInt adds a BIGINT column.
func (b *Blueprint) BigInt(name string) *Column { return b.column(name, "bigint") }

// Boolean adds a BOOLEAN column.
func (b *Blueprint) Boolean(name string) *Column { return b.column(name, "boolean") }

// Decimal adds a DECIMAL column.
func (b *Blueprint) Decimal(name string, precision, scale int) *Column {
	column := b.column(name, "decimal")
	column.Precision = precision
	column.Scale = scale
	return column
}

// Float adds a floating point column.
func (b *Blueprint) Float(name string) *Column { return b.column(name, "float") }

// Json adds a JSON column.
func (b *Blueprint) Json(name string) *Column { return b.column(name, "json") }

// Date adds a DATE column.
func (b *Blueprint) Date(name string) *Column { return b.column(name, "date") }

// DateTime adds a DATETIME column.
func (b *Blueprint) DateTime(name string) *Column { return b.column(name, "datetime") }

// Timestamp adds a TIMESTAMP column.
func (b *Blueprint) Timestamp(name string) *Column { return b.column(name, "timestamp") }

// Timestamps adds nullable created_at and updated_at columns.
func (b *Blueprint) Timestamps() {
	b.Timestamp("created_at").Nullable()
	b.Timestamp("updated_at").Nullable()
}

// SoftDeletes adds a nullable deleted_at column.
func (b *Blueprint) SoftDeletes() { b.Timestamp("deleted_at").Nullable() }

// RememberToken adds a nullable remember token column.
func (b *Blueprint) RememberToken() { b.String("remember_token", 100).Nullable() }

// Unique adds a composite unique index.
func (b *Blueprint) Unique(columns ...string) *Blueprint {
	b.Uniques = append(b.Uniques, indexDefinition{Columns: columns})
	return b
}

// Index adds a composite index.
func (b *Blueprint) Index(columns ...string) *Blueprint {
	b.Indexes = append(b.Indexes, indexDefinition{Columns: columns})
	return b
}

func (b *Blueprint) column(name, kind string) *Column {
	column := &Column{Name: name, Type: kind}
	b.Columns = append(b.Columns, column)
	return column
}

func firstOr(values []string, fallback string) string {
	if len(values) > 0 && values[0] != "" {
		return values[0]
	}
	return fallback
}

// Schema executes schema changes for a connection.
type Schema struct {
	DB *DB
}

// Create creates a table.
func (s *Schema) Create(table string, callback func(*Blueprint)) error {
	blueprint := &Blueprint{Table: table}
	callback(blueprint)
	return s.execute(blueprint, false)
}

// CreateIfNotExists creates a table when it is missing.
func (s *Schema) CreateIfNotExists(table string, callback func(*Blueprint)) error {
	blueprint := &Blueprint{Table: table, IfNotExists: true}
	callback(blueprint)
	return s.execute(blueprint, false)
}

// Table alters an existing table by adding any declared columns and indexes.
func (s *Schema) Table(table string, callback func(*Blueprint)) error {
	blueprint := &Blueprint{Table: table}
	callback(blueprint)
	for _, column := range blueprint.Columns {
		statement := "ALTER TABLE " + s.DB.Quote(table) + " ADD COLUMN " + s.columnSQL(column)
		if _, err := s.DB.Exec(statement); err != nil {
			return err
		}
	}
	return s.createIndexes(blueprint)
}

// DropIfExists drops a table.
func (s *Schema) DropIfExists(tables ...string) error {
	for _, table := range tables {
		if _, err := s.DB.Exec("DROP TABLE IF EXISTS " + s.DB.Quote(table)); err != nil {
			return err
		}
	}
	return nil
}

// Rename renames a table.
func (s *Schema) Rename(from, to string) error {
	_, err := s.DB.Exec("ALTER TABLE " + s.DB.Quote(from) + " RENAME TO " + s.DB.Quote(to))
	return err
}

func (s *Schema) execute(blueprint *Blueprint, altering bool) error {
	if len(blueprint.Columns) == 0 {
		return fmt.Errorf("table %s has no columns", blueprint.Table)
	}
	definitions := make([]string, 0, len(blueprint.Columns))
	for _, column := range blueprint.Columns {
		definitions = append(definitions, s.columnSQL(column))
	}
	prefix := "CREATE TABLE "
	if blueprint.IfNotExists {
		prefix += "IF NOT EXISTS "
	}
	statement := prefix + s.DB.Quote(blueprint.Table) + " (" + strings.Join(definitions, ", ") + ")"
	if s.DB.Driver == "mysql" {
		statement += " ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci"
	}
	if _, err := s.DB.Exec(statement); err != nil {
		return err
	}
	return s.createIndexes(blueprint)
}

func (s *Schema) createIndexes(blueprint *Blueprint) error {
	indexes := append([]indexDefinition{}, blueprint.Indexes...)
	for _, column := range blueprint.Columns {
		if column.HasIndex && !column.IsUnique {
			indexes = append(indexes, indexDefinition{Columns: []string{column.Name}})
		}
	}
	for _, unique := range blueprint.Uniques {
		if err := s.createIndex(blueprint.Table, unique.Columns, true); err != nil {
			return err
		}
	}
	for _, index := range indexes {
		if err := s.createIndex(blueprint.Table, index.Columns, false); err != nil {
			return err
		}
	}
	return nil
}

func (s *Schema) createIndex(table string, columns []string, unique bool) error {
	if len(columns) == 0 {
		return nil
	}
	name := table + "_" + strings.Join(columns, "_") + "_index"
	if unique {
		name = table + "_" + strings.Join(columns, "_") + "_unique"
	}
	quoted := make([]string, 0, len(columns))
	for _, column := range columns {
		quoted = append(quoted, s.DB.Quote(column))
	}
	prefix := "CREATE INDEX "
	if unique {
		prefix = "CREATE UNIQUE INDEX "
	}
	statement := prefix + s.DB.Quote(name) + " ON " + s.DB.Quote(table) + " (" + strings.Join(quoted, ", ") + ")"
	if s.DB.Driver == "mysql" {
		// MySQL has no CREATE INDEX IF NOT EXISTS; duplicate index errors are
		// ignored when altering an existing table.
		if _, err := s.DB.Exec(statement); err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			return err
		}
		return nil
	}
	if _, err := s.DB.Exec(statement); err != nil && !strings.Contains(strings.ToLower(err.Error()), "already exists") {
		return err
	}
	return nil
}

func (s *Schema) columnSQL(column *Column) string {
	driver := s.DB.Driver
	quoted := s.DB.Quote(column.Name)
	columnType := s.typeSQL(column)
	definitions := []string{quoted + " " + columnType}

	if column.Primary && column.AutoIncrement {
		switch driver {
		case "sqlite":
			definitions = []string{quoted + " INTEGER PRIMARY KEY AUTOINCREMENT"}
		case "mysql":
			definitions = []string{quoted + " BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY"}
		case "postgres":
			definitions = []string{quoted + " BIGSERIAL PRIMARY KEY"}
		}
	} else {
		if column.Primary {
			definitions = append(definitions, "PRIMARY KEY")
		}
		if column.IsNullable {
			definitions = append(definitions, "NULL")
		} else {
			definitions = append(definitions, "NOT NULL")
		}
		if column.HasDefault {
			definitions = append(definitions, "DEFAULT "+s.defaultSQL(column))
		}
		if column.IsUnique {
			definitions = append(definitions, "UNIQUE")
		}
	}

	if column.ReferencesTable != "" {
		target := s.DB.Quote(column.ReferencesTable)
		columnName := column.ReferencesColumn
		if columnName == "" {
			columnName = "id"
		}
		reference := "REFERENCES " + target + " (" + s.DB.Quote(columnName) + ")"
		if column.DeleteAction != "" {
			reference += " ON DELETE " + strings.ToUpper(column.DeleteAction)
		}
		if column.UpdateAction != "" {
			reference += " ON UPDATE " + strings.ToUpper(column.UpdateAction)
		}
		definitions = append(definitions, reference)
	}

	return strings.Join(definitions, " ")
}

func (s *Schema) typeSQL(column *Column) string {
	driver := s.DB.Driver
	length := column.Length
	switch column.Type {
	case "id", "bigid":
		if driver == "postgres" {
			return "BIGSERIAL"
		}
		return "INTEGER"
	case "foreignid":
		if driver == "mysql" {
			return "BIGINT UNSIGNED"
		}
		return "BIGINT"
	case "string":
		if length <= 0 {
			length = 255
		}
		return "VARCHAR(" + strconv.Itoa(length) + ")"
	case "text":
		return "TEXT"
	case "integer":
		return "INTEGER"
	case "bigint":
		return "BIGINT"
	case "boolean":
		if driver == "sqlite" {
			return "INTEGER"
		}
		if driver == "mysql" {
			return "TINYINT(1)"
		}
		return "BOOLEAN"
	case "decimal":
		precision := column.Precision
		if precision <= 0 {
			precision = 8
		}
		scale := column.Scale
		if scale <= 0 {
			scale = 2
		}
		return "DECIMAL(" + strconv.Itoa(precision) + ", " + strconv.Itoa(scale) + ")"
	case "float":
		if driver == "mysql" {
			return "DOUBLE"
		}
		return "REAL"
	case "json":
		if driver == "postgres" {
			return "JSONB"
		}
		if driver == "mysql" {
			return "JSON"
		}
		return "TEXT"
	case "date":
		return "DATE"
	case "datetime":
		if driver == "postgres" {
			return "TIMESTAMP"
		}
		return "DATETIME"
	case "timestamp":
		if driver == "mysql" {
			return "TIMESTAMP"
		}
		return "TIMESTAMP"
	}
	return "TEXT"
}

func (s *Schema) defaultSQL(column *Column) string {
	if column.RawDefault != "" {
		return column.RawDefault
	}
	switch typed := column.DefaultValue.(type) {
	case string:
		return "'" + strings.ReplaceAll(typed, "'", "''") + "'"
	case bool:
		if s.DB.Driver == "postgres" {
			if typed {
				return "TRUE"
			}
			return "FALSE"
		}
		if typed {
			return "1"
		}
		return "0"
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case nil:
		return "NULL"
	default:
		return fmt.Sprintf("'%v'", typed)
	}
}
