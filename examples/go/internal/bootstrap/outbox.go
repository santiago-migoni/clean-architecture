package bootstrap

import (
	"context"

	customersgateways "example.com/shop/internal/modules/customers/infrastructure/gateways"
	ordersgateways "example.com/shop/internal/modules/orders/infrastructure/gateways"
	"example.com/shop/internal/platform/events"
)

// moduleOutbox is the shape every module's outbox store has (SQL and in-memory), each with its own record type: a
// module never imports platform/events, so bootstrap adapts it to events.OutboxStore.
type moduleOutbox[R any] interface {
	Pending(ctx context.Context, limit int) ([]R, error)
	MarkPublished(ctx context.Context, id int64) error
	MarkFailed(ctx context.Context, id int64, reason string, giveUp bool) error
}

type outboxStore[R any] struct {
	moduleOutbox[R]
	record func(R) events.OutboxRecord
}

func (s outboxStore[R]) Pending(ctx context.Context, limit int) ([]events.OutboxRecord, error) {
	rows, err := s.moduleOutbox.Pending(ctx, limit)
	records := make([]events.OutboxRecord, 0, len(rows))
	for _, r := range rows {
		records = append(records, s.record(r))
	}
	return records, err
}

func customersOutbox(o moduleOutbox[customersgateways.OutboxRecord]) events.OutboxStore {
	return outboxStore[customersgateways.OutboxRecord]{o, func(r customersgateways.OutboxRecord) events.OutboxRecord {
		return events.OutboxRecord{ID: r.ID, Event: r.Event, Attempts: r.Attempts}
	}}
}

func ordersOutbox(o moduleOutbox[ordersgateways.OutboxRecord]) events.OutboxStore {
	return outboxStore[ordersgateways.OutboxRecord]{o, func(r ordersgateways.OutboxRecord) events.OutboxRecord {
		return events.OutboxRecord{ID: r.ID, Event: r.Event, Attempts: r.Attempts}
	}}
}
