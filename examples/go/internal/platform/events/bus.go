// Package events delivers integration events to the subscribers bootstrap registered, in the same process, and
// relays what the modules wrote to their outboxes (outbox.go). Drivers, like the database: replacing the bus with a
// broker changes no module.
//
// The bus is fed by the relay, never by a use case. It delivers to every subscriber, in order, recovering a panic,
// and then reports the ones that failed, so the relay keeps the event and tries again later (at least once). A
// subscriber may therefore see an event twice: subscribers are idempotent.
package events

import (
	"context"
	"errors"
	"fmt"
)

// Event is any integration event: a published contract names itself.
type Event interface{ EventType() string }

type Handler func(context.Context, Event) error

type Bus struct {
	byType map[string][]Handler
	all    []Handler
}

func NewBus() *Bus { return &Bus{byType: map[string][]Handler{}} }

func (b *Bus) Subscribe(eventType string, h Handler) {
	b.byType[eventType] = append(b.byType[eventType], h)
}

// SubscribeAll receives every event, whatever its type: an audit log, a tracer.
func (b *Bus) SubscribeAll(h Handler) { b.all = append(b.all, h) }

// Publish delivers to every subscriber, even after one fails, and returns their failures joined (nil if none).
func (b *Bus) Publish(ctx context.Context, e Event) error {
	var failures []error
	for _, h := range append(append([]Handler{}, b.byType[e.EventType()]...), b.all...) {
		if err := deliver(ctx, h, e); err != nil {
			failures = append(failures, err)
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("%d subscriber(s) failed on %s: %w", len(failures), e.EventType(), errors.Join(failures...))
	}
	return nil
}

func deliver(ctx context.Context, h Handler, e Event) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("subscriber panicked: %v", v)
		}
	}()
	return h(ctx, e)
}
