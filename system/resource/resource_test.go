package resource

import (
	"encoding/json"
	stdhttp "net/http"
	"net/http/httptest"
	"testing"

	iqhttp "iqroframework/system/http"
)

type sample struct {
	ID   int
	Name string
}

func (s sample) ToArray(*iqhttp.Request) map[string]any {
	return map[string]any{"id": s.ID, "name": s.Name}
}

func decode(t *testing.T, response *iqhttp.Response) map[string]any {
	t.Helper()
	payload := map[string]any{}
	if err := json.Unmarshal(response.Body, &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestItemResource(t *testing.T) {
	request := iqhttp.NewRequest(httptest.NewRequest(stdhttp.MethodGet, "/", nil))
	response := New(sample{ID: 1, Name: "Ada"}).Response(request)
	payload := decode(t, response)
	data, ok := payload["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected a data wrapper, got %#v", payload)
	}
	if data["name"] != "Ada" {
		t.Fatalf("unexpected payload %#v", data)
	}

	unwrapped := New(sample{ID: 2, Name: "Linus"}).WithWrap("").Response(request)
	payload = decode(t, unwrapped)
	if _, ok := payload["data"]; ok {
		t.Fatalf("expected no wrapper, got %#v", payload)
	}
}

func TestCollectionResource(t *testing.T) {
	request := iqhttp.NewRequest(httptest.NewRequest(stdhttp.MethodGet, "/", nil))
	response := NewCollection(
		sample{ID: 1, Name: "Ada"},
		sample{ID: 2, Name: "Linus"},
	).WithMeta(map[string]any{"total": 2}).Response(request)

	payload := decode(t, response)
	data, ok := payload["data"].([]any)
	if !ok || len(data) != 2 {
		t.Fatalf("unexpected collection %#v", payload)
	}
	if payload["total"] != float64(2) {
		t.Fatalf("unexpected metadata %#v", payload)
	}
}

func TestAdditionalValues(t *testing.T) {
	request := iqhttp.NewRequest(httptest.NewRequest(stdhttp.MethodGet, "/", nil))
	response := New(sample{ID: 1, Name: "Ada"}).
		Additional(map[string]any{"meta": "extra"}).
		Response(request)
	payload := decode(t, response)
	data := payload["data"].(map[string]any)
	if data["meta"] != "extra" {
		t.Fatalf("unexpected payload %#v", data)
	}
}
