---
name: event
description: "This skill should be used when the user asks to \"publish an event\", \"react to another module's event\", \"add an integration event\", \"subscribe a module to another module\", \"decouple two modules with events\", \"add a domain event\", or wants one module to react to something that happened in another without calling it (Clean Architecture Chapters 14 and 27)."
argument-hint: "<module>/<EventName> [subscriber module]"
---
You are a Clean Architecture expert following Robert C. Martin's book *Clean Architecture: A Craftsman's Guide to Software Structure and Design*.

The user wants one module to **announce** something that happened, and other modules to **react** to it, without the publisher knowing them.

The argument is `<module>/<EventName>` (e.g., `orders/OrderPlaced`): the module that publishes and the event. An optional second argument names the module that subscribes (e.g., `loyalty`).

## Call or event?

Modules meet in two ways, both through the other module's public surface in `application/ports/`:

| | A **call** | An **event** |
|---|---|---|
| Who depends on whom | the caller on the callee | the subscriber on the publisher |
| Folder of the public surface | `B/application/ports/input/` | `A/application/ports/published/` |
| Who imports it | `A/infrastructure/gateways/` | `B/infrastructure/subscribers/` |
| The caller or publisher waits for an answer | yes | no: it announces a fact and goes on |
| Use when | A needs something from B to finish (does the customer exist?) | B must react to what A did, and A does not care who reacts (award points for a placed order) |

If A needs an answer to complete its use case, it is a call (see the `boundary` and `gateway` skills). If A only announces a fact, it is an event. Both are dependencies: `ca_cycles` counts a subscription like an import, so a module may not subscribe to a module that calls it (the cycle is reported).

## Domain event and integration event

- The **domain event** (`A/domain/events/`) is internal: A's vocabulary, may use A's types. The **entity records it** when the thing happens (`Order.create` records `OrderPlaced`), and hands it over once (`pullEvents()`); rebuilding an entity from the database records nothing. No use case publishes, so none can forget to, or publish for a change that was not stored.
- The **integration event** (`A/application/ports/published/`) is the **published contract**: plain, versioned data (ids, numbers, strings), named `<module>.<event>.v<N>` (`orders.order-placed.v1`). It imports nothing but `shared/`: a subscriber depends on this file only, never on A's domain. `ca_scan` reports a contract that imports anything else (`published-contract`). Prefer ids to personal data (a name, an email): an event is copied to every subscriber and kept in an outbox; a subscriber that needs more asks A through its input port.
- A pure mapper in `A/infrastructure/gateways/` turns the domain event into the contract.
- A change that breaks a subscriber (a field removed or renamed) is a **new version** (`v2`), published beside `v1` until every subscriber moved.

## Delivery: the outbox (at least once)

An event published after the change is committed is lost if the process stops in between, or if a subscriber fails. The **transactional outbox** removes both gaps:

