// src/platform/events/in-process-bus.ts — delivers integration events to the subscribers main/ registered, in the
// same process. A driver, like the database: replacing it with a broker changes no module.
//
// It is fed by the outbox relay (outbox-relay.ts), never by a use case. It delivers to every subscriber, in order,
// and then reports the ones that failed, so the relay keeps the event and tries again later (at least once). A
// subscriber may therefore see an event twice: subscribers are idempotent.

export interface IntegrationEvent {
  readonly type: string;
}

type Handler<E extends IntegrationEvent> = (event: E) => Promise<void> | void;

export class InProcessBus {
  private readonly byType = new Map<string, Handler<IntegrationEvent>[]>();
  private readonly all: Handler<IntegrationEvent>[] = [];

  subscribe<E extends IntegrationEvent>(type: E['type'], handler: Handler<E>): void {
    this.byType.set(type, [...(this.byType.get(type) ?? []), handler as Handler<IntegrationEvent>]);
  }

  /** Every event, whatever its type: an audit log, a tracer. */
  subscribeAll(handler: Handler<IntegrationEvent>): void {
    this.all.push(handler);
  }

  /** Delivers to every subscriber; if any failed, throws an AggregateError with their errors once all have run. */
  readonly publish = async (event: IntegrationEvent): Promise<void> => {
    const errors: unknown[] = [];
    for (const handler of [...(this.byType.get(event.type) ?? []), ...this.all]) {
      try {
        await handler(event);
      } catch (error) {
        errors.push(error);
      }
    }
    if (errors.length > 0) throw new AggregateError(errors, `${errors.length} subscriber(s) failed on ${event.type}`);
  };
}
