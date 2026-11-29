package interactors

import (
	"context"

	"example.com/shop/internal/modules/loyalty/application/ports/output"
	"example.com/shop/internal/modules/loyalty/domain"
)

type AwardWelcomeBonusRequest struct {
	CustomerID string
}

// AwardWelcomeBonus gives a new customer domain.WelcomePoints, once. Like AwardPoints, it knows nothing of how it is
// called: the subscriber in infrastructure translates customers' event into this request.
type AwardWelcomeBonus struct{ awards output.AwardRepository }

func NewAwardWelcomeBonus(awards output.AwardRepository) *AwardWelcomeBonus {
	return &AwardWelcomeBonus{awards: awards}
}

func (uc *AwardWelcomeBonus) Execute(ctx context.Context, req AwardWelcomeBonusRequest) (AwardPointsResponse, error) {
	award, err := domain.NewWelcomeAward(req.CustomerID)
	if err != nil {
		return AwardPointsResponse{}, err
	}
	awarded, err := uc.awards.Add(ctx, award) // idempotent: one welcome per customer
	if err != nil {
		return AwardPointsResponse{}, err
	}
	return AwardPointsResponse{Awarded: awarded, Points: award.Points()}, nil
}
