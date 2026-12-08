package view

import (
	"os"
	"path/filepath"
	"testing"
)

func writeView(t *testing.T, root, name, contents string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRenderLayoutContentAndHelpers(t *testing.T) {
	root := t.TempDir()
	writeView(t, root, "layout.html", `{{define "layout"}}<title>{{.Title}}</title><body>{{template "content" .}}</body>{{end}}`)
	writeView(t, root, "hello.html", `{{define "content"}}<h1>{{.Title}}</h1><a href="{{url_for "home"}}">home</a>{{end}}`)

	engine := New(root)
	engine.AppName = "Test"
	engine.URL = func(name string, params map[string]string) string {
		if name == "home" {
			return "/"
		}
		return "/" + name
	}

	html, err := engine.Render("hello", map[string]any{"Title": "Hello <world>"}, &Context{})
	if err != nil {
		t.Fatal(err)
	}
	expected := `<title>Hello &lt;world&gt;</title><body><h1>Hello &lt;world&gt;</h1><a href="/">home</a></body>`
	if string(html) != expected {
		t.Fatalf("unexpected html:\n%s\nwant:\n%s", html, expected)
	}
}

func TestRenderMissingView(t *testing.T) {
	root := t.TempDir()
	writeView(t, root, "layout.html", `{{define "layout"}}{{template "content" .}}{{end}}`)
	if _, err := New(root).Render("missing", nil, nil); err == nil {
		t.Fatal("expected an error for a missing view")
	}
}
