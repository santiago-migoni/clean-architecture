# Event — TypeScript / JavaScript

The complete, tested version of this code is [`examples/typescript`](../../../examples/typescript): the same application in every language.

Files: the domain event in `src/modules/<a>/domain/events/`, the contract in `src/modules/<a>/application/ports/published/<event>-v<n>.ts`, the mapper, the outbox migration and the outbox gateway in `src/modules/<a>/infrastructure/gateways/`, the subscriber in `src/modules/<b>/infrastructure/subscribers/<event>-subscriber.ts`, the relay and the bus in `src/platform/events/`. Here `orders` (and `customers`, the same way) publish through their outboxes and `loyalty` reacts.

## The domain event, recorded by the entity (orders)

```typescript
// src/modules/orders/domain/events/order-placed.ts
// A DOMAIN EVENT: something the business cares about happened. Plain, immutable data in orders' vocabulary.
// Order.create records it; the repository stores it in orders' outbox in the same transaction as the order, and
// the infrastructure maps it to the published contract (ports/published). Nobody in orders knows who listens.
import type { Order } from '../order';

export interface OrderPlaced {
  readonly type: 'OrderPlaced';
  readonly orderId: string;
  readonly customerId: string;
  readonly totalCents: number;
}

export const orderPlaced = (order: Order): OrderPlaced => ({
  type: 'OrderPlaced',
  orderId: order.id,
  customerId: order.customerId,
  totalCents: order.totalCents,
});
```

```typescript
// src/modules/orders/domain/order.ts (excerpt: how the entity records its event)
import { orderPlaced, type OrderPlaced } from './events/order-placed';

export class Order {
  // Domain events recorded by this instance and not yet handed to the repository, which stores them in the same
  // transaction as the order (the outbox): an order is never saved without its events, nor an event without its order.
  private readonly events: OrderPlaced[] = [];

  private constructor(private readonly props: OrderProps) {
    this.validate();
  }

  static create(props: Omit<OrderProps, 'status'>): Order {
    const order = new Order({ ...props, status: 'PENDING' });
    order.events.push(orderPlaced(order));
    return order;
  }

  // Rebuild from persistence: nothing happened, so nothing is recorded.
  static reconstitute(props: OrderProps): Order {
    return new Order(props);
  }

  /** The events recorded since the last call, oldest first; they are handed over once. */
  pullEvents(): OrderPlaced[] {
    return this.events.splice(0);
  }

  // ... getters, rules and validate() as in the example
}
```

## The published contract (orders)

```typescript
// src/modules/orders/application/ports/published/order-placed-v1.ts
// A PUBLISHED CONTRACT (integration event): what `orders` announces to other modules. Part of the module's public
// surface, like application/ports/input. Plain, versioned data: it imports nothing, so a subscriber depends on this
// file only, never on orders' domain. A change that breaks a subscriber is a new version (v2), published beside v1.
export const ORDER_PLACED_V1 = 'orders.order-placed.v1';

export interface OrderPlacedV1 {
  readonly type: typeof ORDER_PLACED_V1;
  readonly orderId: string;
  readonly customerId: string;
  readonly totalCents: number;
}
```

The mapper, pure, used by the SQL and the in-memory repository alike:

```typescript
// Layer: infrastructure. Maps orders' domain events (its own vocabulary) to its published contracts (what other
// modules may rely on). Pure: the repositories call it when they write the outbox, so the SQL and the in-memory
// gateways publish exactly the same thing.
import { ORDER_PLACED_V1, type OrderPlacedV1 } from '../../application/ports/published/order-placed-v1';
import type { OrderPlaced } from '../../domain/events/order-placed';

export const toPublished = (event: OrderPlaced): OrderPlacedV1 => ({
  type: ORDER_PLACED_V1,
  orderId: event.orderId,
  customerId: event.customerId,
  totalCents: event.totalCents,
});
```

## The outbox (orders)

The table belongs to `orders`, created by its own migration:

