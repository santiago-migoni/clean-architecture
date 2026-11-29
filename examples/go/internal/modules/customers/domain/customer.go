// Package domain holds the customers module's enterprise business rules. It imports only internal/shared.
package domain

import (
	"regexp"
	"strings"

	"example.com/shop/internal/modules/customers/domain/events"
)

var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

type Customer struct {
	id     string
	name   string
	email  string
	events []events.CustomerRegistered // recorded and not yet stored: the repository writes them to customers' outbox
}

// NewCustomer normalises the name and the email, then enforces the invariants. A new customer is a registration:
// it records CustomerRegistered.
func NewCustomer(id, name, email string) (*Customer, error) {
	c, err := ReconstituteCustomer(id, strings.TrimSpace(name), strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		return nil, err
	}
	c.events = append(c.events, events.CustomerRegistered{Type: events.CustomerRegisteredType, CustomerID: c.id})
	return c, nil
}

// ReconstituteCustomer rebuilds a customer from persistence: the same invariants, no normalisation, no events.
func ReconstituteCustomer(id, name, email string) (*Customer, error) {
	if name == "" {
		return nil, &InvalidCustomerError{Reason: ReasonNameRequired, Detail: "Customer name must not be empty"}
	}
	if !emailPattern.MatchString(email) {
		return nil, &InvalidCustomerError{Reason: ReasonInvalidEmail, Detail: "Customer email is not valid"}
	}
	return &Customer{id: id, name: name, email: email}, nil
}

// PullEvents returns the events recorded since the last call, oldest first, and forgets them: they are handed
// over once, to the repository that stores them with the customer.
func (c *Customer) PullEvents() []events.CustomerRegistered {
	pulled := c.events
	c.events = nil
	return pulled
}

func (c *Customer) ID() string    { return c.id }
func (c *Customer) Name() string  { return c.name }
func (c *Customer) Email() string { return c.email }
