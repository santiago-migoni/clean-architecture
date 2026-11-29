// Non-production customers outbox: what the in-memory repository writes and the relay reads, in the test composition
// root and the use case tests. Same behaviour as SqlCustomerOutbox.
export interface CustomerOutboxRow {
  readonly id: number;
  readonly event: { readonly type: string };
  attempts: number;
  lastError?: string;
  published: boolean;
  failed: boolean;
}

export class CustomerInMemoryOutbox {
  readonly rows: CustomerOutboxRow[] = [];

  append(event: { readonly type: string }): void {
    this.rows.push({ id: this.rows.length + 1, event, attempts: 0, published: false, failed: false });
  }

  async pending(limit: number): Promise<CustomerOutboxRow[]> {
    return this.rows.filter((r) => !r.published && !r.failed).slice(0, limit);
  }

  async markPublished(id: number): Promise<void> {
    this.row(id).published = true;
  }

  async markFailed(id: number, error: string, giveUp: boolean): Promise<void> {
    const row = this.row(id);
    row.attempts += 1;
    row.lastError = error;
    row.failed = giveUp;
  }

  private row(id: number): CustomerOutboxRow {
    const row = this.rows.find((r) => r.id === id);
    if (!row) throw new Error(`No outbox row ${id}`);
    return row;
  }
}
