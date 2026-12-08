// Package api contains controllers for the JSON API surface.
package api

import (
	"iqroframework/app"
	"iqroframework/app/controllers"
	"iqroframework/app/resources"
	iqhttp "iqroframework/system/http"
	"iqroframework/system/resource"
)

// ResourceDemo demonstrates the resource pipeline without touching the
// database.
type ResourceDemo struct {
	controllers.Base
}

// NewResourceDemo creates the demo resource controller.
func NewResourceDemo(container *app.Container) ResourceDemo {
	return ResourceDemo{Base: controllers.NewBase(container)}
}

// Show returns one sample resource.
func (c ResourceDemo) Show(request *iqhttp.Request) *iqhttp.Response {
	sample := resources.SampleResource{
		ID:    request.ParamInt("id"),
		Name:  "Demo User",
		Email: "demo@example.com",
		Notes: "Returned by SampleResource",
	}
	return c.Resource(request, resource.New(sample))
}

// List returns a sample collection.
func (c ResourceDemo) List(request *iqhttp.Request) *iqhttp.Response {
	items := []any{
		resources.SampleResource{ID: 1, Name: "Ada", Email: "ada@example.com"},
		resources.SampleResource{ID: 2, Name: "Linus", Email: "linus@example.com"},
		resources.SampleResource{ID: 3, Name: "Grace", Email: "grace@example.com"},
	}
	return c.Resource(request, resource.NewCollection(items...))
}
