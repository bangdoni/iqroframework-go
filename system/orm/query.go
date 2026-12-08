package orm

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type executor interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
	Exec(query string, args ...any) (sql.Result, error)
}

type whereKind int

const (
	whereBasic whereKind = iota
	whereIn
	whereNotIn
	whereNull
	whereNotNull
	whereRaw
	whereBetween
)

type whereClause struct {
	kind    whereKind
	boolean string
	column  string
	op      string
	value   any
	values  []any
	raw     string
	args    []any
}

// Query is an immutable-by-convention fluent query builder.
type Query struct {
	db        *DB
	executor  executor
	table     string
	columns   []string
	distinct  bool
	wheres    []whereClause
	joins     []string
	orders    []string
	groups    []string
	havings   []whereClause
	limitVal  *int
	offsetVal *int
}

func (q *Query) exec() executor {
	if q.executor != nil {
		return q.executor
	}
	return q.db.DB
}

// Clone returns an independent copy of the query.
func (q *Query) Clone() *Query {
	copy := *q
	copy.columns = append([]string{}, q.columns...)
	copy.wheres = append([]whereClause{}, q.wheres...)
	copy.joins = append([]string{}, q.joins...)
	copy.orders = append([]string{}, q.orders...)
	copy.groups = append([]string{}, q.groups...)
	copy.havings = append([]whereClause{}, q.havings...)
	return &copy
}

// Select sets the selected columns.
func (q *Query) Select(columns ...string) *Query { q.columns = columns; return q }

// AddSelect appends selected columns.
func (q *Query) AddSelect(columns ...string) *Query {
	q.columns = append(q.columns, columns...)
	return q
}

// Distinct adds DISTINCT.
func (q *Query) Distinct() *Query { q.distinct = true; return q }

// Where adds an AND condition. It accepts (column, value), (column, operator,
// value), or (column) for an IS NULL check.
func (q *Query) Where(column string, args ...any) *Query {
	return q.addWhere("AND", column, args)
}

// OrWhere adds an OR condition.
func (q *Query) OrWhere(column string, args ...any) *Query {
	return q.addWhere("OR", column, args)
}

func (q *Query) addWhere(boolean, column string, args []any) *Query {
	clause := whereClause{kind: whereBasic, boolean: boolean, column: column, op: "="}
	switch len(args) {
	case 0:
		clause.kind = whereNull
	case 1:
		clause.value = args[0]
	case 2:
		if operator, ok := args[0].(string); ok {
			clause.op = sanitizeOperator(operator)
			clause.value = args[1]
		} else {
			clause.value = args[0]
		}
	default:
		clause.op = sanitizeOperator(fmt.Sprint(args[0]))
		clause.value = args[1]
	}
	if values, ok := clause.value.([]any); ok {
		switch clause.op {
		case "=", "IN":
			clause.kind = whereIn
			clause.values = values
		case "<>", "!=", "NOT IN":
			clause.kind = whereNotIn
			clause.values = values
		}
	}
	q.wheres = append(q.wheres, clause)
	return q
}

// allowedOperators is the closed set of comparison operators accepted by the
// builder. Anything else degrades to "=" so an operator coming from user input
// cannot smuggle SQL into the statement.
var allowedOperators = map[string]bool{
	"=": true, "!=": true, "<>": true,
	"<": true, ">": true, "<=": true, ">=": true,
	"LIKE": true, "NOT LIKE": true, "ILIKE": true, "NOT ILIKE": true,
	"IS": true, "IS NOT": true, "IN": true, "NOT IN": true,
	"BETWEEN": true, "GLOB": true,
}

// sanitizeOperator normalizes an operator and rejects unknown fragments.
func sanitizeOperator(operator string) string {
	normalized := strings.ToUpper(strings.Join(strings.Fields(operator), " "))
	if allowedOperators[normalized] {
		return normalized
	}
	return "="
}

// WhereIn adds an IN condition.
func (q *Query) WhereIn(column string, values []any) *Query {
	q.wheres = append(q.wheres, whereClause{kind: whereIn, boolean: "AND", column: column, values: values})
	return q
}

