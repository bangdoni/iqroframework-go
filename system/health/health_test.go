package health

import (
	"context"
	"errors"
	stdhttp "net/http"
	"testing"
)

func TestRegistryHealthy(t *testing.T) {
	registry := NewRegistry()
	registry.Add("database", func(context.Context) error { return nil })
	report := registry.Run(context.Background())
	if report.Status != "ok" {
		t.Fatalf("expected ok, got %q", report.Status)
	}
	if len(report.Checks) != 1 || report.Checks[0].Status != "ok" {
		t.Fatalf("unexpected checks %#v", report.Checks)
	}
	if StatusCode(report) != stdhttp.StatusOK {
		t.Fatalf("expected 200, got %d", StatusCode(report))
	}
}

func TestRegistryUnhealthy(t *testing.T) {
	registry := NewRegistry()
	registry.Add("database", func(context.Context) error { return errors.New("down") })
	report := registry.Run(context.Background())
	if report.Status != "error" {
		t.Fatalf("expected error, got %q", report.Status)
	}
	if report.Checks[0].Error != "down" {
		t.Fatalf("unexpected error %q", report.Checks[0].Error)
	}
	if StatusCode(report) != stdhttp.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", StatusCode(report))
	}
}
