// Package app holds the application container shared by HTTP controllers and
// console commands.
package app

import (
	"iqroframework/app/models"
	"iqroframework/system/auth"
	"iqroframework/system/cache"
	"iqroframework/system/config"
	"iqroframework/system/events"
	"iqroframework/system/health"
	iqhttp "iqroframework/system/http"
	"iqroframework/system/log"
	"iqroframework/system/orm"
	"iqroframework/system/queue"
	"iqroframework/system/session"
	"iqroframework/system/storage"
	"iqroframework/system/validation"
	"iqroframework/system/view"
)

// Container is the composition root for the application. Every subsystem is
// created once by bootstrap.New and shared by routes, controllers, and
// commands.
type Container struct {
	Config *config.Config
	Log    *log.Logger

	DB    *orm.DB
	DBErr error

	Cache   *cache.Manager
	Storage *storage.Manager

	Sessions *session.Manager
	Auth     *auth.Manager
	Queue    *queue.Manager
	Events   *events.Dispatcher
	Health   *health.Registry

	Views  *view.Engine
	Router *iqhttp.Router

	Validator validation.Database

	Users *models.User
}
