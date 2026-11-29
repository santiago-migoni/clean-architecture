# Event — Go

The complete, tested version of this code is [`examples/go`](../../../examples/go): the same application in every language.

Files: the domain event in `internal/modules/<a>/domain/events/`, the contract in `internal/modules/<a>/application/ports/published/<event>_v<n>.go`, the mapper, the outbox migration, its queries and the outbox gateway in `internal/modules/<a>/infrastructure/gateways/`, the subscriber in `internal/modules/<b>/infrastructure/subscribers/`, the relay and the bus in `internal/platform/events/`, the wiring in `internal/bootstrap/`. Here `orders` (and `customers`, the same way) publish through their outboxes and `loyalty` reacts.

## The domain event, recorded by the entity (orders)

```go
// Package events holds the orders module's domain events: plain, immutable data about something the
// business cares about. OrderPlaced exists because other modules react to placed orders (loyalty awards points; an
// audit log records them), and the use case must not know who. The Order records it when it is created; the
// repository stores it in orders' outbox with the order, and the infrastructure maps it to the published contract
// (application/ports/published). It imports nothing: the entity imports it, not the other way round.
package events

const OrderPlacedType = "OrderPlaced"

type OrderPlaced struct {
	Type       string `json:"type"`
	OrderID    string `json:"orderId"`
	CustomerID string `json:"customerId"`
	TotalCents int    `json:"totalCents"`
}
```

```go
// Package domain holds the orders module's enterprise business rules. The customer is referenced by id only.
package domain

import "example.com/shop/internal/modules/orders/domain/events"

type Status string

const (
	StatusPending   Status = "PENDING"
	StatusCancelled Status = "CANCELLED"
)

type Line struct {
	ProductID      string
	Quantity       int
	UnitPriceCents int
}

type Order struct {
	id         string
	customerID string
	lines      []Line
	status     Status
	events     []events.OrderPlaced // recorded and not yet stored: the repository writes them to orders' outbox
}

// NewOrder creates a pending order and enforces its invariants. Placing an order is an event: it is recorded.
func NewOrder(id, customerID string, lines []Line) (*Order, error) {
	o, err := Reconstitute(id, customerID, lines, StatusPending)
	if err != nil {
		return nil, err
	}
	o.events = append(o.events, events.OrderPlaced{Type: events.OrderPlacedType, OrderID: o.id, CustomerID: o.customerID, TotalCents: o.TotalCents()})
	return o, nil
}

// Reconstitute rebuilds an order from persistence: the same invariants, no creation-time effects, no events.
func Reconstitute(id, customerID string, lines []Line, status Status) (*Order, error) {
	o := &Order{id: id, customerID: customerID, lines: append([]Line(nil), lines...), status: status}
	if err := o.validate(); err != nil {
		return nil, err
	}
	return o, nil
}

func (o *Order) ID() string         { return o.id }
func (o *Order) CustomerID() string { return o.customerID }
func (o *Order) Status() Status     { return o.status }
func (o *Order) Lines() []Line      { return append([]Line(nil), o.lines...) }

// PullEvents returns the events recorded since the last call, oldest first, and forgets them: they are handed
// over once, to the repository that stores them with the order.
func (o *Order) PullEvents() []events.OrderPlaced {
	pulled := o.events
	o.events = nil
	return pulled
}

func (o *Order) TotalCents() int {
	total := 0
	for _, l := range o.lines {
		total += l.Quantity * l.UnitPriceCents
	}
	return total
}

// CanBeCancelled is a Critical Business Rule.
func (o *Order) CanBeCancelled() bool { return o.status == StatusPending }

func (o *Order) validate() error {
	invalid := func(reason InvalidOrderReason, detail string) error {
		return &InvalidOrderError{Reason: reason, Detail: detail}
	}
	if o.customerID == "" {
		return invalid(ReasonCustomerRequired, "Order must reference a customer")
	}
	if len(o.lines) == 0 {
		return invalid(ReasonNoLines, "Order must have at least one line")
	}
	for _, l := range o.lines {
		switch {
		case l.ProductID == "":
			return invalid(ReasonProductRequired, "Line product id must not be empty")
		case l.Quantity <= 0:
			return invalid(ReasonInvalidQuantity, "Line quantity must be a positive integer")
		case l.UnitPriceCents < 0:
			return invalid(ReasonInvalidUnitPrice, "Unit price must be a non-negative integer (cents)")
		}
	}
	return nil
}
```

