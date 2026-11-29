import { describe, it, expect, beforeEach } from 'vitest';
import { createDbConnection } from '@/platform/db/connection';
import { runMigrations } from '@/platform/db/migrate';
import { ordersMigrations } from '@/main/compose/orders';
import { SqlOrderRepository } from '@/modules/orders/infrastructure/gateways/sql-order-repository';
import { Order } from '@/modules/orders/domain/order';
import { SqlOrderOutbox } from '@/modules/orders/infrastructure/gateways/sql-order-outbox';
import type { DatabaseSync } from 'node:sqlite';

const line = { productId: 'p1', quantity: 1, unitPriceCents: 100 };

describe('SqlOrderRepository (real SQL, in-memory SQLite)', () => {
  let db: DatabaseSync;
  let repository: SqlOrderRepository;
  let commits: number;

  beforeEach(() => {
    db = createDbConnection();
    runMigrations(db, ordersMigrations);
    commits = 0;
    repository = new SqlOrderRepository(db, async () => { commits++; });
  });

  it('stores the order and its event in the outbox, in one transaction, then calls afterCommit once', async () => {
    await repository.save(Order.create({ id: 'o-1', customerId: 'c-1', lines: [line] }));
    expect(await new SqlOrderOutbox(db).pending(10)).toEqual([
      { id: 1, attempts: 0, event: { type: 'orders.order-placed.v1', orderId: 'o-1', customerId: 'c-1', totalCents: 100 } },
    ]);
    expect(commits).toBe(1);
  });

  it('stores nothing when the outbox cannot be written: never an order without its event', async () => {
    db.exec('DROP TABLE orders_outbox');
    await expect(repository.save(Order.create({ id: 'o-1', customerId: 'c-1', lines: [line] }))).rejects.toThrow(/orders_outbox/);
    expect(await repository.findById('o-1')).toBeNull();
    expect(commits).toBe(0);
  });

  it('records no event when an order read back is saved again', async () => {
    await repository.save(Order.reconstitute({ id: 'o-1', customerId: 'c-1', status: 'PENDING', lines: [line] }));
    expect(await new SqlOrderOutbox(db).pending(10)).toEqual([]);
    expect(commits).toBe(0);
  });

  it('the outbox marks a row published, or failed with its error, and only pending rows are handed out', async () => {
    const outbox = new SqlOrderOutbox(db);
    for (const id of ['o-1', 'o-2', 'o-3']) await repository.save(Order.create({ id, customerId: 'c-1', lines: [line] }));
    await outbox.markPublished(1);
    await outbox.markFailed(2, 'boom', false);
    await outbox.markFailed(3, 'boom again', true);
    expect((await outbox.pending(10)).map((r) => [r.id, r.attempts])).toEqual([[2, 1]]);
    expect(db.prepare('SELECT last_error FROM orders_outbox WHERE id = 3').get()).toEqual({ last_error: 'boom again' });
  });

  it('round-trips an aggregate with its lines, in order', async () => {
    const order = Order.create({ id: 'o-1', customerId: 'c-1', lines: [
      { productId: 'p1', quantity: 2, unitPriceCents: 1000 },
      { productId: 'p2', quantity: 1, unitPriceCents: 500 },
    ] });
    await repository.save(order);
    const found = await repository.findById('o-1');
    expect(found?.equals(order)).toBe(true);
    expect(found?.lines).toEqual(order.lines);
    expect(found?.totalCents).toBe(2500);
  });

  it('save is an upsert: re-saving replaces the lines', async () => {
    await repository.save(Order.create({ id: 'o-1', customerId: 'c-1', lines: [{ productId: 'p1', quantity: 1, unitPriceCents: 100 }] }));
    await repository.save(Order.reconstitute({ id: 'o-1', customerId: 'c-1', status: 'CANCELLED', lines: [{ productId: 'p9', quantity: 3, unitPriceCents: 10 }] }));
    const found = await repository.findById('o-1');
    expect(found?.status).toBe('CANCELLED');
    expect(found?.lines).toEqual([{ productId: 'p9', quantity: 3, unitPriceCents: 10 }]);
  });

  it('returns null for a missing id', async () => {
    expect(await repository.findById('missing')).toBeNull();
  });
});
