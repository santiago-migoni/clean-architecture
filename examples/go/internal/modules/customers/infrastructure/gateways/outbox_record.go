package gateways

// Event is any of customers' published contracts: each names itself.
type Event interface{ EventType() string }

// OutboxRecord is one pending row of customers' outbox, decoded back to its published contract. The relay in
// platform/events reads it through bootstrap: this package never imports platform.
type OutboxRecord struct {
	ID       int64
	Event    Event
	Attempts int // failed attempts so far
}
