import { EmailAlreadyRegisteredError } from '../../../application/errors/email-already-registered-error';
import { ICustomerRepository } from '../../../application/ports/output/customer-repository';
import { Customer, CustomerId } from '../../../domain/customer';
import { toPublished } from '../published-customer-events';
import { CustomerInMemoryOutbox } from './customer-in-memory-outbox';

export class CustomerInMemoryRepository implements ICustomerRepository {
  private readonly store = new Map<CustomerId, Customer>();

  constructor(
    readonly outbox = new CustomerInMemoryOutbox(),
    private readonly afterCommit: () => Promise<void> = async () => {},
  ) {}

  async findById(id: CustomerId): Promise<Customer | null> { return this.store.get(id) ?? null; }
  async save(customer: Customer): Promise<void> {
    // Same contract as the SQL gateway: another customer with the same email is a conflict
    for (const other of this.store.values()) {
      if (other.id !== customer.id && other.email === customer.email) throw new EmailAlreadyRegisteredError(customer.email);
    }
    const events = customer.pullEvents();
    this.store.set(customer.id, customer);
    for (const event of events) this.outbox.append(toPublished(event));
    if (events.length > 0) await this.afterCommit();
  }
}