```sql
-- Owned by the `orders` module: its OUTBOX. The repository writes one row per domain event in the same transaction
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

The repository stores the order and its events in one transaction, then calls `afterCommit` (the relay's drain, injected by `main/`):

```typescript
// src/modules/orders/infrastructure/gateways/sql-order-repository.ts (excerpt: save)
import type { DatabaseSync } from 'node:sqlite';
import { IOrderRepository } from '../../application/ports/output/order-repository';
import { Order } from '../../domain/order';
import { toPersistence } from './order-persistence-model';
import { toPublished } from './published-order-events';

export class SqlOrderRepository implements IOrderRepository {
  /**
   * afterCommit runs once the order and its events are stored: main/ passes the relay's drain, so the events are
   * published right away; if that fails, they wait in the outbox for the next drain. It never fails the save.
   */
  constructor(
    private readonly db: DatabaseSync,
    private readonly afterCommit: () => Promise<void> = async () => {},
  ) {}

  async save(order: Order): Promise<void> {
    const { order: row, lines } = toPersistence(order);
    const events = order.pullEvents();
    this.db.exec('BEGIN');
    try {
      this.db.prepare('INSERT INTO orders (id, customer_id, status) VALUES (?, ?, ?) ON CONFLICT(id) DO UPDATE SET customer_id = excluded.customer_id, status = excluded.status').run(row.id, row.customer_id, row.status);
      this.db.prepare('DELETE FROM order_lines WHERE order_id = ?').run(row.id);
      const insert = this.db.prepare('INSERT INTO order_lines (order_id, position, product_id, quantity, unit_price_cents) VALUES (?, ?, ?, ?, ?)');
      for (const l of lines) insert.run(l.order_id, l.position, l.product_id, l.quantity, l.unit_price_cents);
      // The OUTBOX: the events are stored in the same transaction as the order, so both happen or neither does.
      const outbox = this.db.prepare('INSERT INTO orders_outbox (type, payload) VALUES (?, ?)');
      for (const event of events.map(toPublished)) outbox.run(event.type, JSON.stringify(event));
      this.db.exec('COMMIT');
    } catch (e) {
      this.db.exec('ROLLBACK');
      throw e;
    }
    if (events.length > 0) await this.afterCommit();
  }
}
```

The outbox gateway the relay reads. It has the relay's shape without importing it:

```typescript
// Layer: infrastructure. Orders' outbox, read by the relay that main/ wires (platform/events/outbox-relay). It has the
// shape the relay expects without importing it: a module never imports platform/. The rows are written by
// SqlOrderRepository, inside its transaction; this class only reads them and records what happened to each.
import type { DatabaseSync } from 'node:sqlite';

export interface OrderOutboxRecord {
  readonly id: number;
  readonly event: { readonly type: string };
  readonly attempts: number;
}

interface Row { id: number; payload: string; attempts: number }

export class SqlOrderOutbox {
  constructor(private readonly db: DatabaseSync) {}

  /** The rows still to publish, oldest first. */
  async pending(limit: number): Promise<OrderOutboxRecord[]> {
    const rows = this.db
      .prepare('SELECT id, payload, attempts FROM orders_outbox WHERE published_at IS NULL AND failed_at IS NULL ORDER BY id LIMIT ?')
      .all(limit) as unknown as Row[];
    return rows.map((r) => ({ id: Number(r.id), event: JSON.parse(r.payload), attempts: Number(r.attempts) }));
  }

  async markPublished(id: number): Promise<void> {
    this.db.prepare("UPDATE orders_outbox SET published_at = datetime('now') WHERE id = ?").run(id);
  }

