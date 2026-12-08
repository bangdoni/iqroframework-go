// Package resources contains the application's JSON API resources.
package resources

import iqhttp "iqroframework/system/http"

// SampleResource is the demo resource used by the API resource controller. It
// does not touch the database; it proves the value → resource → JSON path.
type SampleResource struct {
	ID    int
	Name  string
	Email string
	Notes string
}

// ToArray shapes the resource for JSON output.
func (s SampleResource) ToArray(request *iqhttp.Request) map[string]any {
	out := map[string]any{
		"id":   s.ID,
		"name": s.Name,
	}
	if s.Email != "" {
		out["email"] = s.Email
	}
	out["extra"] = map[string]any{"source": "sample-resource"}
	return out
}
