# Example (TypeScript): orders + customers

The TypeScript version of the plugin's reference example. The same application, with the same pieces and the same tests, exists in [Python](../python) and [Go](../go); [the overview](../README.md) lists every piece and why it is there.

A small, runnable project that shows what the plugin produces. It was built by applying the plugin's skills
(`init`, `entity`, `usecase`, `gateway`, `controller`, `presenter`, `main`, `test`) and then hardened: every
guard test in it was proven with a *mutation check* (the code was broken on purpose and the test failed).

Express 5 · SQLite (`node:sqlite`, built in) · TypeScript · Vitest · ESLint with `eslint-plugin-boundaries`.

```bash
cd examples/typescript
npm ci
npm run typecheck && npm run lint   # tsc + architecture rules enforced as lint errors
npm test                            # 60 tests (36 unit tests need no DB and no port)
npm start                           # http://localhost:3000  (PORT and DB_PATH are optional)
```

In a container (the `Dockerfile`, `.dockerignore` and `compose.yaml` at this folder's root; see the `deploy` skill):

```bash
docker compose up --build                           # http://localhost:3000, data in the shop-data volume
docker build --target api -t shop-api .             # or the image alone: one stage per entry point
docker run --rm -p 3000:3000 -e DB_PATH=/data/shop.db -v shop-data:/data shop-api
```

Requires Node 22.13+ (`node:sqlite` without a flag).

## Try it

```bash
curl -X POST localhost:3000/customers -H 'content-type: application/json' \
     -d '{"name":"Ada Lovelace","email":"ada@example.com"}'
# {"customerId":"…"}

curl -X POST localhost:3000/orders -H 'content-type: application/json' \
     -d '{"customerId":"<id>","items":[{"productId":"book","quantity":3,"unitPriceCents":1299}]}'
# {"orderId":"…","statusLabel":"Pending","total":"$38.97"}   ← formatted by the Presenter
```

| Request | Answer |
|---|---|
| `POST /customers` | `201 {customerId}` · `400` invalid · `409` email already registered |
| `GET /customers/:id` | `200` · `404` |
| `POST /orders` | `201` view model · `404 CUSTOMER_NOT_FOUND` · `400 INVALID_ORDER` · `500` unexpected (logged, no internals) |
| `GET /loyalty/:customerId` | `200 {customerId, points}` |
| malformed JSON | `400`; unexpected failures are `500` with no internals |

## Structure

```
src/
├── modules/
│   ├── customers/
│   │   ├── domain/            customer.ts, errors/invalid-customer-error.ts, events/customer-registered.ts
│   │   ├── application/
│   │   │   ├── ports/input/   get-customer.ts        ← public surface: orders calls it
│   │   │   ├── ports/published/ customer-registered-v1.ts ← public surface: loyalty subscribes to it
│   │   │   ├── ports/output/  customer-repository.ts
│   │   │   ├── errors/        email-already-registered-error.ts
│   │   │   └── interactors/   get-customer.ts, register-customer.ts
│   │   └── infrastructure/
│   │       ├── controllers/   register-customer-controller.ts, get-customer-controller.ts, register-customer-http-request.ts
│   │       └── gateways/      sql-customer-repository.ts, sql-customer-outbox.ts, published-customer-events.ts,
│   │                          customer-persistence-model.ts, in-memory/, migrations/
│   └── orders/
│       ├── domain/            order.ts, errors/invalid-order-error.ts, events/order-placed.ts
│       ├── application/
│       │   ├── ports/published/ order-placed-v1.ts     ← public surface: loyalty subscribes to it
│       │   ├── ports/output/  order-repository.ts, customer-lookup.ts, place-order-output.ts
│       │   ├── errors/        customer-not-found-error.ts
│       │   └── interactors/   place-order.ts
│       └── infrastructure/
│           ├── controllers/   place-order-controller.ts, place-order-http-request.ts
│           ├── presenters/    place-order-presenter.ts, place-order-view-model.ts
│           └── gateways/      sql-order-repository.ts, order-persistence-model.ts, customer-lookup-gateway.ts,
│                              sql-order-outbox.ts, published-order-events.ts, in-memory/, migrations/
│   └── loyalty/
│       ├── domain/            points-award.ts, errors/invalid-points-award-error.ts
│       ├── application/       interactors/{award-points,award-welcome-bonus,get-points}.ts · ports/output/award-repository.ts
│       └── infrastructure/
│           ├── subscribers/   order-placed-subscriber.ts, customer-registered-subscriber.ts ← import the published contracts
│           ├── controllers/   get-points-controller.ts
│           └── gateways/      sql-award-repository.ts, in-memory/, migrations/
├── shared/                    domain-error.ts   ← base of every module's domain error
├── platform/                  db/{connection,migrate}.ts · events/{outbox-relay,in-process-bus}.ts · i18n/translator.ts · web/{app,routes,place-order-route,locale,messages}.ts
└── main/                      index.ts (createApp) · server.ts (listen) · config.ts (loadConfig) · locales.ts · compose/{customers,orders,loyalty}.ts · index.test.ts
tests/<module>/unit/ (mirrors the module) · tests/<module>/integration/ (flat, gateways) · tests/shared/ · tests/e2e/
```

## What it demonstrates

| Idea | Where to look |
|---|---|
| **Dependency Rule** (`infrastructure → application → domain`) | `eslint.config.js` turns it into lint errors; `/clean-architecture:check` agrees |
| **Module Rule** — `orders` never imports `customers`' domain or infrastructure | `orders/application/ports/output/customer-lookup.ts` (port owned by `orders`) → `orders/infrastructure/gateways/customer-lookup-gateway.ts` → `customers/application/ports/input/get-customer.ts` |
| **Optional pieces are optional** | `RegisterCustomer` has no Input Port and no Presenter; `GetCustomer` has an Input Port because another module calls it; `PlaceOrder` has an Output Port + Presenter because it formats money and status |
| **Humble Object** | `place-order-presenter.ts` holds the logic and is tested without HTTP; `platform/web/place-order-route.ts` only reads it and sends |
| **Infrastructure is injected** | gateways take the DB connection in their constructor and never import `platform/`; `src/main/` is the only place that instantiates concrete classes |
| **Typed errors** | `domain/errors/` (entity rules) and `application/errors/` (use case failures) are mapped by `instanceof` in controllers/presenters, never by message text |
| **Domain events** | `Order.create` records `OrderPlaced` and `Customer.create` records `CustomerRegistered`; `pullEvents()` hands them to the repository once. The use cases publish nothing |
| **Events between modules, at least once** | `sql-order-repository.ts` stores the order and its event (mapped by `published-order-events.ts` to `order-placed-v1.ts`) in `orders_outbox`, in one transaction; `platform/events/outbox-relay.ts` reads each module's outbox (`sql-order-outbox.ts`, `sql-customer-outbox.ts`) and publishes on the bus after every commit and on `server.ts`'s timer, retrying failures and giving up after 10 attempts. `loyalty`'s subscribers react idempotently; `main/index.ts` wires the subscriptions and the audit log. Neither `orders` nor `customers` imports `loyalty` |
| **Shared kernel** | `shared/domain-error.ts`: the base of `InvalidOrderError` and `InvalidCustomerError`; it imports nothing and holds no module's policy |
| **Translations outside business code** | errors carry a `reason`, never a text for users; `customer-messages.ts` and `place-order-messages.ts` hold each module's texts; `platform/web/locale.ts` negotiates `Accept-Language`; `main/` builds the translators (`platform/i18n/translator.ts`) and lists the locales (`main/locales.ts`) |
| **Configuration in one place** | `server.ts` is the only line that reads `process.env`; `main/config.ts` validates it once (`loadConfig`, tested in `tests/main/`), and each piece receives only the values it uses |
| **Composition per module** | `main/compose/<module>.ts`; modules are tied together only through input ports |
| **One composition root for production, one for tests** | `main/index.ts` (SQLite) and `main/index.test.ts` (in-memory); the same HTTP scenarios run against both |

## Guards that a happy-path test would miss

- **Duplicate email does not destroy data** — an early version used `INSERT OR REPLACE`, which silently deleted the *other* customer. Now: upsert by id, a unique-constraint violation becomes `EmailAlreadyRegisteredError` (409), and a test proves the first customer survives (`tests/customers/integration/…/sql-customer-repository.test.ts`, `tests/e2e/place-order.test.ts`).
- **A presenter is never shared between requests** — guarded by a deterministic test on the factory (`tests/e2e/presenter-isolation.test.ts`). A concurrency test over this synchronous stack cannot detect sharing; it passed with the bug.
- **No leaked internals** — an unexpected failure reaches the client as `Unexpected error`, never the driver message.
- **No event is lost, none is announced for nothing** — when the outbox cannot be written the order is not stored either (`tests/orders/integration/sql-order-repository.test.ts`); with loyalty down the order is still placed, and a later drain delivers its event; after 10 failed attempts the event is given up and reported (`tests/e2e/place-order.test.ts`, `tests/platform/outbox-relay.test.ts`).

## Out of scope

No authentication, no update/cancel use cases, no pagination, and the database is in memory unless `DB_PATH` is set. No domain service: no rule of this domain spans two entities (see [the overview](../README.md)).
