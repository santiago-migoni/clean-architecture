// src/main/index.test.ts — TEST composition root: same wiring, in-memory implementations of the SAME ports.
import type { Request, Response } from 'express';
import { buildHttpApp } from '../platform/web/app';
import { createTranslator } from '../platform/i18n/translator';
import { LOCALES } from './locales';
import { customerMessages } from '../modules/customers/infrastructure/controllers/customer-messages';
import { placeOrderMessages } from '../modules/orders/infrastructure/presenters/place-order-messages';
import { CustomerInMemoryRepository } from '../modules/customers/infrastructure/gateways/in-memory/customer-in-memory-repository';
import { OrderInMemoryRepository } from '../modules/orders/infrastructure/gateways/in-memory/order-in-memory-repository';
import { GetCustomerInteractor } from '../modules/customers/application/interactors/get-customer';
import { RegisterCustomerInteractor } from '../modules/customers/application/interactors/register-customer';
import { RegisterCustomerController } from '../modules/customers/infrastructure/controllers/register-customer-controller';
import { GetCustomerController } from '../modules/customers/infrastructure/controllers/get-customer-controller';
import { PlaceOrderInteractor } from '../modules/orders/application/interactors/place-order';
import { PlaceOrderPresenter } from '../modules/orders/infrastructure/presenters/place-order-presenter';
import { PlaceOrderController } from '../modules/orders/infrastructure/controllers/place-order-controller';
import { CustomerLookupGateway } from '../modules/orders/infrastructure/gateways/customer-lookup-gateway';
import { ORDER_PLACED_V1, type OrderPlacedV1 } from '../modules/orders/application/ports/published/order-placed-v1';
import { CUSTOMER_REGISTERED_V1, type CustomerRegisteredV1 } from '../modules/customers/application/ports/published/customer-registered-v1';
import { AwardInMemoryRepository } from '../modules/loyalty/infrastructure/gateways/in-memory/award-in-memory-repository';
import { InProcessBus, type IntegrationEvent } from '../platform/events/in-process-bus';
import { OutboxRelay } from '../platform/events/outbox-relay';
import { composeLoyalty } from './compose/loyalty';
import { OUTBOX_MAX_ATTEMPTS } from './index';

export function bootstrapTestApp() {
  let n = 0;
  const newId = () => `id-${++n}`; // deterministic ids

  // The same outboxes, relay, bus and subscriptions as production, in memory; every integration event is also
  // recorded for the tests, and so is every failed delivery (in tests, a failing subscriber must be seen).
  let relay: OutboxRelay | undefined;
  const drain = async () => relay?.drain();
  const customerRepository = new CustomerInMemoryRepository(undefined, drain);
  const orderRepository = new OrderInMemoryRepository(undefined, drain);
  const bus = new InProcessBus();
  const published: IntegrationEvent[] = [];
  const failures: unknown[] = [];
  bus.subscribeAll((event) => { published.push(event); });
  const loyalty = composeLoyalty(new AwardInMemoryRepository());
  bus.subscribe<CustomerRegisteredV1>(CUSTOMER_REGISTERED_V1, (event) => loyalty.subscribers.customerRegistered.handle(event));
  bus.subscribe<OrderPlacedV1>(ORDER_PLACED_V1, (event) => loyalty.subscribers.orderPlaced.handle(event));
  relay = new OutboxRelay([customerRepository.outbox, orderRepository.outbox], bus.publish, {
    maxAttempts: OUTBOX_MAX_ATTEMPTS,
    onError: (error) => { failures.push(error); },
  });
  const getCustomer = new GetCustomerInteractor(customerRepository);
  const customersText = createTranslator(customerMessages, LOCALES[0]);
  const ordersText = createTranslator(placeOrderMessages, LOCALES[0]);
  const register = new RegisterCustomerController(new RegisterCustomerInteractor(customerRepository, newId), customersText);
  const get = new GetCustomerController(getCustomer, customersText);

  const app = buildHttpApp({
    registerCustomer: (req: Request, res: Response, locale: string) => register.handle(req, res, locale),
    getCustomer: (req: Request, res: Response, locale: string) => get.handle(req, res, locale),
    makePlaceOrder: (locale: string) => {
      const presenter = new PlaceOrderPresenter(ordersText, locale);
      const interactor = new PlaceOrderInteractor(presenter, orderRepository, new CustomerLookupGateway(getCustomer), newId);
      return { presenter, controller: new PlaceOrderController(interactor) };
    },
    ...loyalty.routes,
  }, LOCALES);
  return { app, orderRepository, published, failures, drain };
}
