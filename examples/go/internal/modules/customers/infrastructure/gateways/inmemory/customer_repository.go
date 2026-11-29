// Package inmemory: non-production gateways, with the same contract as the SQL ones (including the conflict and
// the outbox).
package inmemory

import (
	"context"
	"sync"

	"example.com/shop/internal/modules/customers/application/interactors"
	"example.com/shop/internal/modules/customers/application/ports/output"
	"example.com/shop/internal/modules/customers/domain"
	"example.com/shop/internal/modules/customers/infrastructure/gateways"
)

type CustomerRepository struct {
	mu          sync.Mutex
	byID        map[string]*domain.Customer
	outbox      *Outbox
	afterCommit func(context.Context)
}

var _ output.CustomerRepository = (*CustomerRepository)(nil)

// NewCustomerRepository: a nil outbox gets a fresh one, a nil afterCommit does nothing.
func NewCustomerRepository(outbox *Outbox, afterCommit func(context.Context)) *CustomerRepository {
	if outbox == nil {
		outbox = NewOutbox()
	}
	if afterCommit == nil {
		afterCommit = func(context.Context) {}
	}
	return &CustomerRepository{byID: map[string]*domain.Customer{}, outbox: outbox, afterCommit: afterCommit}
}

func (r *CustomerRepository) FindByID(_ context.Context, id string) (*domain.Customer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.byID[id], nil
}

func (r *CustomerRepository) Save(ctx context.Context, c *domain.Customer) error {
	recorded := c.PullEvents() // pulled even when the save fails, like the SQL repository
	r.mu.Lock()
	for _, other := range r.byID {
		if other.ID() != c.ID() && other.Email() == c.Email() {
			r.mu.Unlock()
			return &interactors.EmailAlreadyRegisteredError{Email: c.Email()}
		}
	}
	r.byID[c.ID()] = c
	for _, e := range recorded {
		r.outbox.Append(gateways.ToPublished(e))
	}
	r.mu.Unlock()
	if len(recorded) > 0 {
		r.afterCommit(ctx)
	}
	return nil
}
