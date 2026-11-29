// src/modules/customers/application/ports/output/customer-repository.ts
// Belongs to the APPLICATION layer, not infrastructure: the use case defines what it needs; a gateway satisfies it.
import { Customer, CustomerId } from '../../../domain/customer';

export interface ICustomerRepository {
  findById(id: CustomerId): Promise<Customer | null>;
  /**
   * Upsert by id, together with the events the customer recorded (atomically: both or neither).
   * @throws EmailAlreadyRegisteredError if ANOTHER customer already uses the same email.
   */
  save(customer: Customer): Promise<void>;
}
