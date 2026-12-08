package bootstrap

import (
	"context"
	"errors"
	stdhttp "net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"iqroframework/app"
)

// Serve starts the HTTP server and shuts it down gracefully on SIGINT or
// SIGTERM.
func Serve(container *app.Container) error {
	address := ":" + container.Config.App.Port
	server := &stdhttp.Server{
		Addr:              address,
		Handler:           container.Router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	failures := make(chan error, 1)
	go func() {
		container.Log.Info("server listening", map[string]any{
			"address": address,
			"env":     container.Config.App.Env,
			"debug":   container.Config.App.Debug,
		})
		failures <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		container.Log.Info("shutting down", nil)
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	case err := <-failures:
		if errors.Is(err, stdhttp.ErrServerClosed) {
			return nil
		}
		return err
	}
}