// WhereNotIn adds a NOT IN condition.
func (q *Query) WhereNotIn(column string, values []any) *Query {
	q.wheres = append(q.wheres, whereClause{kind: whereNotIn, boolean: "AND", column: column, values: values})
	return q
}

// WhereNull adds an IS NULL condition.
func (q *Query) WhereNull(column string) *Query {
	q.wheres = append(q.wheres, whereClause{kind: whereNull, boolean: "AND", column: column})
	return q
}

// WhereNotNull adds an IS NOT NULL condition.
func (q *Query) WhereNotNull(column string) *Query {
	q.wheres = append(q.wheres, whereClause{kind: whereNotNull, boolean: "AND", column: column})
	return q
}

// WhereRaw adds a raw SQL condition.
func (q *Query) WhereRaw(condition string, args ...any) *Query {
	q.wheres = append(q.wheres, whereClause{kind: whereRaw, boolean: "AND", raw: condition, args: args})
	return q
}

// OrWhereRaw adds a raw OR condition.
func (q *Query) OrWhereRaw(condition string, args ...any) *Query {
	q.wheres = append(q.wheres, whereClause{kind: whereRaw, boolean: "OR", raw: condition, args: args})
	return q
}

// WhereBetween adds a BETWEEN condition.
func (q *Query) WhereBetween(column string, from, to any) *Query {
	q.wheres = append(q.wheres, whereClause{kind: whereBetween, boolean: "AND", column: column, values: []any{from, to}})
	return q
}

// WhereLike adds a LIKE condition.
func (q *Query) WhereLike(column, pattern string) *Query {
	return q.Where(column, "LIKE", pattern)
}

// WhereID constrains by the primary key.
func (q *Query) WhereID(id any) *Query { return q.Where("id", id) }

// Join adds an INNER JOIN.
func (q *Query) Join(table, first, operator, second string) *Query {
	q.joins = append(q.joins, fmt.Sprintf("INNER JOIN %s ON %s %s %s", q.db.Quote(table), q.db.Quote(first), sanitizeOperator(operator), q.db.Quote(second)))
	return q
}

// LeftJoin adds a LEFT JOIN.
func (q *Query) LeftJoin(table, first, operator, second string) *Query {
	q.joins = append(q.joins, fmt.Sprintf("LEFT JOIN %s ON %s %s %s", q.db.Quote(table), q.db.Quote(first), sanitizeOperator(operator), q.db.Quote(second)))
	return q
}

// OrderBy adds an order clause.
func (q *Query) OrderBy(column, direction string) *Query {
	direction = strings.ToUpper(strings.TrimSpace(direction))
	if direction != "DESC" {
		direction = "ASC"
	}
	q.orders = append(q.orders, q.db.Quote(column)+" "+direction)
	return q
}

// Latest orders by a column descending.
func (q *Query) Latest(column ...string) *Query {
	name := "created_at"
	if len(column) > 0 {
		name = column[0]
	}
	return q.OrderBy(name, "desc")
}

// Oldest orders by a column ascending.
func (q *Query) Oldest(column ...string) *Query { return q.OrderBy(defaultCreatedAt(column), "asc") }

func defaultCreatedAt(columns []string) string {
	if len(columns) > 0 {
		return columns[0]
	}
	return "created_at"
}

// GroupBy adds a grouping column.
func (q *Query) GroupBy(columns ...string) *Query {
	q.groups = append(q.groups, columns...)
	return q
}

// Having adds an AND having condition.
func (q *Query) Having(column string, args ...any) *Query {
	clause := whereClause{kind: whereBasic, boolean: "AND", column: column, op: "="}
	if len(args) == 1 {
		clause.value = args[0]
	} else if len(args) >= 2 {
		clause.op = sanitizeOperator(fmt.Sprint(args[0]))
		clause.value = args[1]
	}
	q.havings = append(q.havings, clause)
	return q
}

// Limit sets the row limit.
func (q *Query) Limit(limit int) *Query { q.limitVal = &limit; return q }

// Offset sets the row offset.
func (q *Query) Offset(offset int) *Query { q.offsetVal = &offset; return q }

// Take is an alias for Limit.
func (q *Query) Take(limit int) *Query { return q.Limit(limit) }

