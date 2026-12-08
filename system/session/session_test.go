package session

import (
	stdhttp "net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newManager() *Manager {
	return NewManager(Options{
		Cookie:   "iqro_session",
		Lifetime: time.Hour,
		Path:     "/",
	})
}

func TestSessionPersistenceAndFlash(t *testing.T) {
	manager := newManager()

	request := httptest.NewRequest(stdhttp.MethodGet, "/", nil)
	sess := manager.Start(request)
	sess.Set("user_id", "7")
	sess.Flash("status", "saved")

	cookie := manager.Save(sess)
	if cookie == nil {
		t.Fatal("expected a session cookie for a new session")
	}

	next := httptest.NewRequest(stdhttp.MethodGet, "/", nil)
	next.AddCookie(cookie)
	restored := manager.Start(next)
	if restored.GetString("user_id", "") != "7" {
		t.Fatalf("expected user_id 7, got %q", restored.GetString("user_id", ""))
	}
	if restored.GetFlash("status") != "saved" {
		t.Fatalf("expected flash message, got %v", restored.GetFlash("status"))
	}
	manager.Save(restored)
	if restored.HasFlash("status") {
		t.Fatal("flash data should be consumed after save")
	}
}

func TestSessionOldInputErrorsAndCSRF(t *testing.T) {
	manager := newManager()
	sess := manager.Start(httptest.NewRequest(stdhttp.MethodGet, "/", nil))

	sess.SetOld(map[string]any{"email": "doni@example.com"})
	if sess.Old("email") != "doni@example.com" {
		t.Fatalf("unexpected old input %v", sess.Old("email"))
	}

	sess.SetErrors(map[string][]string{"email": {"is invalid"}})
	if sess.Error("email") != "is invalid" {
		t.Fatalf("unexpected error %q", sess.Error("email"))
	}

	token := sess.CSRF()
	if token == "" {
		t.Fatal("expected a CSRF token")
	}
	if token != sess.CSRF() {
		t.Fatal("CSRF token should be stable within a session")
	}
}

func TestSessionRegenerateAndInvalidate(t *testing.T) {
	manager := newManager()
	sess := manager.Start(httptest.NewRequest(stdhttp.MethodGet, "/", nil))
	original := sess.ID()
	sess.Set("value", "x")

	sess.Regenerate()
	if sess.ID() == original {
		t.Fatal("expected a new session id")
	}

	regenerated := sess.ID()
	sess.Invalidate()
	if manager.Find(regenerated) != nil {
		t.Fatal("expected the session to be removed")
	}
}
