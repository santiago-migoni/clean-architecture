import { describe, it, expect } from 'vitest';
import { Order } from '@/modules/orders/domain/order';

const line = { productId: 'p1', quantity: 2, unitPriceCents: 1000 };

describe('Order entity', () => {
  it('creates a PENDING order and computes the total', () => {
    const o = Order.create({ id: 'o-1', customerId: 'c-1', lines: [line, { ...line, productId: 'p2', quantity: 1, unitPriceCents: 500 }] });
    expect(o.status).toBe('PENDING');
    expect(o.totalCents).toBe(2500);
  });

  it('records OrderPlaced when created, hands it over once, and records nothing when read back', () => {
    const order = Order.create({ id: 'o-1', customerId: 'c-1', lines: [{ productId: 'p1', quantity: 2, unitPriceCents: 750 }] });
    expect(order.pullEvents()).toEqual([{ type: 'OrderPlaced', orderId: 'o-1', customerId: 'c-1', totalCents: 1500 }]);
    expect(order.pullEvents()).toEqual([]);
    expect(Order.reconstitute({ id: 'o-1', customerId: 'c-1', status: 'PENDING', lines: order.lines.slice() }).pullEvents()).toEqual([]);
  });

  it('rejects an order with no lines', () => {
    expect(() => Order.create({ id: 'o-1', customerId: 'c-1', lines: [] })).toThrow('at least one line');
  });

  it('rejects an order without a customer id', () => {
    expect(() => Order.create({ id: 'o-1', customerId: '', lines: [line] })).toThrow('must reference a customer');
  });

  it('rejects a line without a product id', () => {
    expect(() => Order.create({ id: 'o-1', customerId: 'c-1', lines: [{ ...line, productId: ' ' }] })).toThrow('product id');
  });

  it('rejects a non-positive quantity', () => {
    expect(() => Order.create({ id: 'o-1', customerId: 'c-1', lines: [{ ...line, quantity: 0 }] })).toThrow('quantity');
  });

  it('can be cancelled only while PENDING', () => {
    const pending = Order.create({ id: 'o-1', customerId: 'c-1', lines: [line] });
    const cancelled = Order.reconstitute({ id: 'o-2', customerId: 'c-1', lines: [line], status: 'CANCELLED' });
    expect(pending.canBeCancelled()).toBe(true);
    expect(cancelled.canBeCancelled()).toBe(false);
  });

  it('references the customer by id only', () => {
    const o = Order.create({ id: 'o-1', customerId: 'c-1', lines: [line] });
    expect(o.customerId).toBe('c-1');
  });
});

describe('InvalidOrderError reasons', () => {
  const line = { productId: 'p1', quantity: 1, unitPriceCents: 100 };
  it.each([
    [{ customerId: '', lines: [line] }, 'CUSTOMER_REQUIRED'],
    [{ customerId: 'c-1', lines: [] }, 'NO_LINES'],
    [{ customerId: 'c-1', lines: [{ ...line, productId: ' ' }] }, 'PRODUCT_REQUIRED'],
    [{ customerId: 'c-1', lines: [{ ...line, quantity: 0 }] }, 'INVALID_QUANTITY'],
    [{ customerId: 'c-1', lines: [{ ...line, unitPriceCents: -1 }] }, 'INVALID_UNIT_PRICE'],
  ])('each rule has a stable code the outer layers translate (%#)', (props, reason) => {
    expect(() => Order.create({ id: 'o-1', ...props })).toThrow(expect.objectContaining({ reason }));
  });
});
