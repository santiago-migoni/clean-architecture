// Entry point: reads the environment, builds the app through internal/bootstrap and serves it. No wiring here.
// The only file of the project that touches os.Getenv.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"example.com/shop/internal/bootstrap"
)

func main() {
	settings, err := bootstrap.LoadSettings(os.Getenv) // a wrong setting stops here, before anything starts
	if err != nil {
		log.Fatal(err)
	}
	app, err := bootstrap.New(bootstrap.Config{DatabaseDSN: settings.DatabaseDSN, AuditLog: func(line string) { log.Printf("audit %s", line) }})
	if err != nil {
		log.Fatal(err)
	}
	defer app.DB.Close()
	go retryOutboxes(app.Drain) // what a crash or a failed subscriber left in the outboxes is published here
	log.Printf("Server running on port %d", settings.Port)
	log.Fatal(http.ListenAndServe(":"+strconv.Itoa(settings.Port), app.Handler))
}

// retryOutboxes drains at startup and then every bootstrap.OutboxRetryInterval.
func retryOutboxes(drain func(context.Context)) {
	drain(context.Background())
	for range time.Tick(bootstrap.OutboxRetryInterval) {
		drain(context.Background())
	}
}
