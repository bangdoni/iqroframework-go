// Package resource turns models and plain values into JSON API responses with
// an optional top-level "data" wrapper, mirroring the PHP framework's
// JsonResource and ResourceCollection helpers.
package resource

import (
	"encoding/json"

	iqhttp "iqroframework/system/http"
)

// Arrayable is implemented by resources that control their JSON shape.
type Arrayable interface {
	ToArray(request *iqhttp.Request) map[string]any
}

// Item is a single JSON resource.
type Item struct {
	Value any
	Wrap  string
	Extra map[string]any
}

// New creates a single resource wrapped in a "data" key.
func New(value any) *Item { return &Item{Value: value, Wrap: "data"} }

// WithWrap overrides the wrapper key. An empty key disables wrapping.
func (i *Item) WithWrap(key string) *Item { i.Wrap = key; return i }

// Additional merges extra top-level keys into the resource payload.
func (i *Item) Additional(values map[string]any) *Item {
	if i.Extra == nil {
		i.Extra = map[string]any{}
	}
	for key, value := range values {
		i.Extra[key] = value
	}
	return i
}

// ToArray resolves the wrapped value into a map.
func (i *Item) ToArray(request *iqhttp.Request) map[string]any {
	if i == nil {
		return nil
	}
	if arrayable, ok := i.Value.(Arrayable); ok {
		return arrayable.ToArray(request)
	}
	return normalizeMap(i.Value)
}

// Response renders the resource as a 200 JSON response.
func (i *Item) Response(request *iqhttp.Request) *iqhttp.Response {
	payload := i.ToArray(request)
	if payload == nil {
		payload = map[string]any{}
	}
	for key, value := range i.Extra {
		payload[key] = value
	}
	if i.Wrap != "" {
		payload = map[string]any{i.Wrap: payload}
	}
	return iqhttp.JSON(200, payload)
}

// Collection is a list of JSON resources.
type Collection struct {
	Items []any
	Wrap  string
	Meta  map[string]any
}

// NewCollection creates a collection from the supplied values.
func NewCollection(items ...any) *Collection {
	return &Collection{Items: items, Wrap: "data"}
}

// WithWrap overrides the wrapper key. An empty key disables wrapping.
func (c *Collection) WithWrap(key string) *Collection { c.Wrap = key; return c }

// WithMeta adds pagination or other metadata next to the data key.
func (c *Collection) WithMeta(meta map[string]any) *Collection { c.Meta = meta; return c }

// ToArray resolves every item into a JSON-friendly slice.
func (c *Collection) ToArray(request *iqhttp.Request) []map[string]any {
	out := make([]map[string]any, 0, len(c.Items))
	for _, item := range c.Items {
		switch typed := item.(type) {
		case Arrayable:
			out = append(out, typed.ToArray(request))
		case *Item:
			out = append(out, typed.ToArray(request))
		default:
			out = append(out, normalizeMap(item))
		}
	}
	return out
}

// Response renders the collection as a 200 JSON response.
func (c *Collection) Response(request *iqhttp.Request) *iqhttp.Response {
	payload := c.ToArray(request)
	if payload == nil {
		payload = []map[string]any{}
	}
	if c.Wrap == "" {
		return iqhttp.JSON(200, payload)
	}
	result := map[string]any{c.Wrap: payload}
	for key, value := range c.Meta {
		result[key] = value
	}
	return iqhttp.JSON(200, result)
}

func normalizeMap(value any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	if typed, ok := value.(map[string]any); ok {
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			out[key] = item
		}
		return out
	}
	data, err := json.Marshal(value)
	if err != nil {
		return map[string]any{"value": value}
	}
	out := map[string]any{}
	if err := json.Unmarshal(data, &out); err == nil {
		return out
	}
	return map[string]any{"value": value}
}
