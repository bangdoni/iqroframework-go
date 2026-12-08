package controllers

import (
	"iqroframework/app"
	iqhttp "iqroframework/system/http"
)

// Documentation renders the framework guide.
type Documentation struct {
	Base
}

// NewDocumentation creates the documentation controller.
func NewDocumentation(container *app.Container) Documentation {
	return Documentation{Base: NewBase(container)}
}

// Index renders the documentation page.
func (c Documentation) Index(request *iqhttp.Request) *iqhttp.Response {
	return c.Render(request, 200, "documentation", map[string]any{
		"title": "Documentation — Iqro Framework",
	})
}