## The published contract (orders)

```go
// Package published holds the orders module's PUBLISHED CONTRACTS (integration events): what orders announces to
// other modules. Part of the module's public surface, like application/ports/input. Plain, versioned data: it
// imports nothing, so a subscriber depends on this package only, never on orders' domain. A change that breaks a
// subscriber is a new version (v2), published beside v1.
package published

const OrderPlacedV1Type = "orders.order-placed.v1"

type OrderPlacedV1 struct {
	OrderID    string `json:"orderId"`
	CustomerID string `json:"customerId"`
	TotalCents int    `json:"totalCents"`
}

// EventType names the event on the bus.
func (OrderPlacedV1) EventType() string { return OrderPlacedV1Type }
```

The mapper, pure, used by the SQL and the in-memory repository alike:

```go
package gateways

import (
	"encoding/json"
	"fmt"

	"example.com/shop/internal/modules/orders/application/ports/published"
	"example.com/shop/internal/modules/orders/domain/events"
)

// ToPublished maps orders' domain event (its own vocabulary) to its published contract (what other modules may rely
// on). Pure: both repositories call it when they write the outbox, so the SQL and the in-memory gateways publish
// exactly the same thing.
func ToPublished(e events.OrderPlaced) published.OrderPlacedV1 {
	return published.OrderPlacedV1{OrderID: e.OrderID, CustomerID: e.CustomerID, TotalCents: e.TotalCents}
}

// fromPayload decodes an outbox row back to the contract it was written from.
func fromPayload(eventType string, payload []byte) (Event, error) {
	switch eventType {
	case published.OrderPlacedV1Type:
		var e published.OrderPlacedV1
		err := json.Unmarshal(payload, &e)
		return e, err
	}
	return nil, fmt.Errorf("orders outbox: unknown event type %q", eventType)
}
```

## The outbox (orders)

The table belongs to `orders`, created by its own migration:

```sql
-- Owned by the orders module: its OUTBOX. The repository writes one row per domain event in the same transaction
-- as the change; the relay (platform/events) publishes the rows afterwards and retries the ones that failed.
-- payload is the published contract as JSON. A row leaves the queue when published (published_at) or given up
-- after too many attempts (failed_at), with the last error kept for whoever investigates.
CREATE TABLE orders_outbox (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  type         TEXT    NOT NULL,
  payload      TEXT    NOT NULL,
  attempts     INTEGER NOT NULL DEFAULT 0,
  last_error   TEXT,
  published_at TEXT,
  failed_at    TEXT
);
```

