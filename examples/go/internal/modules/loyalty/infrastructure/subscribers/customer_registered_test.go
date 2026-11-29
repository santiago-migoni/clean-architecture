package subscribers

import (
	"context"
	"testing"

	customerspublished "example.com/shop/internal/modules/customers/application/ports/published"
	"example.com/shop/internal/modules/loyalty/application/interactors"
)

type recordingWelcome struct {
	requests []interactors.AwardWelcomeBonusRequest
}

func (r *recordingWelcome) Execute(_ context.Context, req interactors.AwardWelcomeBonusRequest) (interactors.AwardPointsResponse, error) {
	r.requests = append(r.requests, req)
	return interactors.AwardPointsResponse{}, nil
}

func TestTranslatesCustomersEventIntoLoyaltysOwnRequest(t *testing.T) {
	useCase := &recordingWelcome{}
	_ = NewCustomerRegistered(useCase).Handle(context.Background(), customerspublished.CustomerRegisteredV1{CustomerID: "c-1"})
	if len(useCase.requests) != 1 || useCase.requests[0] != (interactors.AwardWelcomeBonusRequest{CustomerID: "c-1"}) {
		t.Fatalf("got %+v", useCase.requests)
	}
}
