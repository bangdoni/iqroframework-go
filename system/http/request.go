// Package http contains Iqro's HTTP foundation: the request and response
// wrappers, the router, and the middleware contract. It is deliberately built
// on top of net/http from the Go standard library.
package http

import (
	"bytes"
	"encoding/json"
	stdhttp "net/http"
	"net/url"
	"strconv"
	"strings"
)

// Params holds the route parameters extracted from the URL path.
type Params map[string]string

// Request wraps *http.Request with route parameters and a request-scoped
// value bag used by middleware (session, authenticated user, ...).
type Request struct {
	*stdhttp.Request
	Params Params

	values   map[string]any
	body     []byte
	bodyRead bool
	jsonData map[string]any
}

// NewRequest wraps a standard request.
func NewRequest(r *stdhttp.Request) *Request {
	return &Request{Request: r, Params: Params{}, values: map[string]any{}}
}

// Param returns a route parameter.
func (r *Request) Param(name string) string { return r.Params[name] }

// ParamInt returns a route parameter parsed as an integer.
func (r *Request) ParamInt(name string) int {
	value, _ := strconv.Atoi(r.Param(name))
	return value
}

// Set stores a request-scoped value.
func (r *Request) Set(key string, value any) {
	if r.values == nil {
		r.values = map[string]any{}
	}
	r.values[key] = value
}

// Get returns a request-scoped value.
func (r *Request) Get(key string) any {
	if r.values == nil {
		return nil
	}
	return r.values[key]
}

// SetUser stores the authenticated user on the request.
func (r *Request) SetUser(user any) { r.Set("auth.user", user) }

// User returns the authenticated user, if any.
func (r *Request) User() any { return r.Get("auth.user") }

// Body returns the raw request body, cached after the first read.
func (r *Request) Body() ([]byte, error) {
	if r.bodyRead {
		return r.body, nil
	}
	r.bodyRead = true
	if r.Request.Body == nil {
		return nil, nil
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(r.Request.Body); err != nil {
		return nil, err
	}
	r.body = buf.Bytes()
	return r.body, nil
}

// JSON decodes a JSON request body into a map and caches the result.
func (r *Request) JSON() map[string]any {
	if r.jsonData != nil {
		return r.jsonData
	}
	data := map[string]any{}
	body, err := r.Body()
	if err == nil && len(body) > 0 {
		_ = json.Unmarshal(body, &data)
	}
	r.jsonData = data
	return data
}

// Input returns a request value from the form, JSON body, or query string.
func (r *Request) Input(key string) string {
	if value, ok := r.All()[key]; ok {
		return toString(value)
	}
	return ""
}

// InputDefault returns a request value or a fallback.
func (r *Request) InputDefault(key, fallback string) string {
	if value := r.Input(key); value != "" {
		return value
	}
	return fallback
}

// All merges query, form, and JSON body values (body wins).
func (r *Request) All() map[string]any {
	out := map[string]any{}
	for key, values := range r.URL.Query() {
		if len(values) > 0 {
			out[key] = values[0]
		}
	}
	if r.Request.Form != nil {
		for key, values := range r.Request.Form {
			if len(values) > 0 {
				out[key] = values[0]
			}
		}
	}
	for key, value := range r.JSON() {
		out[key] = value
	}
	return out
}

// Bind decodes a JSON body into the destination value.
func (r *Request) Bind(dest any) error {
	body, err := r.Body()
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	return json.Unmarshal(body, dest)
}

// Query returns a query-string value.
func (r *Request) QueryString(key, fallback string) string {
	if value := r.URL.Query().Get(key); value != "" {
		return value
	}
	return fallback
}

// WantsJSON reports whether the client prefers a JSON response.
func (r *Request) WantsJSON() bool {
	return strings.HasPrefix(r.URL.Path, "/api") ||
		strings.Contains(r.Header.Get("Accept"), "application/json") ||
		strings.EqualFold(r.Header.Get("X-Requested-With"), "XMLHttpRequest")
}

// IsAPI reports whether the request targets the API surface.
func (r *Request) IsAPI() bool { return strings.HasPrefix(r.URL.Path, "/api") }

// IP returns the client IP, honouring X-Forwarded-For.
func (r *Request) IP() string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[0])
	}
	if realIP := r.Header.Get("X-Real-IP"); realIP != "" {
		return realIP
	}
	host := r.RemoteAddr
	if index := strings.LastIndex(host, ":"); index >= 0 {
		host = host[:index]
	}
	return host
}

// FullURL returns the absolute request URL.
func (r *Request) FullURL() string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		scheme = proto
	}
	return scheme + "://" + r.Host + r.URL.RequestURI()
}

// Referer returns the referring URL.
func (r *Request) Referer() string { return r.Header.Get("Referer") }

// URLParam returns an escaped route parameter (for URL generation helpers).
func (r *Request) EscapedPath() string {
	if r.URL == nil {
		return "/"
	}
	if decoded, err := url.PathUnescape(r.URL.Path); err == nil {
		return decoded
	}
	return r.URL.Path
}

func toString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case []byte:
		return string(typed)
	default:
		return strings.TrimSpace(stringify(typed))
	}
}

func stringify(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	if len(data) >= 2 && data[0] == '"' {
		return strings.Trim(string(data), `"`)
	}
	return string(data)
}
