import { describe, it, expect } from 'vitest';
import { Customer } from '@/modules/customers/domain/customer';

describe('Customer entity', () => {
  it('creates a valid customer and normalises name and email', () => {
    const c = Customer.create({ id: 'c-1', name: '  Ada  ', email: 'ADA@Example.com ' });
    expect(c.name).toBe('Ada');
    expect(c.email).toBe('ada@example.com');
  });

  it('records CustomerRegistered when created, hands it over once, and records nothing when read back', () => {
    const customer = Customer.create({ id: 'c-1', name: 'Ada', email: 'ada@example.com' });
    expect(customer.pullEvents()).toEqual([{ type: 'CustomerRegistered', customerId: 'c-1' }]);
    expect(customer.pullEvents()).toEqual([]);
    expect(Customer.reconstitute({ id: 'c-1', name: 'Ada', email: 'ada@example.com' }).pullEvents()).toEqual([]);
  });

  it('rejects an empty name', () => {
    expect(() => Customer.create({ id: 'c-1', name: '  ', email: 'a@b.co' })).toThrow('name');
  });

  it('rejects an invalid email', () => {
    expect(() => Customer.create({ id: 'c-1', name: 'Ada', email: 'not-an-email' })).toThrow('email');
  });

  it('is equal to another customer with the same id', () => {
    const a = Customer.reconstitute({ id: 'c-1', name: 'Ada', email: 'a@b.co' });
    const b = Customer.reconstitute({ id: 'c-1', name: 'Other', email: 'o@b.co' });
    expect(a.equals(b)).toBe(true);
  });
});

describe('InvalidCustomerError', () => {
  it.each([
    [{ name: ' ', email: 'a@b.co' }, 'NAME_REQUIRED'],
    [{ name: 'Ada', email: 'nope' }, 'INVALID_EMAIL'],
  ])('carries the reason as a code, never only as text (%#)', (props, reason) => {
    expect(() => Customer.create({ id: 'c-1', ...props })).toThrow(expect.objectContaining({ reason }));
  });

  it('is a DomainError from the shared kernel', async () => {
    const { DomainError } = await import('@/shared/domain-error');
    const { InvalidCustomerError } = await import('@/modules/customers/domain/errors/invalid-customer-error');
    expect(new InvalidCustomerError('NAME_REQUIRED', 'x')).toBeInstanceOf(DomainError);
  });
});