  /** One more failed attempt; with giveUp the row leaves the queue for good (and keeps its error). */
  async markFailed(id: number, error: string, giveUp: boolean): Promise<void> {
    this.db
      .prepare("UPDATE orders_outbox SET attempts = attempts + 1, last_error = ?, failed_at = CASE WHEN ? THEN datetime('now') END WHERE id = ?")
      .run(error, giveUp ? 1 : 0, id);
  }
}
```

## The subscribers (loyalty)

```typescript
// src/modules/loyalty/infrastructure/subscribers/order-placed-subscriber.ts
// Layer: infrastructure — a driving adapter, like a controller: it turns orders' integration event into loyalty's
// own request. Importing orders' PUBLISHED CONTRACT is the second legal crossing between modules (the first is a
// call to another module's ports/input); orders never knows that loyalty exists.
import type { OrderPlacedV1 } from '../../../orders/application/ports/published/order-placed-v1';
import type { AwardPointsInteractor } from '../../application/interactors/award-points';

export class OrderPlacedSubscriber {
  constructor(private readonly awardPoints: AwardPointsInteractor) {}

  async handle(event: OrderPlacedV1): Promise<void> {
    await this.awardPoints.execute({ orderId: event.orderId, customerId: event.customerId, totalCents: event.totalCents });
  }
}
```

```typescript
// src/modules/loyalty/infrastructure/subscribers/customer-registered-subscriber.ts
// Layer: infrastructure — a driving adapter for customers' published event, like OrderPlacedSubscriber for orders'.
// customers never knows that loyalty exists.
import type { CustomerRegisteredV1 } from '../../../customers/application/ports/published/customer-registered-v1';
import type { AwardWelcomeBonusInteractor } from '../../application/interactors/award-welcome-bonus';

export class CustomerRegisteredSubscriber {
  constructor(private readonly awardWelcomeBonus: AwardWelcomeBonusInteractor) {}

  async handle(event: CustomerRegisteredV1): Promise<void> {
    await this.awardWelcomeBonus.execute({ customerId: event.customerId });
  }
}
```

The use case is loyalty's own, idempotent by the source of the award (the table's primary key is `(source, source_id)`):

```typescript
// Layer: application. Awards the welcome bonus of a new customer, once. Like AwardPoints, it knows nothing of how
// it is called: the subscriber in infrastructure translates customers' event into this request.
import { PointsAward } from '../../domain/points-award';
import type { IAwardRepository } from '../ports/output/award-repository';

export interface AwardWelcomeBonusRequest {
  customerId: string;
}

export interface AwardWelcomeBonusResponse {
  awarded: boolean; // false when this customer had already been welcomed
  points: number;
}

export class AwardWelcomeBonusInteractor {
  constructor(private readonly awards: IAwardRepository) {}

  async execute(request: AwardWelcomeBonusRequest): Promise<AwardWelcomeBonusResponse> {
    const award = PointsAward.welcome(request.customerId);
    const awarded = await this.awards.add(award); // idempotent: one welcome per customer
    return { awarded, points: award.points };
  }
}
```

```typescript
import type { DatabaseSync } from 'node:sqlite';
import type { IAwardRepository } from '../../application/ports/output/award-repository';
import type { PointsAward } from '../../domain/points-award';

export class SqlAwardRepository implements IAwardRepository {
  constructor(private readonly db: DatabaseSync) {}

  async add(award: PointsAward): Promise<boolean> {
    // ON CONFLICT DO NOTHING: a second award for the same source is ignored, never added and never replaced.
    const result = this.db
      .prepare('INSERT INTO loyalty_awards (source, source_id, customer_id, points) VALUES (?, ?, ?, ?) ON CONFLICT(source, source_id) DO NOTHING')
      .run(award.source, award.sourceId, award.customerId, award.points);
    return Number(result.changes) === 1;
  }

