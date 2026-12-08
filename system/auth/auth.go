// Package auth implements session and bearer-token authentication.
package auth

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	iqhttp "iqroframework/system/http"
	"iqroframework/system/session"
)

// DefaultSessionKey is the session entry holding the authenticated user id.
const DefaultSessionKey = "_auth_user_id"

// Provider resolves users for the auth manager.
type Provider interface {
	FindByID(ctx context.Context, id string) (any, error)
	FindByCredentials(ctx context.Context, credentials map[string]string) (any, error)
	FindByToken(ctx context.Context, token string) (any, error)
}

// Option customises the auth manager.
type Option func(*Manager)

// WithSessionKey overrides the session key.
func WithSessionKey(key string) Option { return func(m *Manager) { m.sessionKey = key } }

// WithIDResolver overrides how a user id is extracted from a user value.
func WithIDResolver(resolver func(any) string) Option {
	return func(m *Manager) { m.idFunc = resolver }
}

// Manager resolves and tracks the current user.
type Manager struct {
	provider   Provider
	sessionKey string
	idFunc     func(any) string
}

// NewManager creates an auth manager.
func NewManager(provider Provider, options ...Option) *Manager {
	manager := &Manager{
		provider:   provider,
		sessionKey: DefaultSessionKey,
		idFunc:     DefaultID,
	}
	for _, option := range options {
		option(manager)
	}
	return manager
}

// Attempt validates credentials and logs the user in on success.
func (m *Manager) Attempt(session *session.Session, credentials map[string]string) (any, bool) {
	user, err := m.provider.FindByCredentials(context.Background(), credentials)
	if err != nil || user == nil {
		return nil, false
	}
	m.Login(session, user)
	return user, true
}

// Login stores the user id in the session.
func (m *Manager) Login(session *session.Session, user any) {
	if session == nil {
		return
	}
	session.Regenerate()
	session.Set(m.sessionKey, m.idFunc(user))
}

// LoginUsingID logs in a user by id.
func (m *Manager) LoginUsingID(session *session.Session, id string) bool {
	user, err := m.provider.FindByID(context.Background(), id)
	if err != nil || user == nil {
		return false
	}
	m.Login(session, user)
	return true
}

// Logout clears the authenticated user from the session.
func (m *Manager) Logout(session *session.Session) {
	if session == nil {
		return
	}
	session.Forget(m.sessionKey)
	session.Regenerate()
}

// Session returns the session for a request, if the session middleware ran.
func Session(request *iqhttp.Request) *session.Session {
	if value, ok := request.Get("session").(*session.Session); ok {
		return value
	}
	return nil
}

// User resolves the authenticated user for the request. Resolution order is:
// request value (set by middleware), session, then bearer token.
func (m *Manager) User(request *iqhttp.Request) any {
	if user := request.User(); user != nil {
		return user
	}
	if sess := Session(request); sess != nil {
		if id, ok := sess.Get(m.sessionKey).(string); ok && id != "" {
			if user, err := m.provider.FindByID(request.Context(), id); err == nil && user != nil {
				request.SetUser(user)
				return user
			}
		}
	}
	if token := Token(request); token != "" {
		if user, err := m.provider.FindByToken(request.Context(), token); err == nil && user != nil {
			request.SetUser(user)
			return user
		}
	}
	return nil
}

// Check reports whether the request has an authenticated user.
func (m *Manager) Check(request *iqhttp.Request) bool { return m.User(request) != nil }

// Guest reports whether the request is unauthenticated.
func (m *Manager) Guest(request *iqhttp.Request) bool { return m.User(request) == nil }

// ID returns the authenticated user id.
func (m *Manager) ID(request *iqhttp.Request) string {
	user := m.User(request)
	if user == nil {
		return ""
	}
	return m.idFunc(user)
}

// Token extracts a bearer token from the Authorization header or api_token
// query parameter.
func Token(request *iqhttp.Request) string {
	header := request.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(header), "bearer ") {
		return strings.TrimSpace(header[7:])
	}
	return request.QueryString("api_token", "")
}

// DefaultID extracts an id from common user representations.
func DefaultID(user any) string {
	switch typed := user.(type) {
	case nil:
		return ""
	case string:
		return typed
	case int:
		return fmt.Sprint(typed)
	case int64:
		return fmt.Sprint(typed)
	case map[string]any:
		return fmt.Sprint(typed["id"])
	}
	value := reflect.ValueOf(user)
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	if value.Kind() == reflect.Struct {
		for _, name := range []string{"ID", "Id", "id"} {
			field := value.FieldByName(name)
			if field.IsValid() && field.CanInterface() {
				return fmt.Sprint(field.Interface())
			}
		}
	}
	return ""
}