1. **A's repository stores the change and its events in one transaction.** `save(order)` writes the order and one row per recorded event in **A's own outbox table** (`orders_outbox`: id, type, payload as JSON, attempts, last error, published and given-up times). The table belongs to A, created by A's migrations, like any other: no shared outbox in `platform/` (`table-ownership`). The port says so: `save` stores the entity *and* its events, both or neither.
2. **A relay publishes the outbox.** A driver in `platform/events/` reads every outbox `main/` hands it, in order, publishes each event on the bus and marks it published. A's outbox gateway (`pending`, `markPublished`, `markFailed`) has the shape the relay reads **without importing it**: a module never imports `platform/`.
3. **A failed delivery is retried.** The bus delivers to every subscriber and reports the ones that failed; the relay keeps the row (one more attempt, the error kept) and tries again on the next drain, holding back the later events of the same outbox so order is kept. After a maximum of attempts (10 in the examples) the event is **given up and reported**: it needs a person, not another retry.
4. **When it runs.** The repository receives an `afterCommit` function from `main/` (the relay's drain) and calls it after the commit, so events usually go out at once; the entry point also drains on a timer, for the retries and for what was stored before a restart. A drain never fails the use case.

At least once means **a subscriber may see an event twice**: subscribers are idempotent (see Step 4). Replacing the in-process bus by a broker changes no module: the relay publishes to the broker instead.

## Your Task

### Step 1: The domain event (publisher)
In `A/domain/events/`, the event in A's vocabulary. The entity records it in the factory or method where it happens and exposes `pullEvents()`; `reconstitute` records nothing. Only for what really happened: an order that fails its invariants is never created, so it records nothing.

### Step 2: The published contract (publisher)
In `A/application/ports/published/`, one file per event and version: its type name and its plain fields. No import of A's domain, interactors or infrastructure.

### Step 3: The outbox (publisher)
- A migration in A's `gateways/migrations/` creates `<a>_outbox`.
- A's repository, in the transaction that stores the entity, maps each pulled event (the pure mapper) and inserts it; after the commit it calls the injected `afterCommit`. The in-memory repository does the same with an in-memory outbox, so the test composition root behaves like production.
- A's outbox gateway reads the rows still to publish, oldest first, and records `published` or `failed` (with the error, and whether it was given up).
- The use case only calls `save`: it has no events port.

### Step 4: The subscriber (each subscribing module)
In `B/infrastructure/subscribers/`, a driving adapter, like a controller: it receives A's contract and calls an interactor **of B**, with B's own request. B's use case never sees A's contract, so it can be called by the event, a command line or a backfill alike. B keeps its own copy of the data it needs, in its own tables, and refers to A's entities by id, without a foreign key.

Make the handling **idempotent**: an event will arrive twice (a retry). Store what was processed by the event's natural key (one award per order, one welcome per customer: a primary key on the source) and ignore a second delivery.

### Step 5: The relay, the bus and the wiring (main)
- `platform/events/`: the bus (`subscribe(type, handler)`, `subscribeAll(handler)` for an audit log or a tracer, `publish(event)` that reports failed subscribers) and the relay (`drain()`, a maximum of attempts, an error callback).
- The composition root creates both, passes the relay's drain to every repository as `afterCommit`, gives the relay each module's outbox gateway, and subscribes B's subscribers. The entry point drains on a timer. Nothing else knows the bus or the relay.

**Before writing code, read the reference for the project's language.** Each one has `orders` and `customers` publishing through their outboxes and `loyalty` reacting to both: the entity event, the contract, the repository and the outbox gateway, the subscriber, the relay and the bus, the wiring and the tests:

- [TypeScript / JavaScript](references/typescript.md)
- [Python](references/python.md)
- [Go](references/go.md)

The complete, tested application is in `examples/<language>` of the plugin.

### Step 6: Tests
- The entity: it records the event when created, hands it over once, and records nothing when rebuilt.
- The mapper: one domain event in, the contract out.
- A's repository, against a real database: the entity and its event are stored together; when the outbox cannot be written, the entity is not stored either.
- The subscriber: the contract in, B's request out (the use case replaced).
- B's use case: the effect, and a second delivery of the same event changing nothing.
- The relay: publishes in order and once; a failure is retried and holds back the later events; given up after the maximum, and reported.
- End to end, on both composition roots: the effect seen through B's API after A's use case ran; nothing for a use case that failed; with B down, A's use case still succeeds and a later drain delivers.

## Validation Checklist

- [ ] The contract lives in `A/application/ports/published/`, is plain and versioned, and imports nothing but `shared/` (`published-contract` is clean).
- [ ] Only `B/infrastructure/` imports A's contract; B's domain and application never see it.
- [ ] A never imports B, and B does not call A while A calls B (`ca_cycles` is clean).
- [ ] The entity records the event; the use case publishes nothing.
- [ ] The repository stores the entity and its events in one transaction, in A's own outbox table (`table-ownership` is clean).
- [ ] The relay and the bus live in `platform/events/` and are wired only in the composition root; the modules' outbox gateways do not import them.
- [ ] Failed deliveries are retried, in order, and given up and reported after a maximum.
- [ ] The subscriber calls B's own use case, idempotently by the event's natural key; B keeps its own copy of the data, without a foreign key to A's tables.

## Output
1. The files created, by module and layer.
2. The edge added between the modules (B → A's contract), and the cycle check.
3. The delivery guarantee (at least once), the maximum of attempts, and how a given-up event is reported.

## Related skills

How this skill fits with the others. Before: what should exist first. After: what usually comes next.

**Before**

- `/clean-architecture:boundary` — call or event: decide first
- `/clean-architecture:entity` — the entity that records the domain event
- `/clean-architecture:gateway` — the repository that writes the outbox
- `/clean-architecture:usecase` — the use case whose save stores the event
- `/clean-architecture:migrate` — phase 7, when a call only announced a fact

**After**

- `/clean-architecture:main` — the relay, the bus and the subscriptions
- `/clean-architecture:test` — the entity, the outbox, the relay and the subscriber
- `/clean-architecture:deploy` — where the relay runs: the api, or a worker with an external broker
- `/clean-architecture:check` — `published-contract`, `cross-module`, `table-ownership` and cycles
- `/clean-architecture:diagram` — draw the event flow (diagram 7)
