// Package orm provides a lightweight query builder, record collection,
// schema builder, and migrations on top of database/sql. It intentionally
// mirrors the shape of the PHP framework's ORM layer while staying idiomatic
// Go.
package orm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a query expected a row but found none.
var ErrNotFound = errors.New("record not found")

// DB wraps a sql.DB with a driver name used for placeholder and DDL syntax.
type DB struct {
	*sql.DB
	Driver string
}

// Open connects to the configured database.
func Open(driver, dsn string) (*DB, error) {
	switch driver {
	case "mysql", "postgres", "sqlite":
	default:
		return nil, fmt.Errorf("unsupported database driver %q", driver)
	}
	pool, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(20)
	pool.SetMaxIdleConns(5)
	pool.SetConnMaxLifetime(30 * time.Minute)
	if driver == "sqlite" {
		pool.SetMaxOpenConns(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := pool.PingContext(ctx); err != nil {
		_ = pool.Close()
		return nil, err
	}
	return &DB{DB: pool, Driver: driver}, nil
}

// Table starts a query against a table.
func (db *DB) Table(table string) *Query {
	return &Query{db: db, table: table}
}

// Schema returns the schema builder for this connection.
func (db *DB) Schema() *Schema { return &Schema{DB: db} }

// Transaction runs fn inside a transaction.
func (db *DB) Transaction(fn func(*Tx) error) error {
	transaction, err := db.Begin()
	if err != nil {
		return err
	}
	tx := &Tx{Tx: transaction, db: db}
	if err := fn(tx); err != nil {
		_ = transaction.Rollback()
		return err
	}
	return transaction.Commit()
}

// Tx is a transaction wrapper exposing the query builder.
type Tx struct {
	*sql.Tx
	db *DB
}

// Table starts a query inside the transaction.
func (tx *Tx) Table(table string) *Query {
	query := &Query{db: tx.db, table: table}
	query.executor = tx.Tx
	return query
}

// Exec delegates to the transaction.
func (tx *Tx) Exec(query string, args ...any) (sql.Result, error) { return tx.Tx.Exec(query, args...) }

// Placeholder returns the driver-specific bind placeholder.
func (db *DB) Placeholder(index int) string {
	if db.Driver == "postgres" {
		return fmt.Sprintf("$%d", index)
	}
	return "?"
}

// Quote quotes an identifier for the active driver. Dotted identifiers are
// quoted segment by segment, while expressions (anything containing an opening
// parenthesis) and wildcards are treated as trusted SQL and passed through.
// Never pass user input as an expression.
func (db *DB) Quote(identifier string) string {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return identifier
	}
	if identifier == "*" {
		return identifier
	}
	if isNumericLiteral(identifier) {
		return identifier
	}
	lower := strings.ToLower(identifier)
	if index := strings.Index(lower, " as "); index >= 0 {
		left := strings.TrimSpace(identifier[:index])
		right := strings.TrimSpace(identifier[index+4:])
		return db.Quote(left) + " AS " + db.Quote(right)
	}
	// Expressions and wildcard selections must remain untouched so aggregates
	// such as COUNT(*) and sub-select-free functions keep working.
	if strings.ContainsAny(identifier, "(*") {
		return identifier
	}
	if strings.Contains(identifier, ".") {
		parts := strings.Split(identifier, ".")
		quoted := make([]string, 0, len(parts))
		for _, part := range parts {
			if part == "*" {
				quoted = append(quoted, part)
				continue
			}
			quoted = append(quoted, db.quoteIdentifier(part))
		}
		return strings.Join(quoted, ".")
	}
	return db.quoteIdentifier(identifier)
}

func (db *DB) quoteIdentifier(identifier string) string {
	if db.Driver == "mysql" {
		return "`" + strings.ReplaceAll(identifier, "`", "``") + "`"
	}
	return `"` + strings.ReplaceAll(identifier, `"`, `""`) + `"`
}

func isNumericLiteral(identifier string) bool {
	if identifier == "" {
		return false
	}
	dot := false
	for index, char := range identifier {
		switch {
		case char >= '0' && char <= '9':
		case char == '.' && !dot && index > 0 && index < len(identifier)-1:
			dot = true
		default:
			return false
		}
	}
	return true
}

// ListTables returns the tables in the current schema.
func (db *DB) ListTables() ([]string, error) {
	var query string
	switch db.Driver {
	case "sqlite":
		query = `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`
	case "mysql":
		query = `SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() ORDER BY table_name`
	default:
		query = `SELECT tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename`
	}
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}

// HasTable reports whether a table exists.
func (db *DB) HasTable(table string) (bool, error) {
	tables, err := db.ListTables()
	if err != nil {
		return false, err
	}
	for _, name := range tables {
		if strings.EqualFold(name, table) {
			return true, nil
		}
	}
	return false, nil
}

// ScanRows converts sql.Rows into Records.
func ScanRows(rows *sql.Rows) (Records, error) {
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	records := Records{}
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for index := range values {
			pointers[index] = &values[index]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
		record := Record{}
		for index, column := range columns {
			switch typed := values[index].(type) {
			case []byte:
				record[column] = string(typed)
			default:
				record[column] = typed
			}
		}
		records = append(records, record)
	}
	return records, rows.Err()
}
