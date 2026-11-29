package bootstrap

import (
	"context"
	"fmt"
	"net/http"

	customersinmemory "example.com/shop/internal/modules/customers/infrastructure/gateways/inmemory"
	loyaltyoutput "example.com/shop/internal/modules/loyalty/application/ports/output"
	loyaltyinmemory "example.com/shop/internal/modules/loyalty/infrastructure/gateways/inmemory"
	ordersinmemory "example.com/shop/internal/modules/orders/infrastructure/gateways/inmemory"
	"example.com/shop/internal/platform/events"
)

// TestApp is the TEST composition root: the same use cases, controllers, presenters, outboxes, relay and
// subscriptions on in-memory implementations of the same ports, with deterministic ids.
type TestApp struct {
	Handler   http.Handler
	Orders    *ordersinmemory.OrderRepository
	Published *[]events.Event       // every integration event delivered, in order
	Drain     func(context.Context) // what cmd/ runs on a timer: publishes what is still in the outboxes
}

// NewForTest: in tests a failing subscriber must be seen, so the relay's report panics.
func NewForTest() TestApp {
	return newTestApp(loyaltyinmemory.NewAwardRepository(), func(err error, e events.Event, _ bool) {
		panic(fmt.Sprintf("outbox failed on %v: %v", e, err))
	})
}

func newTestApp(awards loyaltyoutput.AwardRepository, onError events.OnError) TestApp {
	n := 0
	deterministicID := func() string { n++; return fmt.Sprintf("id-%d", n) }
	bus := events.NewBus()
	published := &[]events.Event{}
	bus.SubscribeAll(func(_ context.Context, e events.Event) error { *published = append(*published, e); return nil })

	customersOutboxRows, ordersOutboxRows := customersinmemory.NewOutbox(), ordersinmemory.NewOutbox()
	relay := events.NewRelay([]events.OutboxStore{customersOutbox(customersOutboxRows), ordersOutbox(ordersOutboxRows)},
		bus, OutboxMaxAttempts, onError)
	orders := ordersinmemory.NewOrderRepository(ordersOutboxRows, relay.Drain)
	handler := assemble(bus, repositories{
		customers: customersinmemory.NewCustomerRepository(customersOutboxRows, relay.Drain),
		orders:    orders,
		awards:    awards,
	}, deterministicID)
	return TestApp{Handler: handler, Orders: orders, Published: published, Drain: relay.Drain}
}
