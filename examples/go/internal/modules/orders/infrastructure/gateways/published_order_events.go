package gateways

import (
	"encoding/json"
	"fmt"

	"example.com/shop/internal/modules/orders/application/ports/published"
	"example.com/shop/internal/modules/orders/domain/events"
)

// ToPublished maps orders' domain event (its own vocabulary) to its published contract (what other modules may rely
// on). Pure: both repositories call it when they write the outbox, so the SQL and the in-memory gateways publish
// exactly the same thing.
func ToPublished(e events.OrderPlaced) published.OrderPlacedV1 {
	return published.OrderPlacedV1{OrderID: e.OrderID, CustomerID: e.CustomerID, TotalCents: e.TotalCents}
}

// fromPayload decodes an outbox row back to the contract it was written from.
func fromPayload(eventType string, payload []byte) (Event, error) {
	switch eventType {
	case published.OrderPlacedV1Type:
		var e published.OrderPlacedV1
		err := json.Unmarshal(payload, &e)
		return e, err
	}
	return nil, fmt.Errorf("orders outbox: unknown event type %q", eventType)
}
