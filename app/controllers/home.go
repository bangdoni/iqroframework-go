package controllers

import (
	"time"

	"iqroframework/app"
	iqhttp "iqroframework/system/http"
)

// Home renders the welcome page and the example JSON endpoint.
type Home struct {
	Base
}

// NewHome creates the home controller.
func NewHome(container *app.Container) Home {
	return Home{Base: NewBase(container)}
}

// Index renders the welcome page.
func (c Home) Index(request *iqhttp.Request) *iqhttp.Response {
	return c.Render(request, 200, "home", map[string]any{
		"title": "Home",
		"user":  c.exampleUser(),
	})
}

// API returns the example JSON payload.
func (c Home) API(request *iqhttp.Request) *iqhttp.Response {
	return c.JSON(200, map[string]any{
		"status":  "success",
		"message": "Welcome to Iqro Framework API",
		"data": map[string]any{
			"framework": "Iqro Framework",
			"version":   "1.16.1",
			"user":      c.exampleUser(),
		},
	})
}

func (c Home) exampleUser() any {
	if c.App == nil || c.App.Users == nil {
		return nil
	}
	load := func() (any, error) { return c.App.Users.Find(1) }
	if c.App.Cache == nil {
		user, err := load()
		if err != nil {
			return nil
		}
		return user
	}
	user, err := c.App.Cache.Remember("home.user.1", time.Minute, load)
	if err != nil {
		return nil
	}
	return user
}
