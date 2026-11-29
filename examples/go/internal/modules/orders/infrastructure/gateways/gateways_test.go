package gateways

import (
	"context"
	"encoding/json"
	"testing"

	customersinput "example.com/shop/internal/modules/customers/application/ports/input"
	"example.com/shop/internal/modules/orders/application/ports/published"
	"example.com/shop/internal/modules/orders/domain/events"
)

// Only the customers module's INPUT port is faked — never its domain or infrastructure.
type fakeGetCustomer map[string]bool

func (f fakeGetCustomer) Execute(_ context.Context, id string) (*customersinput.CustomerView, error) {
	if f[id] {
		return &customersinput.CustomerView{ID: id}, nil
	}
	return nil, nil
}

func TestCustomerLookupTranslatesTheAnswerIntoABoolean(t *testing.T) {
	g := NewCustomerLookupGateway(fakeGetCustomer{"c-1": true})
	if ok, _ := g.Exists(context.Background(), "c-1"); !ok {
		t.Fatal("c-1 should exist")
	}
	if ok, _ := g.Exists(context.Background(), "ghost"); ok {
		t.Fatal("ghost should not exist")
	}
}

func TestToPublishedMapsTheDomainEventToThePublishedContractAndThePayloadDecodesBack(t *testing.T) {
	contract := ToPublished(events.OrderPlaced{Type: "OrderPlaced", OrderID: "o-1", CustomerID: "c-1", TotalCents: 2500})
	if contract != (published.OrderPlacedV1{OrderID: "o-1", CustomerID: "c-1", TotalCents: 2500}) || contract.EventType() != "orders.order-placed.v1" {
		t.Fatalf("got %+v", contract)
	}
	payload, _ := json.Marshal(contract)
	if decoded, err := fromPayload(contract.EventType(), payload); err != nil || decoded != contract {
		t.Fatalf("decoded %+v, %v", decoded, err)
	}
	if _, err := fromPayload("orders.unknown.v1", payload); err == nil {
		t.Fatal("an unknown type must not decode")
	}
}
