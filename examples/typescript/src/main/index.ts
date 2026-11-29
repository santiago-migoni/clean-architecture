// src/main/index.ts — MAIN COMPONENT (Composition Root)
// The ONLY place that knows every module and layer. Nothing imports from main/.
// It never reads the environment: server.ts loads the configuration (config.ts) and passes the values in.
// It exports a factory instead of listening, so tests can import the app without opening a port;
// the tiny entry point that listens is server.ts.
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