  async pointsOf(customerId: string): Promise<number> {
    const row = this.db.prepare('SELECT COALESCE(SUM(points), 0) AS points FROM loyalty_awards WHERE customer_id = ?').get(customerId) as unknown as { points: number };
    return Number(row.points);
  }
}
```

## The relay and the bus (platform/events)

```typescript
// src/platform/events/outbox-relay.ts — publishes what the modules wrote to their outboxes.
//
// Each module stores its events in its own outbox table, in the same transaction as the change (a module owns its
// tables). The relay reads every outbox main/ hands it, publishes each event and records the result:
//   - published → the row leaves the queue;
//   - a subscriber failed → the row stays, with one more attempt, and the next drain tries again (at least once);
//   - maxAttempts reached → the row is given up and reported: it needs a person, not another retry.
// Order is kept per outbox: a failing event holds back the later events of its module until it is published or
// given up. main/ calls drain after every commit (afterCommit) and on a timer, for the retries.
//
// The stores are the modules' own classes. They have this shape without importing it: a module never imports
// platform/.
import type { IntegrationEvent } from './in-process-bus';

export interface OutboxRecord {
  readonly id: number;
  readonly event: IntegrationEvent;
  readonly attempts: number;
}

export interface OutboxStore {
  pending(limit: number): Promise<readonly OutboxRecord[]>;
  markPublished(id: number): Promise<void>;
  markFailed(id: number, error: string, giveUp: boolean): Promise<void>;
}

export interface OutboxRelayOptions {
  readonly maxAttempts: number;
  /** Every failed attempt (gaveUp: it will not be retried), and an outbox that could not be read (event null). */
  readonly onError: (error: unknown, event: IntegrationEvent | null, gaveUp: boolean) => void;
  readonly batchSize?: number;
}

export class OutboxRelay {
  private draining = false;
  private again = false;

  constructor(
    private readonly stores: readonly OutboxStore[],
    private readonly publish: (event: IntegrationEvent) => Promise<void>,
    private readonly options: OutboxRelayOptions,
  ) {}

  /**
   * Publishes every pending event. Never throws. A drain asked for while one runs (a subscriber whose own save
   * commits) is not run inside it, which would deliver the same rows twice: the running drain goes round again.
   */
  readonly drain = async (): Promise<void> => {
    if (this.draining) {
      this.again = true;
      return;
    }
    this.draining = true;
    try {
      do {
        this.again = false;
        for (const store of this.stores) {
          try {
            await this.drainStore(store);
          } catch (error) {
            this.options.onError(error, null, false); // the outbox itself failed (its database): next drain
          }
        }
      } while (this.again);
    } finally {
      this.draining = false;
    }
  };

  private async drainStore(store: OutboxStore): Promise<void> {
    for (;;) {
      const batch = await store.pending(this.options.batchSize ?? 100);
      if (batch.length === 0) return;
      for (const record of batch) {
        try {
          await this.publish(record.event);
          await store.markPublished(record.id);
        } catch (error) {
          const giveUp = record.attempts + 1 >= this.options.maxAttempts;
          await store.markFailed(record.id, error instanceof Error ? error.message : String(error), giveUp);
          this.options.onError(error, record.event, giveUp);
          if (!giveUp) return; // keep the order: the later events of this outbox wait for the next drain
        }
      }
    }
  }
}
```

```typescript
// src/platform/events/in-process-bus.ts — delivers integration events to the subscribers main/ registered, in the
// same process. A driver, like the database: replacing it with a broker changes no module.
//
// It is fed by the outbox relay (outbox-relay.ts), never by a use case. It delivers to every subscriber, in order,
// and then reports the ones that failed, so the relay keeps the event and tries again later (at least once). A
// subscriber may therefore see an event twice: subscribers are idempotent.

export interface IntegrationEvent {
  readonly type: string;
}

type Handler<E extends IntegrationEvent> = (event: E) => Promise<void> | void;

export class InProcessBus {
  private readonly byType = new Map<string, Handler<IntegrationEvent>[]>();
  private readonly all: Handler<IntegrationEvent>[] = [];

  subscribe<E extends IntegrationEvent>(type: E['type'], handler: Handler<E>): void {
    this.byType.set(type, [...(this.byType.get(type) ?? []), handler as Handler<IntegrationEvent>]);
  }

