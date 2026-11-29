# Example (Go): orders + customers

The Go version of the plugin's reference example: the same application, pieces and tests as the
[TypeScript](../typescript) and [Python](../python) versions. [The overview](../README.md) lists every piece and why it is there.

`net/http` · SQLite (`modernc.org/sqlite`, pure Go) · `go test` · go-arch-lint. Requires Go 1.26+.

```bash
cd examples/go
go vet ./...
go test ./...                       # unit tests and HTTP e2e (both composition roots)
go test -tags integration ./...     # plus the SQL gateways against SQLite
go-arch-lint check                  # both architecture rules, declared per module
go run ./cmd/api                    # http://localhost:8080  (PORT and DB_PATH are optional)
```

In a container (the `Dockerfile`, `.dockerignore` and `compose.yaml` at this folder's root; see the `deploy` skill):

```bash
docker compose up --build                           # http://localhost:8080, data in the shop-data volume
docker build --target api -t shop-api .             # or the image alone: one stage per entry point
docker run --rm -p 8080:8080 -e DB_PATH=/data/shop.db -v shop-data:/data shop-api
```

## Structure

```
cmd/api/main.go                    entry point: environment → bootstrap → serve
internal/
├── modules/
│   ├── customers/
│   │   ├── domain/                customer.go, errors.go, events/customer_registered.go
│   │   ├── application/
│   │   │   ├── ports/input/       get_customer.go          ← public surface: orders calls it
│   │   │   ├── ports/published/   customer_registered_v1.go ← public surface: loyalty subscribes to it
│   │   │   ├── ports/output/      customer_repository.go
│   │   │   └── interactors/       register_customer.go, get_customer.go, errors.go
│   │   └── infrastructure/
│   │       ├── controllers/       controllers.go (http.Handlers)
│   │       └── gateways/          sql_customer_repository.go, sql_customer_outbox.go, published_customer_events.go,
│   │                              queries/*.sql, migrations/*.sql (002: customers_outbox), inmemory/
│   └── orders/
│       ├── domain/                order.go, errors.go, events/order_placed.go
│       ├── application/
│       │   ├── ports/published/   order_placed_v1.go       ← public surface: loyalty subscribes to it
│       │   ├── ports/output/      order_repository.go, customer_lookup.go, place_order_output.go
│       │   └── interactors/       place_order.go, errors.go
│       └── infrastructure/
│           ├── controllers/       place_order.go
│           ├── presenters/        place_order.go
│           └── gateways/          sql_order_repository.go, sql_order_outbox.go, customer_lookup_gateway.go,
│                                  published_order_events.go, queries/*.sql, migrations/*.sql (002: orders_outbox), inmemory/
│   └── loyalty/
│       ├── domain/                points_award.go, errors.go
│       ├── application/           interactors/ (award_points.go, award_welcome_bonus.go, get_points.go) · ports/output/award_repository.go
│       └── infrastructure/
│           ├── subscribers/       order_placed.go, customer_registered.go ← import orders' and customers' published contracts
│           ├── controllers/       get_points.go
│           └── gateways/          sql_award_repository.go, queries/*.sql, migrations/*.sql, inmemory/
├── shared/                        domain_error.go   ← ErrBusinessRule, wrapped by every module's domain error
├── platform/                      db/ (open, migrate) · events/ (bus, outbox relay) · i18n/ (translator) · web/ (routes, locale, PlaceOrder view, recovery)
└── bootstrap/                     bootstrap.go (New) · outbox.go · settings.go (LoadSettings) · locales.go · customers.go · orders.go · loyalty.go · testing.go (NewForTest) · e2e_test.go
```

## Go-specific decisions

- **Tests sit beside the code and are scanned with their layer.** So a use case test uses small local fakes,
  never the in-memory gateways (that import would be `application → infrastructure`). The in-memory gateways
  serve the test composition root (`bootstrap.NewForTest`) and the repository contract test.
- **Queries live in `.sql` files** (`gateways/queries/`), embedded with `//go:embed`; migrations too, handed by
  `bootstrap` to the runner in `platform/db`. `ca-scan` checks their placement and table ownership like any SQL.
- **Errors are values**: `shared.ErrBusinessRule` is wrapped by `ErrInvalidOrder` / `ErrInvalidCustomer`;
  controllers and the presenter match with `errors.Is` / `errors.As`. An unexpected error panics up to the
  recovery middleware in `platform/web`, which logs it and answers 500 without internals.
- **Events go through a transactional outbox, per module.** `NewOrder` / `NewCustomer` record their event;
  `PullEvents()` hands it to the repository, which writes the row and the event (as its published contract, JSON)
  into the module's own outbox table in one `*sql.Tx`, then calls the `afterCommit` func bootstrap injected: the
  relay's `Drain`. `events.Relay` (in `platform/events`) publishes each outbox in id order, marks rows published,
  retries a failed one on the next drain (it holds back the later events of its module) and gives up after
  `bootstrap.OutboxMaxAttempts` (10), reporting it. `cmd/api` drains every `bootstrap.OutboxRetryInterval` (5 s).
  Delivery is at least once, so subscribers are idempotent. The modules' stores never import `platform/`: each has
  its own `OutboxRecord`, and `bootstrap/outbox.go` adapts it to `events.OutboxStore` with one generic type. A drain
  asked for while one runs is not nested (the `sync.Mutex` is only tried): the running one goes round again.
- **Gateway tests against SQLite carry `//go:build integration`** and open their own database (with the
  module's embedded migrations), so they never import `platform/`.
