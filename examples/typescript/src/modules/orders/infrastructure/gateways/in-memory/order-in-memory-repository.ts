// Used by use case unit tests and the test composition root — no DB needed. Same contract as SqlOrderRepository:
// the order's events go to the outbox with the order, and afterCommit runs when there were any.
import { IOrderRepository } from '../../../application/ports/output/order-repository';
import { Order, OrderId } from '../../../domain/order';
import { toPublished } from '../published-order-events';
import { OrderInMemoryOutbox } from './order-in-memory-outbox';

export class OrderInMemoryRepository implements IOrderRepository {
  private readonly store = new Map<OrderId, Order>();

  constructor(
    readonly outbox = new OrderInMemoryOutbox(),
    private readonly afterCommit: () => Promise<void> = async () => {},
  ) {}

  async findById(id: OrderId): Promise<Order | null> { return this.store.get(id) ?? null; }

  async save(order: Order): Promise<void> {
    const events = order.pullEvents();
    this.store.set(order.id, order);
    for (const event of events) this.outbox.append(toPublished(event));
    if (events.length > 0) await this.afterCommit();
  }

  async findAll(): Promise<Order[]> { return [...this.store.values()]; } // test helper
}