  /** Every event, whatever its type: an audit log, a tracer. */
  subscribeAll(handler: Handler<IntegrationEvent>): void {
    this.all.push(handler);
  }

  /** Delivers to every subscriber; if any failed, throws an AggregateError with their errors once all have run. */
  readonly publish = async (event: IntegrationEvent): Promise<void> => {
    const errors: unknown[] = [];
    for (const handler of [...(this.byType.get(event.type) ?? []), ...this.all]) {
      try {
        await handler(event);
      } catch (error) {
        errors.push(error);
      }
    }
    if (errors.length > 0) throw new AggregateError(errors, `${errors.length} subscriber(s) failed on ${event.type}`);
  };
}
```

## The wiring (main)

```typescript
// src/main/index.ts (excerpt: the outboxes, the relay, the bus and the subscriptions)
import { randomUUID } from 'node:crypto';
import { createDbConnection } from '../platform/db/connection';
import { runMigrations } from '../platform/db/migrate';
import { InProcessBus, type IntegrationEvent } from '../platform/events/in-process-bus';
import { OutboxRelay } from '../platform/events/outbox-relay';
import { buildHttpApp } from '../platform/web/app';
import { composeCustomers, customersMigrations } from './compose/customers';
import { composeOrders, ordersMigrations } from './compose/orders';
import { composeLoyalty, loyaltyMigrations, sqlAwards } from './compose/loyalty';
import { ORDER_PLACED_V1, type OrderPlacedV1 } from '../modules/orders/application/ports/published/order-placed-v1';
import { CUSTOMER_REGISTERED_V1, type CustomerRegisteredV1 } from '../modules/customers/application/ports/published/customer-registered-v1';
import { LOCALES } from './locales';

/** After this many failed deliveries an event is given up and reported (it needs a person, not another retry). */
export const OUTBOX_MAX_ATTEMPTS = 10;
/** How often server.ts drains the outboxes again, for the events whose delivery failed. */
export const OUTBOX_RETRY_MS = 5_000;

type EventErrorLog = (error: unknown, event: IntegrationEvent | null, gaveUp: boolean) => void;

const logEventError: EventErrorLog = (error, event, gaveUp) =>
  console.error(`${gaveUp ? 'Gave up delivering' : 'Will retry'} ${event?.type ?? 'an outbox'}:`, error);

export function createApp(options: { dbPath?: string; auditLog?: (line: string) => void; onEventError?: EventErrorLog } = {}) {
  // 1. Infrastructure (platform)
  const db = createDbConnection(options.dbPath ?? ':memory:');
  runMigrations(db, [...customersMigrations, ...ordersMigrations, ...loyaltyMigrations]);
  const newId = () => randomUUID();
  const bus = new InProcessBus();
  // Each module stores its events in its own outbox, with its change; the relay publishes them on the bus after
  // every commit and retries the failed ones (server.ts drains on a timer). Built below, once the outboxes exist.
  let relay: OutboxRelay | undefined;
  const drain = async () => relay?.drain();

  // 2. Compose modules in dependency order. Two kinds of tie between modules: orders CALLS customers through its
  //    input port; loyalty REACTS to customers' and orders' published events, wired here as subscriptions.
  const defaultLocale = LOCALES[0];
  const customers = composeCustomers({ db, newId, afterCommit: drain, defaultLocale });
  const orders = composeOrders({ db, newId, getCustomer: customers.ports.getCustomer, afterCommit: drain, defaultLocale });
  const loyalty = composeLoyalty(sqlAwards(db));
  bus.subscribe<CustomerRegisteredV1>(CUSTOMER_REGISTERED_V1, (event) => loyalty.subscribers.customerRegistered.handle(event));
  bus.subscribe<OrderPlacedV1>(ORDER_PLACED_V1, (event) => loyalty.subscribers.orderPlaced.handle(event));
  const auditLog = options.auditLog ?? ((line: string) => console.log(`audit ${line}`));
  bus.subscribeAll((event) => auditLog(JSON.stringify(event))); // every integration event, whoever publishes it
  relay = new OutboxRelay([customers.outbox, orders.outbox], bus.publish, {
    maxAttempts: OUTBOX_MAX_ATTEMPTS,
    onError: options.onEventError ?? logEventError,
  });

  // 3. HTTP: routes of every module
  const app = buildHttpApp({ ...customers.routes, ...orders.routes, ...loyalty.routes }, LOCALES);
  return { app, db, drain };
}
```

The entry point drains on a timer, for the retries:

```typescript
// src/main/server.ts — the entry point: reads the configuration, creates the app, listens and keeps draining the
// outboxes (the retries of events whose delivery failed). Nothing else.
// The only line of the project that touches process.env.
import { loadConfig } from './config';
import { createApp, OUTBOX_RETRY_MS } from './index';

