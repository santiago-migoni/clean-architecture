package inmemory

import (
	"context"
	"fmt"
	"sync"

	"example.com/shop/internal/modules/customers/infrastructure/gateways"
)

// OutboxRow is one event in the in-memory outbox, with what happened to it.
type OutboxRow struct {
	gateways.OutboxRecord
	LastError string
	Published bool
	Failed    bool // given up
}

// Outbox is the non-production customers outbox: what the in-memory repository writes and the relay reads, in the
// test composition root. Same behaviour as gateways.SQLCustomerOutbox.
type Outbox struct {
	mu   sync.Mutex
	rows []*OutboxRow
}

func NewOutbox() *Outbox { return &Outbox{} }

func (o *Outbox) Append(e gateways.Event) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.rows = append(o.rows, &OutboxRow{OutboxRecord: gateways.OutboxRecord{ID: int64(len(o.rows) + 1), Event: e}})
}

// Rows returns a copy of every row, for tests.
func (o *Outbox) Rows() []OutboxRow {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := make([]OutboxRow, 0, len(o.rows))
	for _, r := range o.rows {
		out = append(out, *r)
	}
	return out
}

func (o *Outbox) Pending(_ context.Context, limit int) ([]gateways.OutboxRecord, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	var pending []gateways.OutboxRecord
	for _, r := range o.rows {
		if !r.Published && !r.Failed && len(pending) < limit {
			pending = append(pending, r.OutboxRecord)
		}
	}
	return pending, nil
}

func (o *Outbox) MarkPublished(_ context.Context, id int64) error {
	return o.update(id, func(r *OutboxRow) { r.Published = true })
}

func (o *Outbox) MarkFailed(_ context.Context, id int64, reason string, giveUp bool) error {
	return o.update(id, func(r *OutboxRow) { r.Attempts++; r.LastError = reason; r.Failed = giveUp })
}

func (o *Outbox) update(id int64, change func(*OutboxRow)) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if id < 1 || int(id) > len(o.rows) {
		return fmt.Errorf("no outbox row %d", id)
	}
	change(o.rows[id-1])
	return nil
}