type sqlBuilder struct {
	db   *DB
	args []any
}

func (b *sqlBuilder) add(value any) string {
	b.args = append(b.args, value)
	return b.db.Placeholder(len(b.args))
}

func (q *Query) buildSelect(columns string) (string, []any) {
	builder := &sqlBuilder{db: q.db}
	var sqlText strings.Builder
	sqlText.WriteString("SELECT ")
	if q.distinct {
		sqlText.WriteString("DISTINCT ")
	}
	sqlText.WriteString(columns)
	sqlText.WriteString(" FROM ")
	sqlText.WriteString(q.db.Quote(q.table))
	for _, join := range q.joins {
		sqlText.WriteString(" " + join)
	}
	q.writeWheres(&sqlText, builder, q.wheres)
	if len(q.groups) > 0 {
		sqlText.WriteString(" GROUP BY ")
		quoted := make([]string, 0, len(q.groups))
		for _, group := range q.groups {
			quoted = append(quoted, q.db.Quote(group))
		}
		sqlText.WriteString(strings.Join(quoted, ", "))
	}
	if len(q.havings) > 0 {
		sqlText.WriteString(" HAVING ")
		for index, clause := range q.havings {
			if index > 0 {
				sqlText.WriteString(" " + clause.boolean + " ")
			}
			sqlText.WriteString(q.db.Quote(clause.column))
			sqlText.WriteString(" " + clause.op + " ")
			sqlText.WriteString(builder.add(clause.value))
		}
	}
	if len(q.orders) > 0 {
		sqlText.WriteString(" ORDER BY " + strings.Join(q.orders, ", "))
	}
	if q.limitVal != nil {
		sqlText.WriteString(" LIMIT " + fmt.Sprint(*q.limitVal))
	}
	if q.offsetVal != nil {
		sqlText.WriteString(" OFFSET " + fmt.Sprint(*q.offsetVal))
	}
	return sqlText.String(), builder.args
}

func (q *Query) writeWheres(sqlText *strings.Builder, builder *sqlBuilder, wheres []whereClause) {
	if len(wheres) == 0 {
		return
	}
	sqlText.WriteString(" WHERE ")
	for index, clause := range wheres {
		if index > 0 {
			if clause.boolean == "OR" {
				sqlText.WriteString(" OR ")
			} else {
				sqlText.WriteString(" AND ")
			}
		}
		sqlText.WriteString("(")
		switch clause.kind {
		case whereBasic:
			if clause.value == nil {
				sqlText.WriteString(q.db.Quote(clause.column) + " IS NULL")
				break
			}
			sqlText.WriteString(q.db.Quote(clause.column) + " " + clause.op + " " + builder.add(clause.value))
		case whereIn, whereNotIn:
			if len(clause.values) == 0 {
				if clause.kind == whereIn {
					sqlText.WriteString("1 = 0")
				} else {
					sqlText.WriteString("1 = 1")
				}
				break
			}
			placeholders := make([]string, 0, len(clause.values))
			for _, value := range clause.values {
				placeholders = append(placeholders, builder.add(value))
			}
			operator := "IN"
			if clause.kind == whereNotIn {
				operator = "NOT IN"
			}
			sqlText.WriteString(q.db.Quote(clause.column) + " " + operator + " (" + strings.Join(placeholders, ", ") + ")")
		case whereNull:
			sqlText.WriteString(q.db.Quote(clause.column) + " IS NULL")
		case whereNotNull:
			sqlText.WriteString(q.db.Quote(clause.column) + " IS NOT NULL")
		case whereBetween:
			sqlText.WriteString(q.db.Quote(clause.column) + " BETWEEN " + builder.add(clause.values[0]) + " AND " + builder.add(clause.values[1]))
		case whereRaw:
			condition := clause.raw
			for _, argument := range clause.args {
				replaced := strings.Replace(condition, "?", builder.add(argument), 1)
				condition = replaced
			}
			sqlText.WriteString(condition)
		}
		sqlText.WriteString(")")
	}
}

