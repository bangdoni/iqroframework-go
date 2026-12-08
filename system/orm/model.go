package orm

import (
	"encoding/json"
	"time"
)

// Model is a small repository-style base used by application models. Embed it
// in a struct and configure the table, fillable columns, and casts.
type Model struct {
	DB             *DB
	TableName      string
	PrimaryKeyName string

	Fillable []string
	Guarded  []string
	Hidden   []string
	Visible  []string

	Casts      map[string]string
	Appends    map[string]func(Record) any
	Timestamps bool

	CreatedAtColumn string
	UpdatedAtColumn string
}

// NewModel creates a model bound to a table.
func NewModel(db *DB, table string) *Model {
	return &Model{
		DB:              db,
		TableName:       table,
		PrimaryKeyName:  "id",
		Timestamps:      true,
		CreatedAtColumn: "created_at",
		UpdatedAtColumn: "updated_at",
		Casts:           map[string]string{},
		Appends:         map[string]func(Record) any{},
	}
}

// Query starts a query against the model's table.
func (m *Model) Query() *Query { return m.DB.Table(m.TableName) }

// Find loads a record by primary key.
func (m *Model) Find(id any) (Record, error) {
	return m.Query().Find(id, m.PrimaryKeyName)
}

// FindOrFail loads a record or returns ErrNotFound.
func (m *Model) FindOrFail(id any) (Record, error) {
	return m.Query().FindOrFail(id, m.PrimaryKeyName)
}

// All returns every record.
func (m *Model) All() (Records, error) { return m.Query().Get() }

// Where proxies to the query builder.
func (m *Model) Where(column string, args ...any) *Query {
	return m.Query().Where(column, args...)
}

// Count returns the row count.
func (m *Model) Count() (int64, error) { return m.Query().Count() }

// Create inserts a record, applies fillable filtering and timestamps, and
// returns the fresh row.
func (m *Model) Create(values map[string]any) (Record, error) {
	values = m.Filter(values)
	if m.Timestamps {
		now := time.Now().UTC()
		if _, ok := values[m.CreatedAtColumn]; !ok {
			values[m.CreatedAtColumn] = now
		}
		if _, ok := values[m.UpdatedAtColumn]; !ok {
			values[m.UpdatedAtColumn] = now
		}
	}
	id, err := m.Query().InsertGetID(values)
	if err != nil {
		return nil, err
	}
	if id > 0 {
		return m.Find(id)
	}
	return valuesRecord(values), nil
}

// ForceCreate inserts without fillable filtering.
func (m *Model) ForceCreate(values map[string]any) (Record, error) {
	original := m.Fillable
	m.Fillable = nil
	record, err := m.Create(values)
	m.Fillable = original
	return record, err
}

// Update modifies a record by primary key and returns the fresh row.
func (m *Model) Update(id any, values map[string]any) (Record, error) {
	values = m.Filter(values)
	if m.Timestamps {
		values[m.UpdatedAtColumn] = time.Now().UTC()
	}
	if _, err := m.Query().Where(m.PrimaryKeyName, id).Update(values); err != nil {
		return nil, err
	}
	return m.Find(id)
}

// Delete removes a record by primary key.
func (m *Model) Delete(id any) (int64, error) {
	return m.Query().Where(m.PrimaryKeyName, id).Delete()
}

// FirstOrCreate returns the first match or creates it.
func (m *Model) FirstOrCreate(attributes map[string]any, values ...map[string]any) (Record, error) {
	query := m.Query()
	for key, value := range attributes {
		query.Where(key, value)
	}
	if record, err := query.First(); err != nil {
		return nil, err
	} else if record != nil {
		return record, nil
	}
	payload := map[string]any{}
	for key, value := range attributes {
		payload[key] = value
	}
	if len(values) > 0 {
		for key, value := range values[0] {
			payload[key] = value
		}
	}
	return m.Create(payload)
}

// UpdateOrCreate updates an existing match or creates a new record.
func (m *Model) UpdateOrCreate(attributes map[string]any, values map[string]any) (Record, error) {
	query := m.Query()
	for key, value := range attributes {
		query.Where(key, value)
	}
	record, err := query.First()
	if err != nil {
		return nil, err
	}
	if record != nil {
		return m.Update(record[m.PrimaryKeyName], values)
	}
	payload := map[string]any{}
	for key, value := range attributes {
		payload[key] = value
	}
	for key, value := range values {
		payload[key] = value
	}
	return m.Create(payload)
}

// Paginate returns a page of records. Call WithPath on the paginator to set
// the URL used in links.
func (m *Model) Paginate(page, perPage int) (*Paginator, error) {
	return m.Query().Paginate(page, perPage)
}

// Filter keeps only fillable attributes (or drops guarded ones).
func (m *Model) Filter(values map[string]any) map[string]any {
	if len(m.Fillable) == 0 && len(m.Guarded) == 0 {
		out := make(map[string]any, len(values))
		for key, value := range values {
			out[key] = value
		}
		return out
	}
	allowed := map[string]bool{}
	for _, key := range m.Fillable {
		allowed[key] = true
	}
	guarded := map[string]bool{}
	for _, key := range m.Guarded {
		guarded[key] = true
	}
	out := map[string]any{}
	for key, value := range values {
		if len(m.Fillable) > 0 && !allowed[key] {
			continue
		}
		if guarded[key] {
			continue
		}
		out[key] = value
	}
	return out
}

// Serialize applies casts, hidden/visible rules, and appended attributes.
func (m *Model) Serialize(record Record) Record {
	if record == nil {
		return nil
	}
	out := Record{}
	for key, value := range record {
		out[key] = castValue(value, m.Casts[key])
	}
	for key, resolver := range m.Appends {
		out[key] = resolver(record)
	}
	if len(m.Visible) > 0 {
		visible := map[string]bool{}
		for _, key := range m.Visible {
			visible[key] = true
		}
		for key := range out {
			if !visible[key] {
				delete(out, key)
			}
		}
		return out
	}
	for _, key := range m.Hidden {
		delete(out, key)
	}
	return out
}

func castValue(value any, cast string) any {
	if value == nil || cast == "" {
		return value
	}
	switch cast {
	case "int", "integer":
		return Record{"v": value}.Int("v")
	case "float", "double", "decimal":
		return Record{"v": value}.Float("v")
	case "bool", "boolean":
		return Record{"v": value}.Bool("v")
	case "string":
		return Record{"v": value}.String("v")
	case "datetime", "date":
		return Record{"v": value}.Time("v")
	case "json", "array", "object":
		switch typed := value.(type) {
		case string:
			var decoded any
			if err := json.Unmarshal([]byte(typed), &decoded); err == nil {
				return decoded
			}
		}
		return value
	}
	return value
}

func valuesRecord(values map[string]any) Record {
	record := Record{}
	for key, value := range values {
		record[key] = value
	}
	return record
}

// SetPath sets pagination URL metadata.
func (p *Paginator) WithPath(path string, query map[string][]string) *Paginator {
	p.Path = path
	p.Query = query
	return p
}