const config = loadConfig(process.env); // a wrong setting stops here, before anything starts
const { app, drain } = createApp({ dbPath: config.dbPath });
void drain(); // events stored before a restart are published now
setInterval(() => void drain(), OUTBOX_RETRY_MS).unref();
app.listen(config.port, () => console.log(`Server running on port ${config.port}`));
```

## Tests

The repository and the outbox, against a real database:

```typescript
import { describe, it, expect, beforeEach } from 'vitest';
import type { DatabaseSync } from 'node:sqlite';
import { createDbConnection } from '@/platform/db/connection';
import { runMigrations } from '@/platform/db/migrate';
import { ordersMigrations } from '@/main/compose/orders';
import { SqlOrderRepository } from '@/modules/orders/infrastructure/gateways/sql-order-repository';
import { SqlOrderOutbox } from '@/modules/orders/infrastructure/gateways/sql-order-outbox';
import { Order } from '@/modules/orders/domain/order';

const line = { productId: 'p1', quantity: 1, unitPriceCents: 100 };

describe('SqlOrderRepository and the outbox (real SQL, in-memory SQLite)', () => {
  let db: DatabaseSync;
  let repository: SqlOrderRepository;
  let commits: number;

  beforeEach(() => {
    db = createDbConnection();
    runMigrations(db, ordersMigrations);
    commits = 0;
    repository = new SqlOrderRepository(db, async () => { commits++; });
  });

  it('stores the order and its event in the outbox, in one transaction, then calls afterCommit once', async () => {
    await repository.save(Order.create({ id: 'o-1', customerId: 'c-1', lines: [line] }));
    expect(await new SqlOrderOutbox(db).pending(10)).toEqual([
      { id: 1, attempts: 0, event: { type: 'orders.order-placed.v1', orderId: 'o-1', customerId: 'c-1', totalCents: 100 } },
    ]);
    expect(commits).toBe(1);
  });

  it('stores nothing when the outbox cannot be written: never an order without its event', async () => {
    db.exec('DROP TABLE orders_outbox');
    await expect(repository.save(Order.create({ id: 'o-1', customerId: 'c-1', lines: [line] }))).rejects.toThrow(/orders_outbox/);
    expect(await repository.findById('o-1')).toBeNull();
    expect(commits).toBe(0);
  });
});
```

The relay:

```typescript
import { describe, it, expect } from 'vitest';
import { OutboxRelay } from '@/platform/events/outbox-relay';
import type { IntegrationEvent } from '@/platform/events/in-process-bus';
import { OrderInMemoryOutbox } from '@/modules/orders/infrastructure/gateways/in-memory/order-in-memory-outbox';

const event = (n: number) => ({ type: `test.event-${n}.v1` });

function setup(fail: (e: IntegrationEvent) => boolean = () => false, maxAttempts = 3) {
  const outbox = new OrderInMemoryOutbox(); // any module's outbox has the shape the relay reads
  const delivered: string[] = [];
  const errors: { type?: string; gaveUp: boolean }[] = [];
  const relay = new OutboxRelay([outbox], async (e) => {
    if (fail(e)) throw new Error('subscriber failed');
    delivered.push(e.type);
  }, { maxAttempts, onError: (_error, e, gaveUp) => errors.push({ type: e?.type, gaveUp }) });
  return { outbox, delivered, errors, relay };
}

