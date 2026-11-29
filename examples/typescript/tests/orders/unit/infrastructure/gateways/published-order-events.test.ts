import { describe, it, expect } from 'vitest';
import { toPublished } from '@/modules/orders/infrastructure/gateways/published-order-events';

describe('orders published events', () => {
  it('maps the domain event to the published contract', () => {
    expect(toPublished({ type: 'OrderPlaced', orderId: 'o-1', customerId: 'c-1', totalCents: 2500 }))
      .toEqual({ type: 'orders.order-placed.v1', orderId: 'o-1', customerId: 'c-1', totalCents: 2500 });
  });
});
