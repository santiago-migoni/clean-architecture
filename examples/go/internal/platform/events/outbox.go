package events

import (
	"context"
	"sync"
	"sync/atomic"
)

// Each module stores its events in its own outbox table, in the same transaction as the change (a module owns its
// tables). The Relay reads every outbox bootstrap hands it, publishes each event and records the result:
//   - published → the row leaves the queue;
//   - a subscriber failed → the row stays, with one more attempt, and the next drain tries again (at least once);
//   - maxAttempts reached → the row is given up and reported: it needs a person, not another retry.
//
// Order is kept per outbox: a failing event holds back the later events of its module until it is published or
// given up. bootstrap calls Drain after every commit (afterCommit) and cmd/ on a timer, for the retries.

// OutboxRecord is one pending row of an outbox, decoded back to its published contract.
type OutboxRecord struct {
	ID       int64
	Event    Event
	Attempts int // failed attempts so far
}

// OutboxStore is one module's outbox. The modules' stores never import this package (a module never imports
// platform): bootstrap adapts each one to this interface.
type OutboxStore interface {
	Pending(ctx context.Context, limit int) ([]OutboxRecord, error) // oldest first: not published, not given up
	MarkPublished(ctx context.Context, id int64) error
	MarkFailed(ctx context.Context, id int64, reason string, giveUp bool) error
}

type Publisher interface {
	Publish(ctx context.Context, e Event) error
}

// OnError is told of every failed attempt (gaveUp: it will not be retried), and of an outbox that could not be read
// or updated (e nil).
type OnError func(err error, e Event, gaveUp bool)

const batchSize = 100

type Relay struct {
	stores      []OutboxStore
	bus         Publisher
	maxAttempts int
	onError     OnError

	mu    sync.Mutex  // one drain at a time
	again atomic.Bool // a drain was asked for while one ran: the running one goes round again
}

func NewRelay(stores []OutboxStore, bus Publisher, maxAttempts int, onError OnError) *Relay {
	return &Relay{stores: stores, bus: bus, maxAttempts: maxAttempts, onError: onError}
}

// Drain publishes every pending event. It never fails: what went wrong goes to onError. A drain asked for while one
// runs (another request, or a subscriber whose own save commits) is not run beside or inside it, which would deliver
// the same rows twice: the running drain goes round again instead.
func (r *Relay) Drain(ctx context.Context) {
	r.again.Store(true)
	for r.again.Load() {
		if !r.mu.TryLock() {
			return // the drain that holds the lock sees again, here or after it unlocks
		}
		r.drainWhileAsked(ctx)
	}
}

func (r *Relay) drainWhileAsked(ctx context.Context) {
	defer r.mu.Unlock() // even if onError panics (the test composition root does)
	for r.again.Swap(false) {
		for _, store := range r.stores {
			if err := r.drainStore(ctx, store); err != nil {
				r.onError(err, nil, false) // the outbox itself failed (its database): the next drain retries
			}
		}
	}
}

func (r *Relay) drainStore(ctx context.Context, store OutboxStore) error {
	for {
		batch, err := store.Pending(ctx, batchSize)
		if err != nil || len(batch) == 0 {
			return err
		}
		for _, record := range batch {
			published := r.bus.Publish(ctx, record.Event)
			if published == nil {
				if err := store.MarkPublished(ctx, record.ID); err != nil {
					return err
				}
				continue
			}
			giveUp := record.Attempts+1 >= r.maxAttempts
			if err := store.MarkFailed(ctx, record.ID, published.Error(), giveUp); err != nil {
				return err
			}
			r.onError(published, record.Event, giveUp)
			if !giveUp {
				return nil // keep the order: the later events of this outbox wait for the next drain
			}
		}
	}
}
