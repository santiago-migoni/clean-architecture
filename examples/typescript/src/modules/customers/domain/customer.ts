// src/modules/customers/domain/customer.ts
// Layer: domain (Enterprise Business Rules)
// Dependencies: at most src/shared/ — never application/, infrastructure/, platform/, main/ or another module.

import { InvalidCustomerError } from './errors/invalid-customer-error';
import { customerRegistered, type CustomerRegistered } from './events/customer-registered';

export type CustomerId = string;

export interface CustomerProps {
  id: CustomerId;
  name: string;
  email: string;
}

export class Customer {
  // Recorded and not yet stored: the repository writes them to customers' outbox with the customer.
  private readonly events: CustomerRegistered[] = [];

  private constructor(private readonly props: CustomerProps) {
    this.validate();
  }

  // Enforces invariants at creation time. A new customer is a registration: it records the event.
  static create(props: CustomerProps): Customer {
    const customer = new Customer({ ...props, name: props.name.trim(), email: props.email.trim().toLowerCase() });
    customer.events.push(customerRegistered(customer));
    return customer;
  }

  // Rebuild from persistence: nothing happened, so nothing is recorded.
  static reconstitute(props: CustomerProps): Customer {
    return new Customer(props);
  }

  /** The events recorded since the last call, oldest first; they are handed over once. */
  pullEvents(): CustomerRegistered[] {
    return this.events.splice(0);
  }

  get id(): CustomerId { return this.props.id; }
  get name(): string { return this.props.name; }
  get email(): string { return this.props.email; }

  equals(other: Customer): boolean {
    return this.id === other.id;
  }

  private validate(): void {
    if (this.props.name.length === 0) throw new InvalidCustomerError('NAME_REQUIRED', 'Customer name must not be empty');
    if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(this.props.email)) throw new InvalidCustomerError('INVALID_EMAIL', 'Customer email is not valid');
  }
}
