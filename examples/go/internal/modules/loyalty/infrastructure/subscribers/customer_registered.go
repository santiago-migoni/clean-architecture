package subscribers

import (
	"context"

	customerspublished "example.com/shop/internal/modules/customers/application/ports/published"
	"example.com/shop/internal/modules/loyalty/application/interactors"
)

type AwardWelcomeBonusUseCase interface {
	Execute(ctx context.Context, req interactors.AwardWelcomeBonusRequest) (interactors.AwardPointsResponse, error)
}

// CustomerRegistered gives a new customer the welcome bonus. Customers never knows that loyalty exists. The use case
// is idempotent, so an event delivered twice (the outbox delivers at least once) counts once.
type CustomerRegistered struct{ awardWelcomeBonus AwardWelcomeBonusUseCase }

func NewCustomerRegistered(awardWelcomeBonus AwardWelcomeBonusUseCase) *CustomerRegistered {
	return &CustomerRegistered{awardWelcomeBonus: awardWelcomeBonus}
}

func (s *CustomerRegistered) Handle(ctx context.Context, e customerspublished.CustomerRegisteredV1) error {
	_, err := s.awardWelcomeBonus.Execute(ctx, interactors.AwardWelcomeBonusRequest{CustomerID: e.CustomerID})
	return err
}