The repository stores the order and its events in one transaction, then calls `afterCommit` (the relay's drain, injected by `bootstrap`):

```go
// Package gateways implements the orders module's ports: SQL persistence with its outbox, and the customers lookup.
// The *sql.DB and the afterCommit hook are injected by internal/bootstrap; this package never imports platform.
package gateways

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"

	"example.com/shop/internal/modules/orders/application/ports/output"
	"example.com/shop/internal/modules/orders/domain"
	"example.com/shop/internal/modules/orders/domain/events"
)

// Migrations are this module's schema; bootstrap hands them to the runner in platform/db.
//
//go:embed migrations/*.sql
var Migrations embed.FS

var (
	//go:embed queries/find_order.sql
	findOrder string
	//go:embed queries/find_order_lines.sql
	findOrderLines string
	//go:embed queries/upsert_order.sql
	upsertOrder string
	//go:embed queries/delete_order_lines.sql
	deleteOrderLines string
	//go:embed queries/insert_order_line.sql
	insertOrderLine string
	//go:embed queries/insert_outbox.sql
	insertOutbox string
)

type SQLOrderRepository struct {
	db          *sql.DB
	afterCommit func(context.Context)
}

var _ output.OrderRepository = (*SQLOrderRepository)(nil)

// NewSQLOrderRepository: afterCommit runs once an order and its events are stored. bootstrap passes the relay's
// drain, so the events are published right away; if that fails they wait in the outbox for the next drain. It never
// fails the save. nil means nothing to run.
func NewSQLOrderRepository(db *sql.DB, afterCommit func(context.Context)) *SQLOrderRepository {
	if afterCommit == nil {
		afterCommit = func(context.Context) {}
	}
	return &SQLOrderRepository{db: db, afterCommit: afterCommit}
}

func (r *SQLOrderRepository) FindByID(ctx context.Context, id string) (*domain.Order, error) {
	var customerID, status string
	err := r.db.QueryRowContext(ctx, findOrder, id).Scan(&id, &customerID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, findOrderLines, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []domain.Line
	for rows.Next() {
		var l domain.Line
		if err := rows.Scan(&l.ProductID, &l.Quantity, &l.UnitPriceCents); err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return domain.Reconstitute(id, customerID, lines, domain.Status(status))
}

// Save stores the order, replaces its lines and writes one outbox row per recorded event, in one transaction.
func (r *SQLOrderRepository) Save(ctx context.Context, o *domain.Order) error {
	recorded := o.PullEvents()
	if err := r.save(ctx, o, recorded); err != nil {
		return err
	}
	if len(recorded) > 0 {
		r.afterCommit(ctx)
	}
	return nil
}

func (r *SQLOrderRepository) save(ctx context.Context, o *domain.Order, recorded []events.OrderPlaced) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if _, err := tx.ExecContext(ctx, upsertOrder, o.ID(), o.CustomerID(), string(o.Status())); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, deleteOrderLines, o.ID()); err != nil {
		return err
	}
	for position, l := range o.Lines() {
		if _, err := tx.ExecContext(ctx, insertOrderLine, o.ID(), position, l.ProductID, l.Quantity, l.UnitPriceCents); err != nil {
			return err
		}
	}
	// The OUTBOX: the events are stored in the same transaction as the order, so both happen or neither does.
	for _, e := range recorded {
		contract := ToPublished(e)
		payload, err := json.Marshal(contract)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, insertOutbox, contract.EventType(), string(payload)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
```

The outbox gateway the relay reads. It satisfies the relay's interface without importing it:

```go
package gateways

// Event is any of orders' published contracts: each names itself.
type Event interface{ EventType() string }

// OutboxRecord is one pending row of orders' outbox, decoded back to its published contract. The relay in
// platform/events reads it through bootstrap: this package never imports platform.
type OutboxRecord struct {
	ID       int64
	Event    Event
	Attempts int // failed attempts so far
}
```

```go
package gateways

import (
	"context"
	"database/sql"
	_ "embed"
)

var (
	//go:embed queries/pending_outbox.sql
	pendingOutbox string
	//go:embed queries/mark_outbox_published.sql
	markOutboxPublished string
	//go:embed queries/mark_outbox_failed.sql
	markOutboxFailed string
)

// SQLOrderOutbox is orders' outbox as the relay reads it. The rows are written by SQLOrderRepository, inside its
// transaction; this type only reads them and records what happened to each. It has the shape of the relay's
// OutboxStore (platform/events) without importing it: bootstrap adapts it.
type SQLOrderOutbox struct{ db *sql.DB }

func NewSQLOrderOutbox(db *sql.DB) *SQLOrderOutbox { return &SQLOrderOutbox{db: db} }

// Pending returns the rows still to publish, oldest first.
func (o *SQLOrderOutbox) Pending(ctx context.Context, limit int) ([]OutboxRecord, error) {
	rows, err := o.db.QueryContext(ctx, pendingOutbox, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []OutboxRecord
	for rows.Next() {
		var (
			r         OutboxRecord
			eventType string
			payload   []byte
		)
		if err := rows.Scan(&r.ID, &eventType, &payload, &r.Attempts); err != nil {
			return nil, err
		}
		if r.Event, err = fromPayload(eventType, payload); err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	return records, rows.Err()
}

func (o *SQLOrderOutbox) MarkPublished(ctx context.Context, id int64) error {
	_, err := o.db.ExecContext(ctx, markOutboxPublished, id)
	return err
}

// MarkFailed counts one more failed attempt; with giveUp the row leaves the queue for good (and keeps its error).
func (o *SQLOrderOutbox) MarkFailed(ctx context.Context, id int64, reason string, giveUp bool) error {
	_, err := o.db.ExecContext(ctx, markOutboxFailed, reason, giveUp, id)
	return err
}
```

## The subscribers (loyalty)

```go
// Package subscribers holds the loyalty module's driving adapters for events, like controllers for requests: each
// turns another module's integration event into loyalty's own request. Importing another module's PUBLISHED
// CONTRACT (orders', customers') is the second legal crossing between modules (the first is a call to another
// module's ports/input); the publisher never knows that loyalty exists.
package subscribers

import (
	"context"

	"example.com/shop/internal/modules/loyalty/application/interactors"
	"example.com/shop/internal/modules/orders/application/ports/published"
)

type AwardPointsUseCase interface {
	Execute(ctx context.Context, req interactors.AwardPointsRequest) (interactors.AwardPointsResponse, error)
}

type OrderPlaced struct{ awardPoints AwardPointsUseCase }

func NewOrderPlaced(awardPoints AwardPointsUseCase) *OrderPlaced {
	return &OrderPlaced{awardPoints: awardPoints}
}

func (s *OrderPlaced) Handle(ctx context.Context, e published.OrderPlacedV1) error {
	_, err := s.awardPoints.Execute(ctx, interactors.AwardPointsRequest{OrderID: e.OrderID, CustomerID: e.CustomerID, TotalCents: e.TotalCents})
	return err
}
```

```go
package subscribers

import (
	"context"

	customerspublished "example.com/shop/internal/modules/customers/application/ports/published"
	"example.com/shop/internal/modules/loyalty/application/interactors"
)

type AwardWelcomeBonusUseCase interface {
	Execute(ctx context.Context, req interactors.AwardWelcomeBonusRequest) (interactors.AwardPointsResponse, error)
}

// CustomerRegistered gives a new customer the welcome bonus. Customers never knows that loyalty exists. The use case
// is idempotent, so an event delivered twice (the outbox delivers at least once) counts once.
type CustomerRegistered struct{ awardWelcomeBonus AwardWelcomeBonusUseCase }

func NewCustomerRegistered(awardWelcomeBonus AwardWelcomeBonusUseCase) *CustomerRegistered {
	return &CustomerRegistered{awardWelcomeBonus: awardWelcomeBonus}
}

func (s *CustomerRegistered) Handle(ctx context.Context, e customerspublished.CustomerRegisteredV1) error {
	_, err := s.awardWelcomeBonus.Execute(ctx, interactors.AwardWelcomeBonusRequest{CustomerID: e.CustomerID})
	return err
}
```

The use case is loyalty's own, idempotent by the source of the award (the table's primary key is `(source, source_id)`):

