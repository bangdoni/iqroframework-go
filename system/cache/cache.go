// Package cache provides array (in-memory), file, and Redis cache stores.
package cache

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// Store is the cache contract.
type Store interface {
	Get(key string) (any, bool)
	Put(key string, value any, ttl time.Duration) bool
	Forever(key string, value any) bool
	Has(key string) bool
	Forget(key string) bool
	Flush() bool
	Increment(key string, amount int64) (int64, bool)
	Remember(key string, ttl time.Duration, callback func() (any, error)) (any, error)
}

// Manager applies a namespace to a store.
type Manager struct {
	store  Store
	prefix string
}

// NewManager builds a cache manager for the configured driver.
func NewManager(driver, path, prefix string, redis RedisOptions) (*Manager, error) {
	var store Store
	switch driver {
	case "array", "memory", "":
		store = NewArrayStore()
	case "file":
		if path == "" {
			path = "storage/cache"
		}
		store = NewFileStore(path)
	case "redis":
		store = NewRedisStore(redis)
	default:
		return nil, fmt.Errorf("unsupported cache driver %q", driver)
	}
	return &Manager{store: store, prefix: prefix}, nil
}

// Store returns the underlying store.
func (m *Manager) Store() Store { return m.store }

func (m *Manager) key(key string) string {
	if m.prefix == "" {
		return key
	}
	return m.prefix + ":" + key
}

func (m *Manager) Get(key string) (any, bool) { return m.store.Get(m.key(key)) }
func (m *Manager) Put(key string, value any, ttl time.Duration) bool {
	return m.store.Put(m.key(key), value, ttl)
}
func (m *Manager) Forever(key string, value any) bool { return m.store.Forever(m.key(key), value) }
func (m *Manager) Has(key string) bool                { return m.store.Has(m.key(key)) }
func (m *Manager) Forget(key string) bool             { return m.store.Forget(m.key(key)) }
func (m *Manager) Flush() bool                        { return m.store.Flush() }
func (m *Manager) Increment(key string, amount int64) (int64, bool) {
	return m.store.Increment(m.key(key), amount)
}
func (m *Manager) Remember(key string, ttl time.Duration, callback func() (any, error)) (any, error) {
	return m.store.Remember(m.key(key), ttl, callback)
}

// GetString reads a cached string.
func (m *Manager) GetString(key, fallback string) string {
	if value, ok := m.Get(key); ok {
		if text, ok := value.(string); ok {
			return text
		}
	}
	return fallback
}

// GetInt reads a cached integer.
func (m *Manager) GetInt(key string, fallback int64) int64 {
	if value, ok := m.Get(key); ok {
		switch typed := value.(type) {
		case int64:
			return typed
		case int:
			return int64(typed)
		case float64:
			return int64(typed)
		case json.Number:
			parsed, _ := typed.Int64()
			return parsed
		}
	}
	return fallback
}

// Pull reads and removes a value.
func (m *Manager) Pull(key string) (any, bool) {
	value, ok := m.Get(key)
	m.Forget(key)
	return value, ok
}

// -----------------------------------------------------------------------------
// Array store
// -----------------------------------------------------------------------------

type arrayItem struct {
	value   any
	expires time.Time
}

// ArrayStore is an in-process cache.
type ArrayStore struct {
	mu    sync.RWMutex
	items map[string]arrayItem
}

// NewArrayStore creates an empty array store.
func NewArrayStore() *ArrayStore {
	return &ArrayStore{items: map[string]arrayItem{}}
}

func (s *ArrayStore) Get(key string) (any, bool) {
	s.mu.RLock()
	item, ok := s.items[key]
	s.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if !item.expires.IsZero() && time.Now().After(item.expires) {
		s.Forget(key)
		return nil, false
	}
	return item.value, true
}

func (s *ArrayStore) Put(key string, value any, ttl time.Duration) bool {
	var expires time.Time
	if ttl > 0 {
		expires = time.Now().Add(ttl)
	}
	s.mu.Lock()
	s.items[key] = arrayItem{value: value, expires: expires}
	s.mu.Unlock()
	return true
}

func (s *ArrayStore) Forever(key string, value any) bool { return s.Put(key, value, 0) }

func (s *ArrayStore) Has(key string) bool {
	_, ok := s.Get(key)
	return ok
}

func (s *ArrayStore) Forget(key string) bool {
	s.mu.Lock()
	delete(s.items, key)
	s.mu.Unlock()
	return true
}

func (s *ArrayStore) Flush() bool {
	s.mu.Lock()
	s.items = map[string]arrayItem{}
	s.mu.Unlock()
	return true
}

