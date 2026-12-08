package events

import "testing"

func TestDispatcher(t *testing.T) {
	dispatcher := New()
	received := []string{}

	dispatcher.Listen("user.created", func(payload any) {
		received = append(received, "specific:"+payload.(string))
	})
	dispatcher.Listen("*", func(payload any) {
		received = append(received, "wildcard:"+payload.(string))
	})

	if !dispatcher.Has("user.created") {
		t.Fatal("expected the event to be registered")
	}
	dispatcher.Dispatch("user.created", "doni")
	if len(received) != 2 {
		t.Fatalf("expected two listeners, got %d", len(received))
	}
	if received[0] != "specific:doni" || received[1] != "wildcard:doni" {
		t.Fatalf("unexpected payloads %v", received)
	}
}

func TestDispatcherMissingEvent(t *testing.T) {
	dispatcher := New()
	dispatcher.Dispatch("nothing", nil)
	if dispatcher.Has("nothing") {
		t.Fatal("dispatching must not register an event")
	}
}