```go
package interactors

import (
	"context"

	"example.com/shop/internal/modules/loyalty/application/ports/output"
	"example.com/shop/internal/modules/loyalty/domain"
)

type AwardWelcomeBonusRequest struct {
	CustomerID string
}

// AwardWelcomeBonus gives a new customer domain.WelcomePoints, once. Like AwardPoints, it knows nothing of how it is
// called: the subscriber in infrastructure translates customers' event into this request.
type AwardWelcomeBonus struct{ awards output.AwardRepository }

func NewAwardWelcomeBonus(awards output.AwardRepository) *AwardWelcomeBonus {
	return &AwardWelcomeBonus{awards: awards}
}

func (uc *AwardWelcomeBonus) Execute(ctx context.Context, req AwardWelcomeBonusRequest) (AwardPointsResponse, error) {
	award, err := domain.NewWelcomeAward(req.CustomerID)
	if err != nil {
		return AwardPointsResponse{}, err
	}
	awarded, err := uc.awards.Add(ctx, award) // idempotent: one welcome per customer
	if err != nil {
		return AwardPointsResponse{}, err
	}
	return AwardPointsResponse{Awarded: awarded, Points: award.Points()}, nil
}
```

## The relay and the bus (platform/events)

```go
package events

import (
	"context"
	"sync"
	"sync/atomic"
)

// Each module stores its events in its own outbox table, in the same transaction as the change (a module owns its
// tables). The Relay reads every outbox bootstrap hands it, publishes each event and records the result:
//   - published → the row leaves the queue;
//   - a subscriber failed → the row stays, with one more attempt, and the next drain tries again (at least once);
//   - maxAttempts reached → the row is given up and reported: it needs a person, not another retry.
//
// Order is kept per outbox: a failing event holds back the later events of its module until it is published or
// given up. bootstrap calls Drain after every commit (afterCommit) and cmd/ on a timer, for the retries.

// OutboxRecord is one pending row of an outbox, decoded back to its published contract.
type OutboxRecord struct {
	ID       int64
	Event    Event
	Attempts int // failed attempts so far
}

// OutboxStore is one module's outbox. The modules' stores never import this package (a module never imports
// platform): bootstrap adapts each one to this interface.
type OutboxStore interface {
	Pending(ctx context.Context, limit int) ([]OutboxRecord, error) // oldest first: not published, not given up
	MarkPublished(ctx context.Context, id int64) error
	MarkFailed(ctx context.Context, id int64, reason string, giveUp bool) error
}

type Publisher interface {
	Publish(ctx context.Context, e Event) error
}

// OnError is told of every failed attempt (gaveUp: it will not be retried), and of an outbox that could not be read
// or updated (e nil).
type OnError func(err error, e Event, gaveUp bool)

const batchSize = 100

type Relay struct {
	stores      []OutboxStore
	bus         Publisher
	maxAttempts int
	onError     OnError

	mu    sync.Mutex  // one drain at a time
	again atomic.Bool // a drain was asked for while one ran: the running one goes round again
}

func NewRelay(stores []OutboxStore, bus Publisher, maxAttempts int, onError OnError) *Relay {
	return &Relay{stores: stores, bus: bus, maxAttempts: maxAttempts, onError: onError}
}

// Drain publishes every pending event. It never fails: what went wrong goes to onError. A drain asked for while one
// runs (another request, or a subscriber whose own save commits) is not run beside or inside it, which would deliver
// the same rows twice: the running drain goes round again instead.
func (r *Relay) Drain(ctx context.Context) {
	r.again.Store(true)
	for r.again.Load() {
		if !r.mu.TryLock() {
			return // the drain that holds the lock sees again, here or after it unlocks
		}
		r.drainWhileAsked(ctx)
	}
}

func (r *Relay) drainWhileAsked(ctx context.Context) {
	defer r.mu.Unlock() // even if onError panics (the test composition root does)
	for r.again.Swap(false) {
		for _, store := range r.stores {
			if err := r.drainStore(ctx, store); err != nil {
				r.onError(err, nil, false) // the outbox itself failed (its database): the next drain retries
			}
		}
	}
}

func (r *Relay) drainStore(ctx context.Context, store OutboxStore) error {
	for {
		batch, err := store.Pending(ctx, batchSize)
		if err != nil || len(batch) == 0 {
			return err
		}
		for _, record := range batch {
			published := r.bus.Publish(ctx, record.Event)
			if published == nil {
				if err := store.MarkPublished(ctx, record.ID); err != nil {
					return err
				}
				continue
			}
			giveUp := record.Attempts+1 >= r.maxAttempts
			if err := store.MarkFailed(ctx, record.ID, published.Error(), giveUp); err != nil {
				return err
			}
			r.onError(published, record.Event, giveUp)
			if !giveUp {
				return nil // keep the order: the later events of this outbox wait for the next drain
			}
		}
	}
}
```

