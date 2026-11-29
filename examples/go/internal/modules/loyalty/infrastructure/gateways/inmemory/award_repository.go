// Package inmemory: non-production gateways for the test composition root and the use case tests.
package inmemory

import (
	"context"
	"sync"

	"example.com/shop/internal/modules/loyalty/application/ports/output"
	"example.com/shop/internal/modules/loyalty/domain"
)

type AwardRepository struct {
	mu       sync.Mutex
	bySource map[source]*domain.PointsAward
}

type source struct {
	kind domain.Source
	id   string
}

var _ output.AwardRepository = (*AwardRepository)(nil)

func NewAwardRepository() *AwardRepository {
	return &AwardRepository{bySource: map[source]*domain.PointsAward{}}
}

func (r *AwardRepository) Add(_ context.Context, a *domain.PointsAward) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := source{a.Source(), a.SourceID()}
	if _, ok := r.bySource[key]; ok {
		return false, nil
	}
	r.bySource[key] = a
	return true, nil
}

func (r *AwardRepository) PointsOf(_ context.Context, customerID string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	total := 0
	for _, a := range r.bySource {
		if a.CustomerID() == customerID {
			total += a.Points()
		}
	}
	return total, nil
}
