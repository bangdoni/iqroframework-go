package cache

import (
	"testing"
	"time"
)

func TestArrayStoreBasics(t *testing.T) {
	store := NewArrayStore()

	if _, ok := store.Get("missing"); ok {
		t.Fatal("unexpected cache hit")
	}
	if !store.Put("name", "iqro", time.Minute) {
		t.Fatal("Put failed")
	}
	if value, ok := store.Get("name"); !ok || value != "iqro" {
		t.Fatalf("expected iqro, got %v", value)
	}
	if !store.Has("name") {
		t.Fatal("expected Has to be true")
	}
	if !store.Forget("name") {
		t.Fatal("Forget failed")
	}
	if store.Has("name") {
		t.Fatal("expected key to be gone")
	}
}

func TestArrayStoreRemember(t *testing.T) {
	store := NewArrayStore()
	calls := 0
	load := func() (any, error) {
		calls++
		return 42, nil
	}

	first, err := store.Remember("answer", time.Minute, load)
	if err != nil || first != 42 {
		t.Fatalf("unexpected first value %v (%v)", first, err)
	}
	second, err := store.Remember("answer", time.Minute, load)
	if err != nil || second != 42 {
		t.Fatalf("unexpected second value %v (%v)", second, err)
	}
	if calls != 1 {
		t.Fatalf("expected one callback call, got %d", calls)
	}
}

func TestArrayStoreExpiry(t *testing.T) {
	store := NewArrayStore()
	store.Put("short", 1, time.Nanosecond)
	time.Sleep(time.Millisecond)
	if _, ok := store.Get("short"); ok {
		t.Fatal("expected the entry to expire")
	}
}

func TestArrayStoreIncrement(t *testing.T) {
	store := NewArrayStore()
	if value, ok := store.Increment("counter", 2); !ok || value != 2 {
		t.Fatalf("expected 2, got %d", value)
	}
	if value, _ := store.Increment("counter", 3); value != 5 {
		t.Fatalf("expected 5, got %d", value)
	}
}

func TestManagerNamespace(t *testing.T) {
	manager, err := NewManager("array", "", "test", RedisOptions{})
	if err != nil {
		t.Fatal(err)
	}
	manager.Put("key", "value", time.Minute)
	if value, ok := manager.Get("key"); !ok || value != "value" {
		t.Fatalf("expected value, got %v", value)
	}
	if !manager.Flush() {
		t.Fatal("Flush failed")
	}
	if manager.Has("key") {
		t.Fatal("expected Flush to remove the key")
	}
}
