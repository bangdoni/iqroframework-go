// Package session implements a cookie-backed, in-process session store with
// flash messages, old input, and validation error persistence.
package session

import (
	"crypto/rand"
	"encoding/hex"
	stdhttp "net/http"
	"sync"
	"time"
)

// Manager owns every active session.
type Manager struct {
	mu       sync.RWMutex
	sessions map[string]*Session
	cookie   string
	lifetime time.Duration
	secure   bool
	sameSite stdhttp.SameSite
	path     string
}

// Options configures a session manager.
type Options struct {
	Cookie   string
	Lifetime time.Duration
	Secure   bool
	SameSite stdhttp.SameSite
	Path     string
}

// NewManager creates a session manager.
func NewManager(options Options) *Manager {
	if options.Cookie == "" {
		options.Cookie = "iqro_session"
	}
	if options.Lifetime <= 0 {
		options.Lifetime = 2 * time.Hour
	}
	if options.Path == "" {
		options.Path = "/"
	}
	return &Manager{
		sessions: map[string]*Session{},
		cookie:   options.Cookie,
		lifetime: options.Lifetime,
		secure:   options.Secure,
		sameSite: options.SameSite,
		path:     options.Path,
	}
}

// CookieName returns the configured cookie name.
func (m *Manager) CookieName() string { return m.cookie }

// Start loads the session referenced by the request cookie, creating a new one
// when needed. The session is attached to the manager immediately so data
// survives until the response is written.
func (m *Manager) Start(request *stdhttp.Request) *Session {
	id := ""
	if cookie, err := request.Cookie(m.cookie); err == nil {
		id = cookie.Value
	}
	m.mu.Lock()
	m.sweepLocked()
	existing, ok := m.sessions[id]
	m.mu.Unlock()
	if ok && id != "" && !existing.expired() {
		existing.touch(m.lifetime)
		return existing
	}
	session := &Session{
		manager:  m,
		id:       newID(),
		values:   map[string]any{},
		flashNew: map[string]any{},
		flashOld: map[string]any{},
		expires:  time.Now().Add(m.lifetime),
		isNew:    true,
	}
	m.mu.Lock()
	m.sessions[session.id] = session
	m.mu.Unlock()
	return session
}

// Find returns an existing session or nil.
func (m *Manager) Find(id string) *Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	session, ok := m.sessions[id]
	if !ok || session.expired() {
		return nil
	}
	return session
}

// Save rotates flash data and returns the cookie that must be attached to the
// response when the session was created or regenerated.
func (m *Manager) Save(session *Session) *stdhttp.Cookie {
	if session == nil {
		return nil
	}
	session.mu.Lock()
	session.flashOld = session.flashNew
	session.flashNew = map[string]any{}
	session.clearConsumed()
	session.expires = time.Now().Add(m.lifetime)
	isNew := session.isNew
	session.isNew = false
	id := session.id
	session.mu.Unlock()

	if !isNew {
		return nil
	}
	return &stdhttp.Cookie{
		Name:     m.cookie,
		Value:    id,
		Path:     m.path,
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: m.sameSite,
		MaxAge:   int(m.lifetime.Seconds()),
	}
}

// Destroy removes a session and returns an expiring cookie.
func (m *Manager) Destroy(session *Session) *stdhttp.Cookie {
	if session == nil {
		return nil
	}
	m.mu.Lock()
	delete(m.sessions, session.id)
	m.mu.Unlock()
	return &stdhttp.Cookie{
		Name:     m.cookie,
		Value:    "",
		Path:     m.path,
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: m.sameSite,
		MaxAge:   -1,
	}
}

func (m *Manager) sweepLocked() {
	now := time.Now()
	for id, session := range m.sessions {
		if session.expires.Before(now) {
			delete(m.sessions, id)
		}
	}
}

func newID() string {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return hex.EncodeToString([]byte(time.Now().String()))
	}
	return hex.EncodeToString(buffer)
}

// Session is a single browser session.
type Session struct {
	mu          sync.RWMutex
	manager     *Manager
	id          string
	values      map[string]any
	flashOld    map[string]any
	flashNew    map[string]any
	expires     time.Time
	isNew       bool
	oldConsumed bool
	errConsumed bool
}

func (s *Session) expired() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return time.Now().After(s.expires)
}

func (s *Session) touch(lifetime time.Duration) {
	s.mu.Lock()
	s.expires = time.Now().Add(lifetime)
	s.mu.Unlock()
}

// ID returns the session identifier.
func (s *Session) ID() string { return s.id }

