// Package inmemory: non-production gateways for the test composition root.
package inmemory

import (
	"context"
	"sync"

	"example.com/shop/internal/modules/orders/application/ports/output"
	"example.com/shop/internal/modules/orders/domain"
	"example.com/shop/internal/modules/orders/infrastructure/gateways"
)

// OrderRepository has the same contract as gateways.SQLOrderRepository: the order's events go to the outbox with
// the order, and afterCommit runs when there were any.
type OrderRepository struct {
	mu          sync.Mutex
	byID        map[string]*domain.Order
	outbox      *Outbox
	afterCommit func(context.Context)
}

var _ output.OrderRepository = (*OrderRepository)(nil)

// NewOrderRepository: a nil outbox gets a fresh one, a nil afterCommit does nothing.
func NewOrderRepository(outbox *Outbox, afterCommit func(context.Context)) *OrderRepository {
	if outbox == nil {
		outbox = NewOutbox()
	}
	if afterCommit == nil {
		afterCommit = func(context.Context) {}
	}
	return &OrderRepository{byID: map[string]*domain.Order{}, outbox: outbox, afterCommit: afterCommit}
}

func (r *OrderRepository) FindByID(_ context.Context, id string) (*domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.byID[id], nil
}

func (r *OrderRepository) Save(ctx context.Context, o *domain.Order) error {
	recorded := o.PullEvents()
	r.mu.Lock()
	r.byID[o.ID()] = o
	for _, e := range recorded {
		r.outbox.Append(gateways.ToPublished(e))
	}
	r.mu.Unlock()
	if len(recorded) > 0 {
		r.afterCommit(ctx)
	}
	return nil
}

func (r *OrderRepository) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.byID)
}
