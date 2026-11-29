// Package events holds the customers module's domain events. CustomerRegistered exists because other modules react
// to a new customer (loyalty gives a welcome bonus), and the use case must not know who. The Customer records it when
// it is registered; the repository stores it in customers' outbox with the customer. It imports nothing.
package events

const CustomerRegisteredType = "CustomerRegistered"

type CustomerRegistered struct {
	Type       string `json:"type"`
	CustomerID string `json:"customerId"`
}
