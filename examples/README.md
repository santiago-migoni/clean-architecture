# Examples

One reference application, written three times: [TypeScript](typescript), [Python](python) and [Go](go). Each
version is idiomatic in its language, runs, and has its own tests in CI. They are also what the plugin's engine is
verified against (`npm run verify:example`): each must scan clean, and planted violations must be found.

The code in the skills' `references/<language>.md` comes from these projects.

## The application

Three modules, `customers`, `orders` and `loyalty`, over SQLite and HTTP. `orders` calls `customers` (does the
customer exist?); `loyalty` reacts to what the other two announce: a registered customer earns a welcome bonus of 10
points, and a placed order one point per whole dollar. The events are delivered **at least once**, through an outbox:

| Request | Answer |
|---|---|
| `POST /customers` `{name, email}` | `201 {customerId}` · `400 INVALID_CUSTOMER` · `409 EMAIL_ALREADY_REGISTERED` |
| `GET /customers/{id}` | `200 {id, name, email}` · `404 CUSTOMER_NOT_FOUND` |
| `POST /orders` `{customerId, items: [{productId, quantity, unitPriceCents}]}` | `201 {orderId, statusLabel, total}` · `404 CUSTOMER_NOT_FOUND` · `400 INVALID_ORDER` |
| `GET /loyalty/{customerId}` | `200 {customerId, points}` · `0` points for a customer it never heard of |
| malformed JSON | `400 MALFORMED_JSON`; an unexpected failure is `500 UNKNOWN_ERROR` with no internals |

Every failure answers `{code, message}`: the code is stable, the message is in the language of `Accept-Language`
(`en` or `es`; English when the client asks for neither). `statusLabel` follows the language too (`Pending`,
`Pendiente`); `total` is in US dollars in every language (`$17.50`): the currency is a fact of the order.

## Every piece, and why it is there

The plugin creates a piece only when its trigger is true. Every piece the skills describe appears here once, where
its trigger holds — and the pieces that are absent are absent for a reason, which is part of the example.

| Piece | Where | Why it exists |
|---|---|---|
| Entity + domain error | `customers/domain`, `orders/domain` | `Customer` and `Order` enforce their own invariants |
| Shared kernel | `shared/` | the base domain error (`DomainError`), common to both modules and free of their policy |
| Domain events | `orders/domain/events` — `OrderPlaced`; `customers/domain/events` — `CustomerRegistered` | the entity records what happened (`pullEvents`); other modules react, and no use case knows who |
| Interactor, default flow | `customers/RegisterCustomer` | returns a response model; the controller maps it to HTTP |
| Input Port | `customers/application/ports/input` — `GetCustomer` | `orders` calls it: it is the module's public surface |
| Output Port + Presenter | `orders/PlaceOrder` | the answer formats money (`$17.50`) and a status label |
| Repository port + SQL gateway + persistence model | both modules | data access behind a port the use case owns |
| In-memory gateways | `infrastructure/gateways/in-memory` | the test composition root and the use case tests |
| Cross-module port + gateway | `orders` `CustomerLookup` → `customers` `GetCustomer` | the only legal crossing between modules |
| Outbox | `orders_outbox`, `customers_outbox`: each module's own table, written by its repository in the same transaction as the change, and read through the module's outbox gateway | never a change without its event, nor an event without its change; the use case publishes nothing |
| Published contracts | `orders.order-placed.v1`, `customers.customer-registered.v1` in each module's `application/ports/published` | what a module announces: plain, versioned data (ids only, no personal data), the second public surface of a module; the repositories map domain events to them |
| Subscribers | `loyalty/infrastructure/subscribers` | the second legal crossing: loyalty reacts to both contracts by calling its own use cases, idempotently (one award per order, one welcome per customer) |
| Outbox relay + event bus + audit log | `platform/events`, wired in the composition root | after every commit and on a timer, the relay publishes the outboxes on the in-process bus, in order; a failed delivery is retried, and given up and reported after 10 attempts; the audit log subscribes to every event |
| Migrations | `infrastructure/gateways/migrations` per module | each module owns its tables |
| Controllers, HTTP request DTO | `infrastructure/controllers` | delivery input → use case request |
| Platform | `platform/db`, `platform/web`, `platform/events`, `platform/i18n` | the connection, the migration runner, the web framework, the relay and the bus, the translator |
| Composition roots | production (SQLite) and test (in-memory) | the same HTTP scenarios run against both |
| Error reasons | `InvalidOrderError` / `InvalidCustomerError` carry a `reason` (`NO_LINES`, `INVALID_EMAIL`, …) | the outer layers map a code to a status and a text; the error's message is for logs |
| Translator + locale negotiation | `platform/i18n/` and `platform/web/` locale | finding a text, falling back to English, filling `{parameters}`; reading `Accept-Language` is an HTTP detail |
| Catalogs | beside the adapter that writes the text: `customers` controllers, `orders` presenter, `platform/web` | each module owns its texts; a test in `main/` proves every catalog has every locale |
| Configuration | `main/config` (Go: `bootstrap/settings.go`) | `DB_PATH` and `PORT` are read only by the entry point and validated once; a bad `PORT` stops the process at startup |
| Image and local run | `Dockerfile` (stage `api`), `.dockerignore`, `compose.yaml` at each example's root | delivery is a detail, outside the code; one stage per entry point, no configuration in the image, data in a `/data` volume, non-root; CI builds each image and calls it (`scripts/smoke-image.sh`) |

Absent on purpose:

- **Domain service** (`domain/services`): no rule of this domain spans two entities without belonging to one of them.
  Inventing one would teach the opposite of the rule.
- **Input Port for `RegisterCustomer` and `PlaceOrder`**: only a controller of their own module calls them.
- **Presenter for the customers use cases**: their answers need no formatting.
- **A `migrate` entry point**: one replica on SQLite migrates at startup; a separate migration step pays off only with
  several replicas.
- **A `worker` entry point for the outbox relay**: the bus is in process, so the relay must run where the subscribers
  are (the api); a worker pays off only with an external broker. The `deploy` skill shows both.

## Guards a happy-path test would miss

All three versions keep these tests:

- a second customer with an existing email is a `409`, and the first customer survives (an upsert by id, never
  `INSERT OR REPLACE`), against the SQL and the in-memory repository alike;
- a presenter is never shared between requests (a deterministic test on the factory);
- an unexpected failure never reaches the client with its internals;
- no `OrderPlaced` is published for an order that was not placed, so it earns no points;
- an order or a customer is never stored without its event: when the outbox cannot be written, nothing is;
- an order whose event arrives twice earns its points once, and a customer is welcomed once;
- a failing subscriber (loyalty down) never fails the order: it is placed, the event stays in the outbox, and a later
  drain delivers it; after 10 failed attempts it is given up and reported;
- a bad `PORT` (`abc`, `0`, `65536`, `1e3`) stops the process at startup, with an error that names the setting;
- every failure is answered in the language the client asked for (`es-AR` → Spanish), and in English when it asked
  for one the app does not speak.
