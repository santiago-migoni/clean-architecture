// Package events holds the orders module's domain events: plain, immutable data about something the
// business cares about. OrderPlaced exists because other modules react to placed orders (loyalty awards points; an
// audit log records them), and the use case must not know who. The Order records it when it is created; the
// repository stores it in orders' outbox with the order, and the infrastructure maps it to the published contract
// (application/ports/published). It imports nothing: the entity imports it, not the other way round.
package events

const OrderPlacedType = "OrderPlaced"

type OrderPlaced struct {
	Type       string `json:"type"`
	OrderID    string `json:"orderId"`
	CustomerID string `json:"customerId"`
	TotalCents int    `json:"totalCents"`
}
