package auth

import (
	"context"
	stdhttp "net/http"
	"net/http/httptest"
	"testing"
	"time"

	"iqroframework/system/session"

	iqhttp "iqroframework/system/http"
)

type fakeProvider struct {
	users map[string]any
}

func (f fakeProvider) FindByID(_ context.Context, id string) (any, error) {
	return f.users[id], nil
}

func (f fakeProvider) FindByCredentials(_ context.Context, credentials map[string]string) (any, error) {
	if credentials["email"] == "doni@example.com" && credentials["password"] == "secret" {
		return f.users["7"], nil
	}
	return nil, nil
}

func (f fakeProvider) FindByToken(_ context.Context, token string) (any, error) {
	if token == "valid-token" {
		return f.users["7"], nil
	}
	return nil, nil
}

func TestLoginUserAndLogout(t *testing.T) {
	provider := fakeProvider{users: map[string]any{
		"7": map[string]any{"id": 7, "name": "Doni"},
	}}
	manager := NewManager(provider)
	sessions := session.NewManager(session.Options{Cookie: "iqro_session", Lifetime: time.Hour})
	sess := sessions.Start(httptest.NewRequest(stdhttp.MethodGet, "/", nil))

	user, ok := manager.Attempt(sess, map[string]string{
		"email":    "doni@example.com",
		"password": "secret",
	})
	if !ok || user == nil {
		t.Fatal("expected login to succeed")
	}

	request := iqhttp.NewRequest(httptest.NewRequest(stdhttp.MethodGet, "/", nil))
	request.Set("session", sess)
	if !manager.Check(request) {
		t.Fatal("expected Check to be true")
	}
	if manager.ID(request) != "7" {
		t.Fatalf("expected id 7, got %q", manager.ID(request))
	}

	manager.Logout(sess)
	second := iqhttp.NewRequest(httptest.NewRequest(stdhttp.MethodGet, "/", nil))
	second.Set("session", sess)
	if !manager.Guest(second) {
		t.Fatal("expected the user to be logged out")
	}
}

func TestBearerToken(t *testing.T) {
	provider := fakeProvider{users: map[string]any{
		"7": map[string]any{"id": 7, "name": "Doni"},
	}}
	manager := NewManager(provider)
	request := httptest.NewRequest(stdhttp.MethodGet, "/api/me", nil)
	request.Header.Set("Authorization", "Bearer valid-token")

	user := manager.User(iqhttp.NewRequest(request))
	if user == nil {
		t.Fatal("expected a user from the bearer token")
	}
	if DefaultID(user) != "7" {
		t.Fatalf("expected id 7, got %q", DefaultID(user))
	}
}
