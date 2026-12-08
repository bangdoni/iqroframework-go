// Package view renders html/template views with a shared layout, partials,
// and request-aware helpers (url_for, old, flash, csrf_field, ...).
package view

import (
	"bytes"
	"encoding/json"
	"fmt"
	stdhtml "html/template"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	iqhttp "iqroframework/system/http"
	"iqroframework/system/session"
)

// Context supplies request-aware data to view helpers.
type Context struct {
	Request *iqhttp.Request
	Session *session.Session
	User    any
	CSRF    string

	URL     func(name string, params map[string]string) string
	Env     func(key, fallback string) string
	AppName string
	AppURL  string
	Debug   bool
}

// Engine renders views from a directory.
type Engine struct {
	Dir     string
	URL     func(name string, params map[string]string) string
	Env     func(key, fallback string) string
	AppName string
	AppURL  string
	Debug   bool
}

// New creates a view engine rooted at dir.
func New(dir string) *Engine {
	return &Engine{Dir: dir, AppName: "Iqro", Env: func(_, fallback string) string { return fallback }}
}

// Render renders a view and returns the generated HTML.
func (e *Engine) Render(name string, data map[string]any, context *Context) ([]byte, error) {
	var buffer bytes.Buffer
	if err := e.RenderTo(&buffer, name, data, context); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// RenderTo renders a view into a writer.
func (e *Engine) RenderTo(w io.Writer, name string, data map[string]any, context *Context) error {
	if context == nil {
		context = &Context{}
	}
	if context.AppName == "" {
		context.AppName = e.AppName
	}
	if context.AppURL == "" {
		context.AppURL = e.AppURL
	}
	if context.Env == nil {
		context.Env = e.Env
	}
	if context.URL == nil {
		context.URL = e.URL
	}

	page := map[string]any{}
	for key, value := range data {
		page[key] = value
	}
	page["Request"] = context.Request
	page["User"] = context.User
	page["App"] = context.AppName
	page["Title"] = page["Title"]
	if context.Session != nil {
		page["Errors"] = context.Session.Errors()
	}

	functions := e.funcMap(context)
	layoutPath := filepath.Join(e.Dir, "layout.html")
	viewPath := e.viewPath(name)
	partials, _ := filepath.Glob(filepath.Join(e.Dir, "partials", "*.html"))
	shared, _ := filepath.Glob(filepath.Join(e.Dir, "shared", "*.html"))

	files := []string{layoutPath}
	files = append(files, partials...)
	files = append(files, shared...)
	files = append(files, viewPath)

	template, err := stdhtml.New("layout").Funcs(functions).ParseFiles(files...)
	if err != nil {
		return fmt.Errorf("parse view %s: %w", name, err)
	}
	if err := template.ExecuteTemplate(w, "layout", page); err != nil {
		return fmt.Errorf("render view %s: %w", name, err)
	}
	return nil
}

func (e *Engine) viewPath(name string) string {
	if !strings.HasSuffix(name, ".html") {
		name += ".html"
	}
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(e.Dir, name)
}

func (e *Engine) funcMap(context *Context) stdhtml.FuncMap {
	return stdhtml.FuncMap{
		"url_for": func(name string, params ...map[string]string) string {
			if context.URL == nil {
				return "/"
			}
			values := map[string]string{}
			if len(params) > 0 {
				for key, value := range params[0] {
					values[key] = value
				}
			}
			return context.URL(name, values)
		},
		"route": func(name string, params ...map[string]string) string {
			if context.URL == nil {
				return "/"
			}
			values := map[string]string{}
			if len(params) > 0 {
				for key, value := range params[0] {
					values[key] = value
				}
			}
			return context.URL(name, values)
		},
		"asset": func(path string) string {
			if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
				return path
			}
			if !strings.HasPrefix(path, "/") {
				path = "/" + path
			}
			return strings.TrimRight(context.AppURL, "/") + path
		},
		"old": func(key string, fallback ...any) any {
			if context.Session == nil {
				if len(fallback) > 0 {
					return fallback[0]
				}
				return ""
			}
			return context.Session.Old(key, fallback...)
		},
		"errors": func() map[string][]string {
			if context.Session == nil {
				return map[string][]string{}
			}
			return context.Session.Errors()
		},
		"error": func(key string) string {
			if context.Session == nil {
				return ""
			}
			return context.Session.Error(key)
		},
		"flash": func(key string, fallback ...any) any {
			if context.Session == nil {
				if len(fallback) > 0 {
					return fallback[0]
				}
				return nil
			}
			return context.Session.GetFlash(key, fallback...)
		},
		"has_flash": func(key string) bool {
			if context.Session == nil {
				return false
			}
			return context.Session.HasFlash(key)
		},
		"auth_user":  func() any { return context.User },
		"auth_check": func() bool { return context.User != nil },
		"auth_id": func() string {
			if context.User == nil {
				return ""
			}
			return fmt.Sprint(context.User)
		},
		"csrf_token": func() string {
			if context.CSRF != "" {
				return context.CSRF
			}
			if context.Session != nil {
				return context.Session.CSRF()
			}
			return ""
		},
		"csrf_field": func() stdhtml.HTML {
			token := context.CSRF
			if token == "" && context.Session != nil {
				token = context.Session.CSRF()
			}
			return stdhtml.HTML(`<input type="hidden" name="_token" value="` + stdhtml.HTMLEscapeString(token) + `">`)
		},
		"csrf_meta": func() stdhtml.HTML {
			token := context.CSRF
			if token == "" && context.Session != nil {
				token = context.Session.CSRF()
			}
			return stdhtml.HTML(`<meta name="csrf-token" content="` + stdhtml.HTMLEscapeString(token) + `">`)
		},
		"is_current_url": func(name string, params ...map[string]string) bool {
			if context.Request == nil || context.URL == nil {
				return false
			}
			values := map[string]string{}
			if len(params) > 0 {
				for key, value := range params[0] {
					values[key] = value
				}
			}
			return strings.TrimRight(context.Request.URL.Path, "/") == strings.TrimRight(context.URL(name, values), "/")
		},
		"env": func(key string, fallback ...string) string {
			value := ""
			if len(fallback) > 0 {
				value = fallback[0]
			}
			if context.Env == nil {
				return value
			}
			return context.Env(key, value)
		},
		"config": func(key string, fallback ...string) string {
			value := ""
			if len(fallback) > 0 {
				value = fallback[0]
			}
			if context.Env == nil {
				return value
			}
			return context.Env(key, value)
		},
		"app_name": func() string { return context.AppName },
		"dict": func(values ...any) map[string]any {
			out := map[string]any{}
			for index := 0; index+1 < len(values); index += 2 {
				out[fmt.Sprint(values[index])] = values[index+1]
			}
			return out
		},
		"json": func(value any) stdhtml.JS {
			data, err := json.Marshal(value)
			if err != nil {
				return stdhtml.JS("null")
			}
			return stdhtml.JS(data)
		},
		"date": func(value any, layout ...string) string {
			format := "2006-01-02 15:04:05"
			if len(layout) > 0 {
				format = layout[0]
			}
			switch typed := value.(type) {
			case time.Time:
				return typed.Format(format)
			case string:
				for _, candidate := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
					if parsed, err := time.Parse(candidate, typed); err == nil {
						return parsed.Format(format)
					}
				}
				return typed
			}
			return fmt.Sprint(value)
		},
		"title": func(value string) string {
			if value == "" {
				return ""
			}
			return strings.ToUpper(value[:1]) + value[1:]
		},
		"url_encode": func(value string) string { return url.QueryEscape(value) },
	}
}
