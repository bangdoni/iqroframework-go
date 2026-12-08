// Command iqro starts the HTTP application.
package main

import (
	"log"

	"iqroframework/bootstrap"
)

func main() {
	container, err := bootstrap.New()
	if err != nil {
		log.Fatalf("iqro: %v", err)
	}
	if container.DB == nil {
		container.Log.Warn("starting without a database; /health will report an error", map[string]any{
			"reason": errorString(container.DBErr),
		})
	}
	if err := bootstrap.Serve(container); err != nil {
		log.Fatalf("iqro: %v", err)
	}
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
