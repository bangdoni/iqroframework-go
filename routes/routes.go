// Package routes registers the application's HTTP routes.
package routes

import (
	"iqroframework/app"
	"iqroframework/app/controllers"
	"iqroframework/app/controllers/api"
	iqhttp "iqroframework/system/http"
	"iqroframework/system/middleware"
)

// Register wires every controller into the router. Web routes get the session
// and CSRF middleware; API routes get CORS and throttling; /health deliberately
// gets neither so a monitor can still reach it.
func Register(container *app.Container) {
	home := controllers.NewHome(container)
	docs := controllers.NewDocumentation(container)
	health := controllers.NewHealth(container)
	demo := api.NewResourceDemo(container)

	web := container.Router.Group("",
		middleware.Session(container.Sessions),
		middleware.ParseBody(10<<20),
		middleware.CSRF(container.Sessions),
	)

	web.Get("/", home.Index).NameRoute("home")
	web.Get("/documentation", docs.Index).NameRoute("documentation")

	apiMiddleware := []iqhttp.Middleware{middleware.CORS(middleware.DefaultCORS())}
	if container.Cache != nil {
		apiMiddleware = append(apiMiddleware, middleware.Throttle(container.Cache, 60, 1))
	}
	apiGroup := container.Router.Group("/api", apiMiddleware...)
	apiGroup.Get("", home.API).NameRoute("home.api")
	apiGroup.Get("/demo", demo.List).NameRoute("api.demo.list")
	apiGroup.Get("/demo/{id}", demo.Show).NameRoute("api.demo.show")

	container.Router.Get("/health", health.Index).NameRoute("health")
}
