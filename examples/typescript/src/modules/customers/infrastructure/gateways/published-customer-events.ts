// Layer: infrastructure. Maps customers' domain events to its published contracts. Pure: the repositories call it
// when they write the outbox.
import { CUSTOMER_REGISTERED_V1, type CustomerRegisteredV1 } from '../../application/ports/published/customer-registered-v1';
import type { CustomerRegistered } from '../../domain/events/customer-registered';

export const toPublished = (event: CustomerRegistered): CustomerRegisteredV1 => ({
  type: CUSTOMER_REGISTERED_V1,
  customerId: event.customerId,
});
