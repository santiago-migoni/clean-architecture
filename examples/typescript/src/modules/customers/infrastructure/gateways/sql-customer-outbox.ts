// Layer: infrastructure. Customers' outbox, read by the relay that main/ wires (platform/events/outbox-relay). It has the
// shape the relay expects without importing it: a module never imports platform/. The rows are written by
// SqlCustomerRepository, inside its transaction; this class only reads them and records what happened to each.
import type { DatabaseSync } from 'node:sqlite';

export interface CustomerOutboxRecord {
  readonly id: number;
  readonly event: { readonly type: string };
  readonly attempts: number;
}

interface Row { id: number; payload: string; attempts: number }

export class SqlCustomerOutbox {
  constructor(private readonly db: DatabaseSync) {}

  /** The rows still to publish, oldest first. */
  async pending(limit: number): Promise<CustomerOutboxRecord[]> {
    const rows = this.db
      .prepare('SELECT id, payload, attempts FROM customers_outbox WHERE published_at IS NULL AND failed_at IS NULL ORDER BY id LIMIT ?')
      .all(limit) as unknown as Row[];
    return rows.map((r) => ({ id: Number(r.id), event: JSON.parse(r.payload), attempts: Number(r.attempts) }));
  }

  async markPublished(id: number): Promise<void> {
    this.db.prepare("UPDATE customers_outbox SET published_at = datetime('now') WHERE id = ?").run(id);
  }

  /** One more failed attempt; with giveUp the row leaves the queue for good (and keeps its error). */
  async markFailed(id: number, error: string, giveUp: boolean): Promise<void> {
    this.db
      .prepare("UPDATE customers_outbox SET attempts = attempts + 1, last_error = ?, failed_at = CASE WHEN ? THEN datetime('now') END WHERE id = ?")
      .run(error, giveUp ? 1 : 0, id);
  }
}
