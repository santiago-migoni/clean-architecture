// src/platform/events/outbox-relay.ts — publishes what the modules wrote to their outboxes.
//
// Each module stores its events in its own outbox table, in the same transaction as the change (a module owns its
// tables). The relay reads every outbox main/ hands it, publishes each event and records the result:
//   - published → the row leaves the queue;
//   - a subscriber failed → the row stays, with one more attempt, and the next drain tries again (at least once);
//   - maxAttempts reached → the row is given up and reported: it needs a person, not another retry.
// Order is kept per outbox: a failing event holds back the later events of its module until it is published or
// given up. main/ calls drain after every commit (afterCommit) and on a timer, for the retries.
//
// The stores are the modules' own classes. They have this shape without importing it: a module never imports
// platform/.
import type { IntegrationEvent } from './in-process-bus';

export interface OutboxRecord {
  readonly id: number;
  readonly event: IntegrationEvent;
  readonly attempts: number;
}

export interface OutboxStore {
  pending(limit: number): Promise<readonly OutboxRecord[]>;
  markPublished(id: number): Promise<void>;
  markFailed(id: number, error: string, giveUp: boolean): Promise<void>;
}

export interface OutboxRelayOptions {
  readonly maxAttempts: number;
  /** Every failed attempt (gaveUp: it will not be retried), and an outbox that could not be read (event null). */
  readonly onError: (error: unknown, event: IntegrationEvent | null, gaveUp: boolean) => void;
  readonly batchSize?: number;
}

export class OutboxRelay {
  private draining = false;
  private again = false;

  constructor(
    private readonly stores: readonly OutboxStore[],
    private readonly publish: (event: IntegrationEvent) => Promise<void>,
    private readonly options: OutboxRelayOptions,
  ) {}

  /**
   * Publishes every pending event. Never throws. A drain asked for while one runs (a subscriber whose own save
   * commits) is not run inside it, which would deliver the same rows twice: the running drain goes round again.
   */
  readonly drain = async (): Promise<void> => {
    if (this.draining) {
      this.again = true;
      return;
    }
    this.draining = true;
    try {
      do {
        this.again = false;
        for (const store of this.stores) {
          try {
            await this.drainStore(store);
          } catch (error) {
            this.options.onError(error, null, false); // the outbox itself failed (its database): next drain
          }
        }
      } while (this.again);
    } finally {
      this.draining = false;
    }
  };

  private async drainStore(store: OutboxStore): Promise<void> {
    for (;;) {
      const batch = await store.pending(this.options.batchSize ?? 100);
      if (batch.length === 0) return;
      for (const record of batch) {
        try {
          await this.publish(record.event);
          await store.markPublished(record.id);
        } catch (error) {
          const giveUp = record.attempts + 1 >= this.options.maxAttempts;
          await store.markFailed(record.id, error instanceof Error ? error.message : String(error), giveUp);
          this.options.onError(error, record.event, giveUp);
          if (!giveUp) return; // keep the order: the later events of this outbox wait for the next drain
        }
      }
    }
  }
}
