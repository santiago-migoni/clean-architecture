// src/main/compose/orders.ts — composition of the `orders` module.
import { readFileSync } from 'node:fs';
import type { DatabaseSync } from 'node:sqlite';
import type { Migration } from '../../platform/db/migrate';
import { createTranslator } from '../../platform/i18n/translator';
import { placeOrderMessages } from '../../modules/orders/infrastructure/presenters/place-order-messages';
import type { IGetCustomerUseCase } from '../../modules/customers/application/ports/input/get-customer';
import { SqlOrderRepository } from '../../modules/orders/infrastructure/gateways/sql-order-repository';
import { CustomerLookupGateway } from '../../modules/orders/infrastructure/gateways/customer-lookup-gateway';
import { PlaceOrderInteractor } from '../../modules/orders/application/interactors/place-order';
import { PlaceOrderPresenter } from '../../modules/orders/infrastructure/presenters/place-order-presenter';
import { PlaceOrderController } from '../../modules/orders/infrastructure/controllers/place-order-controller';
import { SqlOrderOutbox } from '../../modules/orders/infrastructure/gateways/sql-order-outbox';

const sql = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8');

export const ordersMigrations: Migration[] = [
  { name: 'orders/001-create-orders', sql: sql('../../modules/orders/infrastructure/gateways/migrations/001-create-orders.sql') },
  { name: 'orders/002-create-orders-outbox', sql: sql('../../modules/orders/infrastructure/gateways/migrations/002-create-orders-outbox.sql') },
];

export interface OrdersDeps {
  db: DatabaseSync;
  newId: () => string;
  getCustomer: IGetCustomerUseCase; // customers' INPUT port — the only legal cross-module link
  afterCommit: () => Promise<void>; // the relay's drain: orders' events are published once they are stored
  defaultLocale: string;
}

export function composeOrders({ db, newId, getCustomer, afterCommit, defaultLocale }: OrdersDeps) {
  const orderRepository = new SqlOrderRepository(db, afterCommit);
  const customerLookup = new CustomerLookupGateway(getCustomer);
  const t = createTranslator(placeOrderMessages, defaultLocale);

  // PlaceOrder has an Output Port: presenters are stateful (they hold the view model), so build
  // presenter + interactor + controller PER REQUEST and never share a presenter between requests.
  const makePlaceOrder = (locale: string) => {
    const presenter = new PlaceOrderPresenter(t, locale);
    const interactor = new PlaceOrderInteractor(presenter, orderRepository, customerLookup, newId);
    return { presenter, controller: new PlaceOrderController(interactor) };
  };

  // The outbox the relay reads: orders announces what happened, never knows who listens.
  return { routes: { makePlaceOrder }, outbox: new SqlOrderOutbox(db) };
}
