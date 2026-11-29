package domain

import "strings"

// Source is what a customer earned points for. With the source id it names the award: one award per source.
type Source string

const (
	SourceOrder   Source = "ORDER"   // the source id is the order's id
	SourceWelcome Source = "WELCOME" // the source id is the customer's id: one welcome bonus per customer
)

// WelcomePoints is what a new customer gets once, on registration. A Critical Business Rule.
const WelcomePoints = 10

// PointsAward is the points a customer earned for one thing. The order and the customer belong to other modules:
// they are referenced by id only, and loyalty keeps its own copy of the one number it needs (the total).
type PointsAward struct {
	source     Source
	sourceID   string
	customerID string
	points     int
}

// NewPointsAwardForOrder applies the Critical Business Rule: one point per whole dollar spent.
func NewPointsAwardForOrder(orderID, customerID string, totalCents int) (*PointsAward, error) {
	if totalCents < 0 {
		return nil, &InvalidPointsAwardError{Reason: ReasonInvalidTotal, Detail: "an order total must not be negative"}
	}
	return ReconstitutePointsAward(SourceOrder, orderID, customerID, totalCents/100)
}

// NewWelcomeAward is the welcome bonus of a new customer: WelcomePoints, once per customer.
func NewWelcomeAward(customerID string) (*PointsAward, error) {
	return ReconstitutePointsAward(SourceWelcome, customerID, customerID, WelcomePoints)
}

// ReconstitutePointsAward rebuilds an award from persistence: the same invariants.
func ReconstitutePointsAward(source Source, sourceID, customerID string, points int) (*PointsAward, error) {
	switch {
	case source != SourceOrder && source != SourceWelcome:
		return nil, &InvalidPointsAwardError{Reason: ReasonInvalidSource, Detail: "an award is for an order or a welcome"}
	case strings.TrimSpace(sourceID) == "":
		return nil, &InvalidPointsAwardError{Reason: ReasonSourceRequired, Detail: "an award must reference what it is for"}
	case strings.TrimSpace(customerID) == "":
		return nil, &InvalidPointsAwardError{Reason: ReasonCustomerRequired, Detail: "an award must reference a customer"}
	case points < 0:
		return nil, &InvalidPointsAwardError{Reason: ReasonInvalidTotal, Detail: "points must not be negative"}
	}
	return &PointsAward{source: source, sourceID: sourceID, customerID: customerID, points: points}, nil
}

func (a *PointsAward) Source() Source     { return a.source }
func (a *PointsAward) SourceID() string   { return a.sourceID }
func (a *PointsAward) CustomerID() string { return a.customerID }
func (a *PointsAward) Points() int        { return a.points }