describe('OutboxRelay', () => {
  it('publishes every pending event in order and marks it published', async () => {
    const { outbox, delivered, relay } = setup();
    [1, 2, 3].forEach((n) => outbox.append(event(n)));
    await relay.drain();
    await relay.drain(); // nothing is published twice
    expect(delivered).toEqual(['test.event-1.v1', 'test.event-2.v1', 'test.event-3.v1']);
    expect(outbox.rows.every((r) => r.published)).toBe(true);
  });

  it('keeps a failed event, holds back the later ones of its outbox, and delivers them all on a later drain', async () => {
    let down = true;
    const { outbox, delivered, errors, relay } = setup((e) => down && e.type === 'test.event-1.v1');
    [1, 2].forEach((n) => outbox.append(event(n)));
    await relay.drain();
    expect(delivered).toEqual([]);
    expect(errors).toEqual([{ type: 'test.event-1.v1', gaveUp: false }]);
    expect(outbox.rows[0]).toMatchObject({ attempts: 1, lastError: 'subscriber failed', published: false });

    down = false;
    await relay.drain();
    expect(delivered).toEqual(['test.event-1.v1', 'test.event-2.v1']);
  });

  it('gives an event up after maxAttempts, reports it, and goes on with the next one', async () => {
    const { outbox, delivered, errors, relay } = setup((e) => e.type === 'test.event-1.v1', 3);
    [1, 2].forEach((n) => outbox.append(event(n)));
    for (let i = 0; i < 5; i++) await relay.drain();
    expect(errors.map((e) => e.gaveUp)).toEqual([false, false, true]);
    expect(outbox.rows[0]).toMatchObject({ attempts: 3, failed: true, published: false });
    expect(delivered).toEqual(['test.event-2.v1']);
  });

  it('a drain asked for during a drain does not deliver the same event twice', async () => {
    const outbox = new OrderInMemoryOutbox();
    const delivered: string[] = [];
    let relay: OutboxRelay;
    relay = new OutboxRelay([outbox], async (e) => {
      delivered.push(e.type);
      if (e.type === 'test.event-1.v1') { outbox.append(event(2)); await relay.drain(); } // a subscriber that commits
    }, { maxAttempts: 3, onError: () => {} });
    outbox.append(event(1));
    await relay.drain();
    expect(delivered).toEqual(['test.event-1.v1', 'test.event-2.v1']);
  });
});
```

Loyalty's use cases, idempotent:

```typescript
import { describe, it, expect, beforeEach } from 'vitest';
import { AwardPointsInteractor } from '@/modules/loyalty/application/interactors/award-points';
import { GetPointsInteractor } from '@/modules/loyalty/application/interactors/get-points';
import { AwardWelcomeBonusInteractor } from '@/modules/loyalty/application/interactors/award-welcome-bonus';
import { AwardInMemoryRepository } from '@/modules/loyalty/infrastructure/gateways/in-memory/award-in-memory-repository';

