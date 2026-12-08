// Package health provides a probe registry for the /health endpoint.
package health

import (
	"context"
	stdhttp "net/http"
	"time"
)

// Probe checks a subsystem.
type Probe func(ctx context.Context) error

// Check pairs a subsystem name with its probe.
type Check struct {
	Name  string
	Probe Probe
}

// Result is the outcome of one probe.
type Result struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
	TimeMs int64  `json:"time_ms"`
}

// Report is the aggregate health report.
type Report struct {
	Status string   `json:"status"`
	Checks []Result `json:"checks"`
}

// Registry holds the configured probes.
type Registry struct {
	checks []Check
}

// NewRegistry creates an empty registry.
func NewRegistry() *Registry { return &Registry{} }

// Add registers a named probe.
func (r *Registry) Add(name string, probe Probe) {
	r.checks = append(r.checks, Check{Name: name, Probe: probe})
}

// Checks returns the registered checks.
func (r *Registry) Checks() []Check { return append([]Check{}, r.checks...) }

// Run executes every probe. The status is "ok" or "error".
func (r *Registry) Run(ctx context.Context) Report {
	results := make([]Result, 0, len(r.checks))
	status := "ok"
	for _, check := range r.checks {
		start := time.Now()
		result := Result{Name: check.Name, Status: "ok"}
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := check.Probe(probeCtx)
		cancel()
		if err != nil {
			result.Status = "error"
			result.Error = err.Error()
			status = "error"
		}
		result.TimeMs = time.Since(start).Milliseconds()
		results = append(results, result)
	}
	return Report{Status: status, Checks: results}
}

// StatusCode maps a report to an HTTP status.
func StatusCode(report Report) int {
	if report.Status == "ok" {
		return stdhttp.StatusOK
	}
	return stdhttp.StatusServiceUnavailable
}
