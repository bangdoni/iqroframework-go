package controllers

import (
	"iqroframework/app"
	"iqroframework/system/health"
	iqhttp "iqroframework/system/http"
)

// Health is the liveness/readiness endpoint. It is registered without the web
// or API middleware stack so it stays cheap and keeps working when those
// layers are unhealthy.
type Health struct {
	Base
}

// NewHealth creates the health controller.
func NewHealth(container *app.Container) Health {
	return Health{Base: NewBase(container)}
}

// Index runs every registered probe and returns a JSON report.
func (c Health) Index(request *iqhttp.Request) *iqhttp.Response {
	report := health.Report{Status: "ok"}
	if c.App != nil && c.App.Health != nil {
		report = c.App.Health.Run(request.Context())
	}

	checks := map[string]any{}
	for _, check := range report.Checks {
		entry := map[string]any{"status": statusWord(check.Status)}
		if c.App != nil && c.App.Config != nil && c.App.Config.App.Debug && check.Error != "" {
			entry["detail"] = check.Error
		}
		checks[check.Name] = entry
	}

	return c.JSON(health.StatusCode(report), map[string]any{
		"status": statusWord(report.Status),
		"checks": checks,
	}).WithHeader("Cache-Control", "no-store")
}

func statusWord(status string) string {
	if status == "ok" {
		return "ok"
	}
	return "fail"
}