```go
// Package events delivers integration events to the subscribers bootstrap registered, in the same process, and
// relays what the modules wrote to their outboxes (outbox.go). Drivers, like the database: replacing the bus with a
// broker changes no module.
//
// The bus is fed by the relay, never by a use case. It delivers to every subscriber, in order, recovering a panic,
// and then reports the ones that failed, so the relay keeps the event and tries again later (at least once). A
// subscriber may therefore see an event twice: subscribers are idempotent.
package events

import (
	"context"
	"errors"
	"fmt"
)

// Event is any integration event: a published contract names itself.
type Event interface{ EventType() string }

type Handler func(context.Context, Event) error

type Bus struct {
	byType map[string][]Handler
	all    []Handler
}

func NewBus() *Bus { return &Bus{byType: map[string][]Handler{}} }

func (b *Bus) Subscribe(eventType string, h Handler) {
	b.byType[eventType] = append(b.byType[eventType], h)
}

// SubscribeAll receives every event, whatever its type: an audit log, a tracer.
func (b *Bus) SubscribeAll(h Handler) { b.all = append(b.all, h) }

// Publish delivers to every subscriber, even after one fails, and returns their failures joined (nil if none).
func (b *Bus) Publish(ctx context.Context, e Event) error {
	var failures []error
	for _, h := range append(append([]Handler{}, b.byType[e.EventType()]...), b.all...) {
		if err := deliver(ctx, h, e); err != nil {
			failures = append(failures, err)
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("%d subscriber(s) failed on %s: %w", len(failures), e.EventType(), errors.Join(failures...))
	}
	return nil
}

func deliver(ctx context.Context, h Handler, e Event) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("subscriber panicked: %v", v)
		}
	}()
	return h(ctx, e)
}
```

