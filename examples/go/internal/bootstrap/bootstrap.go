// Package bootstrap is the composition root: the ONLY package that imports concrete implementations of every
// module and layer. Only cmd/ imports it. Configuration comes from cmd/, never from os.Getenv here.
package bootstrap

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"time"

	customersoutput "example.com/shop/internal/modules/customers/application/ports/output"
	customersgateways "example.com/shop/internal/modules/customers/infrastructure/gateways"
	loyaltyoutput "example.com/shop/internal/modules/loyalty/application/ports/output"
	loyaltygateways "example.com/shop/internal/modules/loyalty/infrastructure/gateways"
	ordersoutput "example.com/shop/internal/modules/orders/application/ports/output"
	ordersgateways "example.com/shop/internal/modules/orders/infrastructure/gateways"
	"example.com/shop/internal/platform/db"
	"example.com/shop/internal/platform/events"
	"example.com/shop/internal/platform/web"
)

// The outbox policy: product decisions, not settings, so they are constants here and no environment variable.
const (
	OutboxMaxAttempts   = 10              // then an event is given up and reported: it needs a person
	OutboxRetryInterval = 5 * time.Second // how often cmd/ drains the outboxes, for the events that failed
)

type Config struct {
	DatabaseDSN string       // ":memory:" or a file path
	AuditLog    func(string) // where every integration event is written, one line each
}

// App is what cmd/ runs: the HTTP handler, the connection (for the caller to close) and the outbox drain (for the
// caller to call every OutboxRetryInterval).
type App struct {
	Handler http.Handler
	DB      *sql.DB
	Drain   func(context.Context)
}

// New wires every module on SQLite.
func New(cfg Config) (App, error) {
	// 1. Drivers (platform)
	conn, err := db.Open(cfg.DatabaseDSN)
	if err != nil {
		return App{}, err
	}
	if err := db.Migrate(conn, []db.Migration{customersMigrations, ordersMigrations, loyaltyMigrations}); err != nil {
		return App{}, err
	}
	bus := events.NewBus()
	// Each module's outbox, read by one relay. The repositories drain it after every commit; cmd/ on a timer.
	relay := events.NewRelay([]events.OutboxStore{
		customersOutbox(customersgateways.NewSQLCustomerOutbox(conn)),
		ordersOutbox(ordersgateways.NewSQLOrderOutbox(conn)),
	}, bus, OutboxMaxAttempts, logOutboxError)

	// 2. Modules
	handler := assemble(bus, repositories{
		customers: customersgateways.NewSQLCustomerRepository(conn, relay.Drain),
		orders:    ordersgateways.NewSQLOrderRepository(conn, relay.Drain),
		awards:    loyaltygateways.NewSQLAwardRepository(conn),
	}, newID)
	bus.SubscribeAll(auditTrail(cfg.AuditLog)) // every integration event, whoever publishes it
	return App{Handler: handler, DB: conn, Drain: relay.Drain}, nil
}

type repositories struct {
	customers customersoutput.CustomerRepository
	orders    ordersoutput.OrderRepository
	awards    loyaltyoutput.AwardRepository
}

// assemble composes the modules in dependency order on the given repositories, the same in production and in tests.
// Two kinds of tie between modules: orders CALLS customers through its input port; loyalty REACTS to the events
// customers and orders publish, subscribed to the bus.
func assemble(bus *events.Bus, repos repositories, newID func() string) http.Handler {
	defaultLocale := Locales[0]
	customers := composeCustomers(repos.customers, newID, defaultLocale)
	makePlaceOrder := composeOrders(repos.orders, newID, customers.GetCustomer, defaultLocale)
	getPoints := composeLoyalty(repos.awards, bus)
	handlers := web.Handlers{RegisterCustomer: customers.RegisterCustomer, GetCustomer: customers.GetController, MakePlaceOrder: makePlaceOrder, GetPoints: getPoints}
	return web.NewHandler(handlers, Locales)
}

// logOutboxError reports what the relay could not publish. Never to the use case: the change is already stored.
func logOutboxError(err error, e events.Event, gaveUp bool) {
	switch {
	case e == nil:
		log.Printf("Outbox could not be drained: %v", err)
	case gaveUp:
		log.Printf("Outbox gave up on %s after %d attempts: %v", e.EventType(), OutboxMaxAttempts, err)
	default:
		log.Printf("Outbox will retry %s: %v", e.EventType(), err)
	}
}

// auditTrail writes one line per integration event: its type and its JSON. An event delivered again is written
// again: an audit trail of deliveries.
func auditTrail(write func(string)) events.Handler {
	return func(_ context.Context, e events.Event) error {
		data, err := json.Marshal(e)
		if err != nil {
			return err
		}
		write(e.EventType() + " " + string(data))
		return nil
	}
}

// newID returns a random 128-bit id: randomness is injected into the use cases, never used by them directly.
func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
