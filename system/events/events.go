// Package events provides a simple synchronous event dispatcher.
package events

import (
	"sync"
)

// Listener handles an event payload.
type Listener func(payload any)

// Dispatcher stores and invokes listeners.
type Dispatcher struct {
	mu        sync.RWMutex
	listeners map[string][]Listener
}

// New creates a dispatcher.
func New() *Dispatcher {
	return &Dispatcher{listeners: map[string][]Listener{}}
}

// Listen registers a listener for an event name.
func (d *Dispatcher) Listen(event string, listener Listener) {
	if d == nil || listener == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.listeners[event] = append(d.listeners[event], listener)
}

// Dispatch invokes every listener for an event.
func (d *Dispatcher) Dispatch(event string, payload any) {
	if d == nil {
		return
	}
	d.mu.RLock()
	listeners := append([]Listener{}, d.listeners[event]...)
	wildcard := append([]Listener{}, d.listeners["*"]...)
	d.mu.RUnlock()
	for _, listener := range listeners {
		listener(payload)
	}
	for _, listener := range wildcard {
		listener(payload)
	}
}

// Has reports whether an event has listeners.
func (d *Dispatcher) Has(event string) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.listeners[event]) > 0 || len(d.listeners["*"]) > 0
}