## The wiring (bootstrap)

```go
package bootstrap

import (
	"context"

	customersgateways "example.com/shop/internal/modules/customers/infrastructure/gateways"
	ordersgateways "example.com/shop/internal/modules/orders/infrastructure/gateways"
	"example.com/shop/internal/platform/events"
)

// moduleOutbox is the shape every module's outbox store has (SQL and in-memory), each with its own record type: a
// module never imports platform/events, so bootstrap adapts it to events.OutboxStore.
type moduleOutbox[R any] interface {
	Pending(ctx context.Context, limit int) ([]R, error)
	MarkPublished(ctx context.Context, id int64) error
	MarkFailed(ctx context.Context, id int64, reason string, giveUp bool) error
}

type outboxStore[R any] struct {
	moduleOutbox[R]
	record func(R) events.OutboxRecord
}

func (s outboxStore[R]) Pending(ctx context.Context, limit int) ([]events.OutboxRecord, error) {
	rows, err := s.moduleOutbox.Pending(ctx, limit)
	records := make([]events.OutboxRecord, 0, len(rows))
	for _, r := range rows {
		records = append(records, s.record(r))
	}
	return records, err
}

func customersOutbox(o moduleOutbox[customersgateways.OutboxRecord]) events.OutboxStore {
	return outboxStore[customersgateways.OutboxRecord]{o, func(r customersgateways.OutboxRecord) events.OutboxRecord {
		return events.OutboxRecord{ID: r.ID, Event: r.Event, Attempts: r.Attempts}
	}}
}

func ordersOutbox(o moduleOutbox[ordersgateways.OutboxRecord]) events.OutboxStore {
	return outboxStore[ordersgateways.OutboxRecord]{o, func(r ordersgateways.OutboxRecord) events.OutboxRecord {
		return events.OutboxRecord{ID: r.ID, Event: r.Event, Attempts: r.Attempts}
	}}
}
```