// ToSQL returns the compiled SELECT statement and bindings for debugging.
func (q *Query) ToSQL() (string, []any) {
	columns := "*"
	if len(q.columns) > 0 {
		columns = q.selectColumns()
	}
	return q.buildSelect(columns)
}

func (q *Query) selectColumns() string {
	columns := make([]string, 0, len(q.columns))
	for _, column := range q.columns {
		columns = append(columns, q.db.Quote(column))
	}
	return strings.Join(columns, ", ")
}

// Get executes the query and returns every record.
func (q *Query) Get() (Records, error) {
	columns := "*"
	if len(q.columns) > 0 {
		columns = q.selectColumns()
	}
	sqlText, args := q.buildSelect(columns)
	rows, err := q.exec().Query(sqlText, args...)
	if err != nil {
		return nil, err
	}
	return ScanRows(rows)
}

// First returns the first record or nil.
func (q *Query) First() (Record, error) {
	clone := q.Clone()
	clone.limitVal = intPointer(1)
	records, err := clone.Get()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, nil
	}
	return records[0], nil
}

// FirstOrFail returns the first record or ErrNotFound.
func (q *Query) FirstOrFail() (Record, error) {
	record, err := q.First()
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, ErrNotFound
	}
	return record, nil
}

// Find loads a record by primary key.
func (q *Query) Find(id any, primaryKey ...string) (Record, error) {
	key := "id"
	if len(primaryKey) > 0 {
		key = primaryKey[0]
	}
	return q.Where(key, id).First()
}

// FindOrFail loads a record by primary key or returns ErrNotFound.
func (q *Query) FindOrFail(id any, primaryKey ...string) (Record, error) {
	record, err := q.Find(id, primaryKey...)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, ErrNotFound
	}
	return record, nil
}

// Count returns the number of matching rows.
func (q *Query) Count() (int64, error) {
	clone := q.Clone()
	clone.columns = nil
	clone.orders = nil
	clone.limitVal = nil
	clone.offsetVal = nil
	sqlText, args := clone.buildSelect("COUNT(*)")
	var count int64
	if err := q.exec().QueryRow(sqlText, args...).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

// Exists reports whether at least one row matches.
func (q *Query) Exists() (bool, error) {
	clone := q.Clone()
	clone.columns = []string{"1"}
	clone.limitVal = intPointer(1)
	records, err := clone.Get()
	if err != nil {
		return false, err
	}
	return len(records) > 0, nil
}

// Value returns a single column from the first row.
func (q *Query) Value(column string) (any, error) {
	clone := q.Clone()
	clone.columns = []string{column}
	clone.limitVal = intPointer(1)
	record, err := clone.First()
	if err != nil || record == nil {
		return nil, err
	}
	return record[column], nil
}

// Pluck returns a slice of values for a column.
func (q *Query) Pluck(column string) ([]any, error) {
	clone := q.Clone()
	clone.columns = []string{column}
	records, err := clone.Get()
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(records))
	for _, record := range records {
		out = append(out, record[column])
	}
	return out, nil
}

// Insert creates a row and returns its generated ID when available.
func (q *Query) Insert(values map[string]any) (int64, error) {
	sqlText, args := q.buildInsert(values)
	result, err := q.exec().Exec(sqlText, args...)
	if err != nil {
		return 0, err
	}
	id, _ := result.LastInsertId()
	return id, nil
}

// InsertGetID creates a row and returns the generated ID. PostgreSQL is
// handled with a RETURNING clause.
func (q *Query) InsertGetID(values map[string]any) (int64, error) {
	sqlText, args := q.buildInsert(values)
	if q.db.Driver == "postgres" {
		column := "id"
		var id int64
		if err := q.exec().QueryRow(sqlText+" RETURNING "+q.db.Quote(column), args...).Scan(&id); err != nil {
			return 0, err
		}
		return id, nil
	}
	result, err := q.exec().Exec(sqlText, args...)
	if err != nil {
		return 0, err
	}
	id, _ := result.LastInsertId()
	return id, nil
}

