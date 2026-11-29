package gateways

import (
	"encoding/json"
	"fmt"

	"example.com/shop/internal/modules/customers/application/ports/published"
	"example.com/shop/internal/modules/customers/domain/events"
)

// ToPublished maps customers' domain event (its own vocabulary) to its published contract (what other modules may
// rely on). Pure: both repositories call it when they write the outbox, so the SQL and the in-memory gateways
// publish exactly the same thing.
func ToPublished(e events.CustomerRegistered) published.CustomerRegisteredV1 {
	return published.CustomerRegisteredV1{CustomerID: e.CustomerID}
}

// fromPayload decodes an outbox row back to the contract it was written from.
func fromPayload(eventType string, payload []byte) (Event, error) {
	switch eventType {
	case published.CustomerRegisteredV1Type:
		var e published.CustomerRegisteredV1
		err := json.Unmarshal(payload, &e)
		return e, err
	}
	return nil, fmt.Errorf("customers outbox: unknown event type %q", eventType)
}