describe('loyalty use cases (in-memory repository, no DB)', () => {
  let awards: AwardInMemoryRepository;
  beforeEach(() => { awards = new AwardInMemoryRepository(); });

  it('awards the points of an order and adds them up per customer', async () => {
    const award = new AwardPointsInteractor(awards);
    expect(await award.execute({ orderId: 'o-1', customerId: 'c-1', totalCents: 1750 })).toEqual({ awarded: true, points: 17 });
    await award.execute({ orderId: 'o-2', customerId: 'c-1', totalCents: 500 });
    await award.execute({ orderId: 'o-3', customerId: 'c-2', totalCents: 9900 });
    expect(await new GetPointsInteractor(awards).execute({ customerId: 'c-1' })).toEqual({ customerId: 'c-1', points: 22 });
  });

  it('counts an order once, however many times its event arrives', async () => {
    const award = new AwardPointsInteractor(awards);
    await award.execute({ orderId: 'o-1', customerId: 'c-1', totalCents: 1000 });
    expect(await award.execute({ orderId: 'o-1', customerId: 'c-1', totalCents: 1000 })).toEqual({ awarded: false, points: 10 });
    expect(await awards.pointsOf('c-1')).toBe(10);
  });

  it('welcomes a customer once, however many times its event arrives, on top of its orders', async () => {
    const welcome = new AwardWelcomeBonusInteractor(awards);
    expect(await welcome.execute({ customerId: 'c-1' })).toEqual({ awarded: true, points: 10 });
    expect(await welcome.execute({ customerId: 'c-1' })).toEqual({ awarded: false, points: 10 });
    await new AwardPointsInteractor(awards).execute({ orderId: 'o-1', customerId: 'c-1', totalCents: 1750 });
    expect(await awards.pointsOf('c-1')).toBe(27);
  });

  it('answers 0 points for a customer it never heard of', async () => {
    expect(await new GetPointsInteractor(awards).execute({ customerId: 'ghost' })).toEqual({ customerId: 'ghost', points: 0 });
  });
});
```

End to end, with loyalty down:

```typescript
import { describe, it, expect } from 'vitest';
import { createApp } from '@/main';
import { serve } from './http-test-server';

const item = (quantity: number, unitPriceCents = 250) => ({ productId: 'p1', quantity, unitPriceCents });

describe('HTTP e2e - a failing subscriber (real composition root)', () => {
  it('never fails the order, and the event waits in the outbox until a later drain delivers it (at least once)', async () => {
    const failures: { type?: string; gaveUp: boolean }[] = [];
    const { app, db, drain } = createApp({ auditLog: () => {}, onEventError: (_e, event, gaveUp) => failures.push({ type: event?.type, gaveUp }) });
    const http = await serve(app);
    try {
      const { body: { customerId } } = await http.send('POST', '/customers', { name: 'Ada', email: 'ada@example.com' });
      db.exec('ALTER TABLE loyalty_awards RENAME TO loyalty_awards_away'); // loyalty breaks; orders must not notice
      const res = await http.send('POST', '/orders', { customerId, items: [item(4)] }); // $10.00
      expect(res).toMatchObject({ status: 201, body: { statusLabel: 'Pending' } });
      expect(failures).toEqual([{ type: 'orders.order-placed.v1', gaveUp: false }]);

      db.exec('ALTER TABLE loyalty_awards_away RENAME TO loyalty_awards'); // loyalty is back
      await drain(); // what server.ts does on its timer
      expect(await http.send('GET', '/loyalty/' + customerId)).toMatchObject({ body: { points: 20 } }); // 10 welcome + 10
      expect(db.prepare('SELECT attempts, published_at IS NOT NULL AS published FROM orders_outbox').all())
        .toEqual([{ attempts: 1, published: 1 }]);
    } finally {
      await http.close();
    }
  });

  it('gives an event up after the maximum attempts, and reports it', async () => {
    const failures: boolean[] = [];
    const { app, db, drain } = createApp({ auditLog: () => {}, onEventError: (_e, _event, gaveUp) => failures.push(gaveUp) });
    const http = await serve(app);
    try {
      db.exec('ALTER TABLE loyalty_awards RENAME TO loyalty_awards_away');
      await http.send('POST', '/customers', { name: 'Ada', email: 'ada@example.com' }); // attempt 1
      for (let i = 0; i < 12; i++) await drain(); // attempts 2..10, then nothing left to try
      expect(failures).toEqual([...Array(9).fill(false), true]);
      expect(db.prepare('SELECT attempts, failed_at IS NOT NULL AS failed FROM customers_outbox').all())
        .toEqual([{ attempts: 10, failed: 1 }]);
    } finally {
      await http.close();
    }
  });
});
```