func (s *ArrayStore) Increment(key string, amount int64) (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := s.items[key]
	if !item.expires.IsZero() && time.Now().After(item.expires) {
		item = arrayItem{}
	}
	current := toInt64(item.value)
	current += amount
	if item.expires.IsZero() {
		s.items[key] = arrayItem{value: current}
	} else {
		s.items[key] = arrayItem{value: current, expires: item.expires}
	}
	return current, true
}

func (s *ArrayStore) Remember(key string, ttl time.Duration, callback func() (any, error)) (any, error) {
	if value, ok := s.Get(key); ok {
		return value, nil
	}
	value, err := callback()
	if err != nil {
		return nil, err
	}
	s.Put(key, value, ttl)
	return value, nil
}

// -----------------------------------------------------------------------------
// File store
// -----------------------------------------------------------------------------

// FileStore persists cache entries as JSON files.
type FileStore struct {
	mu  sync.Mutex
	dir string
}

// NewFileStore creates a file store rooted at dir.
func NewFileStore(dir string) *FileStore {
	_ = os.MkdirAll(dir, 0o755)
	return &FileStore{dir: dir}
}

type fileEnvelope struct {
	Expires int64           `json:"expires"`
	Value   json.RawMessage `json:"value"`
}

func (s *FileStore) path(key string) string {
	return filepath.Join(s.dir, hashKey(key)+".cache")
}

func (s *FileStore) Get(key string) (any, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path(key))
	if err != nil {
		return nil, false
	}
	var envelope fileEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, false
	}
	if envelope.Expires > 0 && time.Now().UnixNano() > envelope.Expires {
		_ = os.Remove(s.path(key))
		return nil, false
	}
	var value any
	if err := json.Unmarshal(envelope.Value, &value); err != nil {
		return nil, false
	}
	return value, true
}

func (s *FileStore) Put(key string, value any, ttl time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(value)
	if err != nil {
		return false
	}
	envelope := fileEnvelope{Value: raw}
	if ttl > 0 {
		envelope.Expires = time.Now().Add(ttl).UnixNano()
	}
	data, err := json.Marshal(envelope)
	if err != nil {
		return false
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return false
	}
	temporary := s.path(key) + ".tmp"
	if err := os.WriteFile(temporary, data, 0o644); err != nil {
		return false
	}
	return os.Rename(temporary, s.path(key)) == nil
}

func (s *FileStore) Forever(key string, value any) bool { return s.Put(key, value, 0) }

func (s *FileStore) Has(key string) bool {
	_, ok := s.Get(key)
	return ok
}

func (s *FileStore) Forget(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return os.Remove(s.path(key)) == nil
}

func (s *FileStore) Flush() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".cache" {
			_ = os.Remove(filepath.Join(s.dir, entry.Name()))
		}
	}
	return true
}

func (s *FileStore) Increment(key string, amount int64) (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var current int64
	if value, ok := s.getLocked(key); ok {
		current = toInt64(value)
	}
	current += amount
	s.putLocked(key, current, 0)
	return current, true
}

// getLocked and putLocked avoid re-locking; callers must hold s.mu.
func (s *FileStore) getLocked(key string) (any, bool) {
	data, err := os.ReadFile(s.path(key))
	if err != nil {
		return nil, false
	}
	var envelope fileEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, false
	}
	if envelope.Expires > 0 && time.Now().UnixNano() > envelope.Expires {
		_ = os.Remove(s.path(key))
		return nil, false
	}
	var value any
	if err := json.Unmarshal(envelope.Value, &value); err != nil {
		return nil, false
	}
	return value, true
}

func (s *FileStore) putLocked(key string, value any, ttl time.Duration) bool {
	raw, err := json.Marshal(value)
	if err != nil {
		return false
	}
	envelope := fileEnvelope{Value: raw}
	if ttl > 0 {
		envelope.Expires = time.Now().Add(ttl).UnixNano()
	}
	data, err := json.Marshal(envelope)
	if err != nil {
		return false
	}
	temporary := s.path(key) + ".tmp"
	if err := os.WriteFile(temporary, data, 0o644); err != nil {
		return false
	}
	return os.Rename(temporary, s.path(key)) == nil
}

func (s *FileStore) Remember(key string, ttl time.Duration, callback func() (any, error)) (any, error) {
	if value, ok := s.Get(key); ok {
		return value, nil
	}
	value, err := callback()
	if err != nil {
		return nil, err
	}
	s.Put(key, value, ttl)
	return value, nil
}

func toInt64(value any) int64 {
	switch typed := value.(type) {
	case int:
		return int64(typed)
	case int64:
		return typed
	case float64:
		return int64(typed)
	case json.Number:
		parsed, _ := typed.Int64()
		return parsed
	case string:
		parsed, _ := strconv.ParseInt(typed, 10, 64)
		return parsed
	}
	return 0
}

var errCacheMiss = errors.New("cache miss")

// ErrMiss is returned by helpers that require an existing entry.
var ErrMiss = errCacheMiss
