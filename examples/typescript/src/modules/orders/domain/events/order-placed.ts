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
