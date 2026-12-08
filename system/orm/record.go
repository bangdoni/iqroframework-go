package orm

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Record is a single database row.
type Record map[string]any

// Get returns a raw attribute.
func (r Record) Get(key string, fallback ...any) any {
	if value, ok := r[key]; ok {
		return value
	}
	if len(fallback) > 0 {
		return fallback[0]
	}
	return nil
}

// String returns a string attribute.
func (r Record) String(key string, fallback ...string) string {
	value, ok := r[key]
	if !ok || value == nil {
		if len(fallback) > 0 {
			return fallback[0]
		}
		return ""
	}
	switch typed := value.(type) {
	case string:
		return typed
	case []byte:
		return string(typed)
	default:
		return fmt.Sprint(value)
	}
}

// Int returns an integer attribute.
func (r Record) Int(key string, fallback ...int64) int64 {
	value, ok := r[key]
	if !ok || value == nil {
		if len(fallback) > 0 {
			return fallback[0]
		}
		return 0
	}
	switch typed := value.(type) {
	case int64:
		return typed
	case int:
		return int64(typed)
	case int32:
		return int64(typed)
	case float64:
		return int64(typed)
	case json.Number:
		parsed, _ := typed.Int64()
		return parsed
	case []byte:
		parsed, _ := strconv.ParseInt(string(typed), 10, 64)
		return parsed
	case string:
		parsed, _ := strconv.ParseInt(typed, 10, 64)
		return parsed
	case bool:
		if typed {
			return 1
		}
	}
	return 0
}

// Float returns a float attribute.
func (r Record) Float(key string, fallback ...float64) float64 {
	value, ok := r[key]
	if !ok || value == nil {
		if len(fallback) > 0 {
			return fallback[0]
		}
		return 0
	}
	switch typed := value.(type) {
	case float64:
		return typed
	case float32:
		return float64(typed)
	case int64:
		return float64(typed)
	case int:
		return float64(typed)
	case []byte:
		parsed, _ := strconv.ParseFloat(string(typed), 64)
		return parsed
	case string:
		parsed, _ := strconv.ParseFloat(typed, 64)
		return parsed
	}
	return 0
}

// Bool returns a boolean attribute.
func (r Record) Bool(key string, fallback ...bool) bool {
	value, ok := r[key]
	if !ok || value == nil {
		if len(fallback) > 0 {
			return fallback[0]
		}
		return false
	}
	switch typed := value.(type) {
	case bool:
		return typed
	case int64:
		return typed != 0
	case int:
		return typed != 0
	case float64:
		return typed != 0
	case []byte:
		return string(typed) == "1" || strings.EqualFold(string(typed), "true")
	case string:
		return typed == "1" || strings.EqualFold(typed, "true")
	}
	return false
}

// Time parses an attribute as a time value.
func (r Record) Time(key string, fallback ...time.Time) time.Time {
	value, ok := r[key]
	if !ok || value == nil {
		if len(fallback) > 0 {
			return fallback[0]
		}
		return time.Time{}
	}
	switch typed := value.(type) {
	case time.Time:
		return typed
	case string:
		if parsed, err := parseTime(typed); err == nil {
			return parsed
		}
	case []byte:
		if parsed, err := parseTime(string(typed)); err == nil {
			return parsed
		}
	}
	if len(fallback) > 0 {
		return fallback[0]
	}
	return time.Time{}
}

func parseTime(value string) (time.Time, error) {
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05",
		"2006-01-02",
	} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse time %q", value)
}

// ID returns the conventional id attribute.
func (r Record) ID() any { return r["id"] }

// Only returns a copy containing only the selected attributes.
func (r Record) Only(keys ...string) Record {
	out := Record{}
	for _, key := range keys {
		if value, ok := r[key]; ok {
			out[key] = value
		}
	}
	return out
}

// Except returns a copy without the selected attributes.
func (r Record) Except(keys ...string) Record {
	skip := map[string]bool{}
	for _, key := range keys {
		skip[key] = true
	}
	out := Record{}
	for key, value := range r {
		if !skip[key] {
			out[key] = value
		}
	}
	return out
}

// Merge combines another record into this one.
func (r Record) Merge(other Record) Record {
	for key, value := range other {
		r[key] = value
	}
	return r
}

// ToJSON encodes the record.
func (r Record) ToJSON() ([]byte, error) { return json.Marshal(r) }

// Records is a database result collection.
type Records []Record

// Len returns the number of records.
func (c Records) Len() int { return len(c) }

// IsEmpty reports whether the collection is empty.
func (c Records) IsEmpty() bool { return len(c) == 0 }

// First returns the first record or nil.
func (c Records) First() Record {
	if len(c) == 0 {
		return nil
	}
	return c[0]
}

// Last returns the last record or nil.
func (c Records) Last() Record {
	if len(c) == 0 {
		return nil
	}
	return c[len(c)-1]
}

// Pluck returns a column from every record.
func (c Records) Pluck(key string) []any {
	out := make([]any, 0, len(c))
	for _, record := range c {
		out = append(out, record[key])
	}
	return out
}

// IDs returns every id value.
func (c Records) IDs() []any { return c.Pluck("id") }

// Each calls fn for every record.
func (c Records) Each(fn func(int, Record)) {
	for index, record := range c {
		fn(index, record)
	}
}

// Map transforms every record.
func (c Records) Map(fn func(Record) Record) Records {
	out := make(Records, 0, len(c))
	for _, record := range c {
		out = append(out, fn(record))
	}
	return out
}

// Filter returns records accepted by fn.
func (c Records) Filter(fn func(Record) bool) Records {
	out := Records{}
	for _, record := range c {
		if fn(record) {
			out = append(out, record)
		}
	}
	return out
}

// ToJSON encodes the collection.
func (c Records) ToJSON() ([]byte, error) { return json.Marshal(c) }

// ToMaps returns the collection as a plain slice.
func (c Records) ToMaps() []map[string]any {
	out := make([]map[string]any, 0, len(c))
	for _, record := range c {
		out = append(out, record)
	}
	return out
}
