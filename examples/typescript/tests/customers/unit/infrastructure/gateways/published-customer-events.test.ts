import { describe, it, expect } from 'vitest';
import { toPublished } from '@/modules/customers/infrastructure/gateways/published-customer-events';

describe('customers published events', () => {
  it('maps the domain event to the published contract, with the id only (no personal data)', () => {
    expect(toPublished({ type: 'CustomerRegistered', customerId: 'c-1' }))
      .toEqual({ type: 'customers.customer-registered.v1', customerId: 'c-1' });
  });
});
