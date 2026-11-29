// Package published holds the customers module's PUBLISHED CONTRACTS (integration events): what customers announces
// to other modules. Part of the module's public surface, like application/ports/input. Plain, versioned data: it
// imports nothing. It carries the id only: a name or an email is personal data, and an event is copied to every
// subscriber and kept in an outbox; a subscriber that needs more asks customers through its input port.
package published

const CustomerRegisteredV1Type = "customers.customer-registered.v1"

type CustomerRegisteredV1 struct {
	CustomerID string `json:"customerId"`
}

// EventType names the event on the bus.
func (CustomerRegisteredV1) EventType() string { return CustomerRegisteredV1Type }
