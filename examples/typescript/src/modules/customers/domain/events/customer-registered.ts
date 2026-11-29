// src/modules/customers/domain/events/customer-registered.ts
// A DOMAIN EVENT in customers' vocabulary. Customer.create records it; the repository stores it in customers'
// outbox in the same transaction as the customer, and the infrastructure maps it to the published contract.
import type { Customer } from '../customer';

export interface CustomerRegistered {
  readonly type: 'CustomerRegistered';
  readonly customerId: string;
}

export const customerRegistered = (customer: Customer): CustomerRegistered => ({
  type: 'CustomerRegistered',
  customerId: customer.id,
});