// Get reads a session value.
func (s *Session) Get(key string, fallback ...any) any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if value, ok := s.values[key]; ok {
		return value
	}
	if len(fallback) > 0 {
		return fallback[0]
	}
	return nil
}

// GetString reads a string session value.
func (s *Session) GetString(key, fallback string) string {
	if value, ok := s.Get(key).(string); ok {
		return value
	}
	return fallback
}

// Set writes a session value.
func (s *Session) Set(key string, value any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[key] = value
}

// Has reports whether a key exists.
func (s *Session) Has(key string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.values[key]
	return ok
}

// Forget removes a session value.
func (s *Session) Forget(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.values, key)
}

// All returns a copy of every session value.
func (s *Session) All() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]any, len(s.values))
	for key, value := range s.values {
		out[key] = value
	}
	return out
}

// Pull reads and removes a value.
func (s *Session) Pull(key string, fallback ...any) any {
	value := s.Get(key, fallback...)
	s.Forget(key)
	return value
}

// Invalidate clears all data and regenerates the identifier.
func (s *Session) Invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values = map[string]any{}
	s.flashOld = map[string]any{}
	s.flashNew = map[string]any{}
	s.regenerateLocked()
}

// Regenerate rotates the session identifier (session fixation protection).
func (s *Session) Regenerate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.regenerateLocked()
}

func (s *Session) regenerateLocked() {
	oldID := s.id
	s.id = newID()
	if s.manager != nil {
		s.manager.mu.Lock()
		delete(s.manager.sessions, oldID)
		s.manager.sessions[s.id] = s
		s.manager.mu.Unlock()
	}
	s.isNew = true
}

// Flash stores a message for the next request. Called without a value it
// behaves as a getter.
func (s *Session) Flash(key string, value ...any) any {
	if len(value) == 0 {
		return s.GetFlash(key)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flashNew[key] = value[0]
	return nil
}

// GetFlash reads and removes a flash value.
func (s *Session) GetFlash(key string, fallback ...any) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if value, ok := s.flashOld[key]; ok {
		delete(s.flashOld, key)
		return value
	}
	if len(fallback) > 0 {
		return fallback[0]
	}
	return nil
}

// HasFlash reports whether a flash value exists for this request.
func (s *Session) HasFlash(key string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.flashOld[key]
	return ok
}

// ReFlash keeps every current flash value for one more request.
func (s *Session) ReFlash() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, value := range s.flashOld {
		s.flashNew[key] = value
	}
}

// KeepFlash re-flashes selected keys.
func (s *Session) KeepFlash(keys ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, key := range keys {
		if value, ok := s.flashOld[key]; ok {
			s.flashNew[key] = value
		}
	}
}

// SetOld stores submitted input for the next request.
func (s *Session) SetOld(values map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values["_old"] = values
	s.oldConsumed = false
}

// Old reads previously submitted input.
func (s *Session) Old(key string, fallback ...any) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.oldConsumed = true
	if values, ok := s.values["_old"].(map[string]any); ok {
		if value, exists := values[key]; exists {
			return value
		}
	}
	if len(fallback) > 0 {
		return fallback[0]
	}
	return nil
}

// SetErrors stores validation errors for the next request.
func (s *Session) SetErrors(errors map[string][]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values["_errors"] = errors
	s.errConsumed = false
}

// Errors returns validation errors from the previous request.
func (s *Session) Errors() map[string][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errConsumed = true
	switch typed := s.values["_errors"].(type) {
	case map[string][]string:
		return typed
	case map[string]any:
		out := map[string][]string{}
		for key, value := range typed {
			switch list := value.(type) {
			case []string:
				out[key] = list
			case []any:
				for _, item := range list {
					out[key] = append(out[key], toString(item))
				}
			}
		}
		return out
	}
	return map[string][]string{}
}

// Error returns the first error for a field.
func (s *Session) Error(key string) string {
	if errors := s.Errors(); len(errors[key]) > 0 {
		return errors[key][0]
	}
	return ""
}

// CSRF returns the session CSRF token, generating one when absent.
func (s *Session) CSRF() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if token, ok := s.values["_csrf"].(string); ok && token != "" {
		return token
	}
	token := newID()
	s.values["_csrf"] = token
	return token
}

func (s *Session) clearConsumed() {
	if s.oldConsumed {
		delete(s.values, "_old")
		s.oldConsumed = false
	}
	if s.errConsumed {
		delete(s.values, "_errors")
		s.errConsumed = false
	}
}

func toString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []byte:
		return string(typed)
	case nil:
		return ""
	default:
		return ""
	}
}