The entry point drains on a timer, for the retries:

```go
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
```

## Tests

The relay:

```go
package events

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
)

// store is an OutboxStore in memory, as each module's store behaves.
type store struct {
	rows []*row
	fail error // Pending fails with it
}

type row struct {
	OutboxRecord
	published, gaveUp bool
	lastError         string
}

func newStore(evs ...Event) *store {
	s := &store{}
	for i, e := range evs {
		s.rows = append(s.rows, &row{OutboxRecord: OutboxRecord{ID: int64(i + 1), Event: e}})
	}
	return s
}

func (s *store) Pending(_ context.Context, limit int) ([]OutboxRecord, error) {
	var out []OutboxRecord
	for _, r := range s.rows {
		if !r.published && !r.gaveUp && len(out) < limit {
			out = append(out, r.OutboxRecord)
		}
	}
	return out, s.fail
}
func (s *store) MarkPublished(_ context.Context, id int64) error {
	s.rows[id-1].published = true
	return nil
}
func (s *store) MarkFailed(_ context.Context, id int64, reason string, giveUp bool) error {
	r := s.rows[id-1]
	r.Attempts++
	r.lastError, r.gaveUp = reason, giveUp
	return nil
}

// bus records what it delivers and fails while failing[type] > 0, once per publish.
type bus struct {
	delivered []string
	failing   map[string]int
	onPublish func()
}

func (b *bus) Publish(_ context.Context, e Event) error {
	if b.onPublish != nil {
		b.onPublish()
	}
	if b.failing[e.EventType()] > 0 {
		b.failing[e.EventType()]--
		return fmt.Errorf("subscriber failed on %s", e.EventType())
	}
	b.delivered = append(b.delivered, e.EventType())
	return nil
}

type report struct {
	event  Event
	gaveUp bool
}

func relay(b *bus, maxAttempts int, stores ...OutboxStore) (*Relay, *[]report) {
	reports := &[]report{}
	return NewRelay(stores, b, maxAttempts, func(_ error, e Event, gaveUp bool) {
		*reports = append(*reports, report{e, gaveUp})
	}), reports
}

func TestPublishesEveryOutboxInIdOrderAndMarksThemPublished(t *testing.T) {
	b := &bus{}
	customers, orders := newStore(event("c1"), event("c2")), newStore(event("o1"))
	r, reports := relay(b, 3, customers, orders)
	r.Drain(context.Background())
	if !slices.Equal(b.delivered, []string{"c1", "c2", "o1"}) || len(*reports) != 0 {
		t.Fatalf("delivered %v, reports %v", b.delivered, *reports)
	}
	if p, _ := customers.Pending(context.Background(), 10); len(p) != 0 {
		t.Fatalf("still pending: %v", p)
	}
	r.Drain(context.Background())
	if len(b.delivered) != 3 {
		t.Fatalf("a published row was delivered again: %v", b.delivered)
	}
}

func TestAFailedEventStaysWithOneMoreAttemptHoldsBackItsOutboxAndIsRetriedOnTheNextDrain(t *testing.T) {
	b := &bus{failing: map[string]int{"o1": 1}}
	orders, customers := newStore(event("o1"), event("o2")), newStore(event("c1"))
	r, reports := relay(b, 3, orders, customers)
	r.Drain(context.Background())
	if !slices.Equal(b.delivered, []string{"c1"}) || orders.rows[0].Attempts != 1 || orders.rows[0].lastError != "subscriber failed on o1" {
		t.Fatalf("delivered %v, rows %+v", b.delivered, orders.rows[0])
	}
	if len(*reports) != 1 || (*reports)[0] != (report{event("o1"), false}) {
		t.Fatalf("reports %v", *reports)
	}
	r.Drain(context.Background())
	if !slices.Equal(b.delivered, []string{"c1", "o1", "o2"}) {
		t.Fatalf("after the retry: %v", b.delivered)
	}
}

func TestGivesUpAtMaxAttemptsReportsItAndGoesOnWithTheNextEvent(t *testing.T) {
	b := &bus{failing: map[string]int{"o1": 99}}
	orders := newStore(event("o1"), event("o2"))
	r, reports := relay(b, 3, orders)
	for range 3 {
		r.Drain(context.Background())
	}
	if !orders.rows[0].gaveUp || orders.rows[0].Attempts != 3 || !slices.Equal(b.delivered, []string{"o2"}) {
		t.Fatalf("row %+v, delivered %v", orders.rows[0], b.delivered)
	}
	if got := *reports; len(got) != 3 || got[0].gaveUp || got[1].gaveUp || !got[2].gaveUp {
		t.Fatalf("reports %v", got)
	}
	r.Drain(context.Background())
	if len(*reports) != 3 {
		t.Fatal("a given-up event is not retried")
	}
}

func TestAnOutboxThatCannotBeReadIsReportedAndTheOthersAreStillDrained(t *testing.T) {
	b := &bus{}
	broken, orders := newStore(), newStore(event("o1"))
	broken.fail = errors.New("database is locked")
	r, reports := relay(b, 3, broken, orders)
	r.Drain(context.Background())
	if !slices.Equal(b.delivered, []string{"o1"}) || len(*reports) != 1 || (*reports)[0].event != nil {
		t.Fatalf("delivered %v, reports %v", b.delivered, *reports)
	}
}

func TestADrainAskedForDuringADrainIsNotNestedButTheRunningOneGoesRoundAgain(t *testing.T) {
	b := &bus{}
	orders := newStore(event("o1"))
	r, _ := relay(b, 3, orders)
	b.onPublish = func() {
		if len(orders.rows) == 1 { // a subscriber's save commits a new event and asks for a drain
			orders.rows = append(orders.rows, &row{OutboxRecord: OutboxRecord{ID: 2, Event: event("o2")}})
			r.Drain(context.Background())
		}
	}
	r.Drain(context.Background())
	if !slices.Equal(b.delivered, []string{"o1", "o2"}) {
		t.Fatalf("delivered %v", b.delivered)
	}
}
```

The subscriber:

```go
package subscribers

import (
	"context"
	"testing"

	customerspublished "example.com/shop/internal/modules/customers/application/ports/published"
	"example.com/shop/internal/modules/loyalty/application/interactors"
)

type recordingWelcome struct {
	requests []interactors.AwardWelcomeBonusRequest
}

func (r *recordingWelcome) Execute(_ context.Context, req interactors.AwardWelcomeBonusRequest) (interactors.AwardPointsResponse, error) {
	r.requests = append(r.requests, req)
	return interactors.AwardPointsResponse{}, nil
}

func TestTranslatesCustomersEventIntoLoyaltysOwnRequest(t *testing.T) {
	useCase := &recordingWelcome{}
	_ = NewCustomerRegistered(useCase).Handle(context.Background(), customerspublished.CustomerRegisteredV1{CustomerID: "c-1"})
	if len(useCase.requests) != 1 || useCase.requests[0] != (interactors.AwardWelcomeBonusRequest{CustomerID: "c-1"}) {
		t.Fatalf("got %+v", useCase.requests)
	}
}
```
