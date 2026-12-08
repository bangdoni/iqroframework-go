package http

import (
	stdhttp "net/http"
	"net/http/httptest"
	"testing"
)

func TestRouterMatchAndParams(t *testing.T) {
	router := NewRouter()
	router.Get("/posts/{id:[0-9]+}", func(request *Request) *Response {
		return JSON(200, map[string]any{"id": request.ParamInt("id")})
	}).NameRoute("posts.show")

	route, params, methodNotAllowed := router.Match(stdhttp.MethodGet, "/posts/42")
	if route == nil {
		t.Fatal("expected a matching route")
	}
	if methodNotAllowed {
		t.Fatal("did not expect a method-not-allowed result")
	}
	if params["id"] != "42" {
		t.Fatalf("expected id=42, got %q", params["id"])
	}

	if route, _, _ := router.Match(stdhttp.MethodGet, "/posts/abc"); route != nil {
		t.Fatal("constrained parameter should not match letters")
	}
}

func TestRouterNamedURL(t *testing.T) {
	router := NewRouter()
	router.Get("/posts/{id}", func(*Request) *Response { return NoContent() }).NameRoute("posts.show")
	router.Get("/archive/{year:[0-9]{4}}/{slug}", func(*Request) *Response { return NoContent() }).NameRoute("archive")

	if got := router.URL("posts.show", map[string]string{"id": "7"}); got != "/posts/7" {
		t.Fatalf("expected /posts/7, got %q", got)
	}
	if got := router.URL("archive", map[string]string{"year": "2026", "slug": "go"}); got != "/archive/2026/go" {
		t.Fatalf("expected /archive/2026/go, got %q", got)
	}
	if got := router.URL("missing", nil); got != "/" {
		t.Fatalf("expected fallback /, got %q", got)
	}
}

func TestRouterServeHTTPAndErrors(t *testing.T) {
	router := NewRouter()
	router.Use(func(next Handler) Handler {
		return func(request *Request) *Response {
			response := next(request)
			response.WithHeader("X-Test", "yes")
			return response
		}
	})
	router.Get("/hello", func(*Request) *Response { return HTML(200, "<h1>Hello</h1>") })

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(stdhttp.MethodGet, "/hello", nil))
	if recorder.Code != 200 {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if recorder.Header().Get("X-Test") != "yes" {
		t.Fatal("global middleware did not run")
	}

	recorder = httptest.NewRecorder()
	request := httptest.NewRequest(stdhttp.MethodPost, "/hello", nil)
	router.ServeHTTP(recorder, request)
	if recorder.Code != stdhttp.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(stdhttp.MethodGet, "/missing", nil)
	request.Header.Set("Accept", "application/json")
	router.ServeHTTP(recorder, request)
	if recorder.Code != stdhttp.StatusNotFound {
		t.Fatalf("expected 404, got %d", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/json; charset=utf-8" {
		t.Fatalf("expected JSON 404, got %q", contentType)
	}
}