func (q *Query) buildInsert(values map[string]any) (string, []any) {
	columns := make([]string, 0, len(values))
	for column := range values {
		columns = append(columns, column)
	}
	sort.Strings(columns)
	builder := &sqlBuilder{db: q.db}
	quoted := make([]string, 0, len(columns))
	placeholders := make([]string, 0, len(columns))
	args := make([]any, 0, len(columns))
	for _, column := range columns {
		quoted = append(quoted, q.db.Quote(column))
		args = append(args, values[column])
	}
	for range columns {
		placeholders = append(placeholders, q.db.Placeholder(len(builder.args)+1))
		builder.args = append(builder.args, nil)
	}
	sqlText := "INSERT INTO " + q.db.Quote(q.table) + " (" + strings.Join(quoted, ", ") + ") VALUES (" + strings.Join(placeholders, ", ") + ")"
	return sqlText, args
}

// Update applies values to matching rows.
func (q *Query) Update(values map[string]any) (int64, error) {
	columns := make([]string, 0, len(values))
	for column := range values {
		columns = append(columns, column)
	}
	sort.Strings(columns)
	builder := &sqlBuilder{db: q.db}
	assignments := make([]string, 0, len(columns))
	for _, column := range columns {
		assignments = append(assignments, q.db.Quote(column)+" = "+builder.add(values[column]))
	}
	sqlText := "UPDATE " + q.db.Quote(q.table) + " SET " + strings.Join(assignments, ", ")
	var where strings.Builder
	q.writeWheres(&where, builder, q.wheres)
	sqlText += where.String()
	result, err := q.exec().Exec(sqlText, builder.args...)
	if err != nil {
		return 0, err
	}
	affected, _ := result.RowsAffected()
	return affected, nil
}

// Delete removes matching rows.
func (q *Query) Delete() (int64, error) {
	builder := &sqlBuilder{db: q.db}
	var sqlText strings.Builder
	sqlText.WriteString("DELETE FROM " + q.db.Quote(q.table))
	q.writeWheres(&sqlText, builder, q.wheres)
	result, err := q.exec().Exec(sqlText.String(), builder.args...)
	if err != nil {
		return 0, err
	}
	affected, _ := result.RowsAffected()
	return affected, nil
}

// Increment atomically increments a numeric column.
func (q *Query) Increment(column string, amount int64, extra map[string]any) (int64, error) {
	builder := &sqlBuilder{db: q.db}
	assignments := []string{q.db.Quote(column) + " = " + q.db.Quote(column) + " + " + builder.add(amount)}
	for key, value := range extra {
		assignments = append(assignments, q.db.Quote(key)+" = "+builder.add(value))
	}
	var sqlText strings.Builder
	sqlText.WriteString("UPDATE " + q.db.Quote(q.table) + " SET " + strings.Join(assignments, ", "))
	q.writeWheres(&sqlText, builder, q.wheres)
	result, err := q.exec().Exec(sqlText.String(), builder.args...)
	if err != nil {
		return 0, err
	}
	affected, _ := result.RowsAffected()
	return affected, nil
}

// Chunk iterates over results in chunks.
func (q *Query) Chunk(size int, callback func(Records) (bool, error)) error {
	if size <= 0 {
		size = 100
	}
	page := 1
	for {
		clone := q.Clone()
		clone.Limit(size).Offset((page - 1) * size)
		records, err := clone.Get()
		if err != nil {
			return err
		}
		if len(records) == 0 {
			return nil
		}
		stop, err := callback(records)
		if err != nil {
			return err
		}
		if stop || len(records) < size {
			return nil
		}
		page++
	}
}

// Paginate returns a page of results plus pagination metadata.
func (q *Query) Paginate(page, perPage int) (*Paginator, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 15
	}
	total, err := q.Count()
	if err != nil {
		return nil, err
	}
	clone := q.Clone()
	clone.limitVal = intPointer(perPage)
	clone.offsetVal = intPointer((page - 1) * perPage)
	items, err := clone.Get()
	if err != nil {
		return nil, err
	}
	return &Paginator{Items: items, Total: total, PerPage: perPage, CurrentPage: page}, nil
}

func intPointer(value int) *int { return &value }

// IsNotFound reports whether an error is or wraps ErrNotFound.
func IsNotFound(err error) bool { return errors.Is(err, ErrNotFound) }
