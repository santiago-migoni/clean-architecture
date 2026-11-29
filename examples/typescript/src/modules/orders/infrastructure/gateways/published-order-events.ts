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
