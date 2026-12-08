// Package controllers contains the application's HTTP controllers.
package controllers

import (
	"time"

	"iqroframework/app"
	"iqroframework/system/auth"
	iqhttp "iqroframework/system/http"
	"iqroframework/system/resource"
	"iqroframework/system/validation"
	"iqroframework/system/view"
)

// Base provides shared helpers to controllers.
type Base struct {
	App *app.Container
}

// NewBase creates a controller base bound to the application container.
func NewBase(container *app.Container) Base { return Base{App: container} }

// Render renders a template and returns an HTML response.
func (b Base) Render(request *iqhttp.Request, status int, name string, data map[string]any) *iqhttp.Response {
	if data == nil {
		data = map[string]any{}
	}
	if _, ok := data["year"]; !ok {
		data["year"] = time.Now().Year()
	}

	sess := auth.Session(request)
	var user any
	if b.App.Auth != nil {
		user = b.App.Auth.User(request)
	}

	context := &view.Context{Request: request, Session: sess, User: user}
	if sess != nil {
		context.CSRF = sess.CSRF()
	}

	body, err := b.App.Views.Render(name, data, context)
	if err != nil {
		if b.App.Log != nil {
			b.App.Log.Error("view render failed", map[string]any{"view": name, "error": err.Error()})
		}
		if b.App.Config != nil && b.App.Config.App.Debug {
			return iqhttp.HTML(500, "<h1>View error</h1><pre>"+err.Error()+"</pre>")
		}
		return iqhttp.HTML(500, "<h1>500</h1><p>The view could not be rendered.</p>")
	}
	return iqhttp.HTML(status, string(body))
}

// JSON writes a JSON response.
func (b Base) JSON(status int, value any) *iqhttp.Response {
	return iqhttp.JSON(status, value)
}

// Resource renders a JSON resource or collection.
func (b Base) Resource(request *iqhttp.Request, value any) *iqhttp.Response {
	switch typed := value.(type) {
	case *resource.Item:
		return typed.Response(request)
	case *resource.Collection:
		return typed.Response(request)
	default:
		return resource.New(value).Response(request)
	}
}

// Validate checks request input against the rules. On failure it flashes old
// input and validation errors into the session and returns the error.
func (b Base) Validate(request *iqhttp.Request, rules map[string]string) (map[string]any, error) {
	data := request.All()
	validator := validation.New(data).Rules(rules)
	if b.App.Validator != nil {
		validator.WithDB(b.App.Validator)
	}
	if err := validator.Validate(); err != nil {
		if sess := auth.Session(request); sess != nil {
			sess.SetOld(data)
			if invalid, ok := err.(*validation.ValidationError); ok {
				sess.SetErrors(invalid.Errors)
			}
		}
		return nil, err
	}
	if sess := auth.Session(request); sess != nil {
		sess.SetErrors(map[string][]string{})
	}
	return data, nil
}
