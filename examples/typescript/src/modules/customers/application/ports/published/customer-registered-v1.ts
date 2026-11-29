// src/modules/customers/application/ports/published/customer-registered-v1.ts
// A PUBLISHED CONTRACT (integration event): what `customers` announces to other modules. Plain, versioned data that
// imports nothing. It carries the id only: a name or an email is personal data, and an event is copied to every
// subscriber and kept in an outbox; a subscriber that needs more asks customers through its input port.
export const CUSTOMER_REGISTERED_V1 = 'customers.customer-registered.v1';

export interface CustomerRegisteredV1 {
  readonly type: typeof CUSTOMER_REGISTERED_V1;
  readonly customerId: string;
}
