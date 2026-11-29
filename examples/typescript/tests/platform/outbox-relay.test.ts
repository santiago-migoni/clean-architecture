import { describe, it, expect } from 'vitest';
import { OutboxRelay } from '@/platform/events/outbox-relay';
import type { IntegrationEvent } from '@/platform/events/in-process-bus';
import { OrderInMemoryOutbox } from '@/modules/orders/infrastructure/gateways/in-memory/order-in-memory-outbox';

const event = (n: number) => ({ type: `test.event-${n}.v1` });

function setup(fail: (e: IntegrationEvent) => boolean = () => false, maxAttempts = 3) {
  const outbox = new OrderInMemoryOutbox(); // any module's outbox has the shape the relay reads
  const delivered: string[] = [];
  const errors: { type?: string; gaveUp: boolean }[] = [];
  const relay = new OutboxRelay([outbox], async (e) => {
    if (fail(e)) throw new Error('subscriber failed');
    delivered.push(e.type);
  }, { maxAttempts, onError: (_error, e, gaveUp) => errors.push({ type: e?.type, gaveUp }) });
  return { outbox, delivered, errors, relay };
}

describe('OutboxRelay', () => {
  it('publishes every pending event in order and marks it published', async () => {
    const { outbox, delivered, relay } = setup();
    [1, 2, 3].forEach((n) => outbox.append(event(n)));
    await relay.drain();
    await relay.drain(); // nothing is published twice
    expect(delivered).toEqual(['test.event-1.v1', 'test.event-2.v1', 'test.event-3.v1']);
    expect(outbox.rows.every((r) => r.published)).toBe(true);
  });

  it('keeps a failed event, holds back the later ones of its outbox, and delivers them all on a later drain', async () => {
    let down = true;
    const { outbox, delivered, errors, relay } = setup((e) => down && e.type === 'test.event-1.v1');
    [1, 2].forEach((n) => outbox.append(event(n)));
    await relay.drain();
    expect(delivered).toEqual([]);
    expect(errors).toEqual([{ type: 'test.event-1.v1', gaveUp: false }]);
    expect(outbox.rows[0]).toMatchObject({ attempts: 1, lastError: 'subscriber failed', published: false });

    down = false;
    await relay.drain();
    expect(delivered).toEqual(['test.event-1.v1', 'test.event-2.v1']);
  });

  it('gives an event up after maxAttempts, reports it, and goes on with the next one', async () => {
    const { outbox, delivered, errors, relay } = setup((e) => e.type === 'test.event-1.v1', 3);
    [1, 2].forEach((n) => outbox.append(event(n)));
    for (let i = 0; i < 5; i++) await relay.drain();
    expect(errors.map((e) => e.gaveUp)).toEqual([false, false, true]);
    expect(outbox.rows[0]).toMatchObject({ attempts: 3, failed: true, published: false });
    expect(delivered).toEqual(['test.event-2.v1']);
  });

  it('a drain asked for during a drain does not deliver the same event twice', async () => {
    const outbox = new OrderInMemoryOutbox();
    const delivered: string[] = [];
    let relay: OutboxRelay;
    relay = new OutboxRelay([outbox], async (e) => {
      delivered.push(e.type);
      if (e.type === 'test.event-1.v1') { outbox.append(event(2)); await relay.drain(); } // a subscriber that commits
    }, { maxAttempts: 3, onError: () => {} });
    outbox.append(event(1));
    await relay.drain();
    expect(delivered).toEqual(['test.event-1.v1', 'test.event-2.v1']);
  });
});
