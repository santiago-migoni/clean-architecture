package domain

import (
	"errors"
	"testing"

	"example.com/shop/internal/shared"
)

func TestOnePointPerWholeDollar(t *testing.T) {
	for cents, points := range map[int]int{0: 0, 99: 0, 100: 1, 1750: 17, 123456: 1234} {
		if a, err := NewPointsAwardForOrder("o-1", "c-1", cents); err != nil || a.Points() != points {
			t.Errorf("%d cents: got %v %v, want %d points", cents, a, err, points)
		}
	}
}

func TestAnInvalidAwardIsRejectedWithAStableReason(t *testing.T) {
	for _, tc := range []struct {
		orderID, customerID string
		cents               int
		reason              InvalidPointsAwardReason
	}{
		{"", "c-1", 100, ReasonSourceRequired},
		{"o-1", " ", 100, ReasonCustomerRequired},
		{"o-1", "c-1", -1, ReasonInvalidTotal},
	} {
		_, err := NewPointsAwardForOrder(tc.orderID, tc.customerID, tc.cents)
		var invalid *InvalidPointsAwardError
		if !errors.As(err, &invalid) || invalid.Reason != tc.reason || !errors.Is(err, shared.ErrBusinessRule) {
			t.Errorf("%+v: got %v", tc, err)
		}
	}
}

func TestAWelcomeAwardIsWelcomePointsNamedByTheCustomer(t *testing.T) {
	a, err := NewWelcomeAward("c-1")
	if err != nil || a.Source() != SourceWelcome || a.SourceID() != "c-1" || a.CustomerID() != "c-1" || a.Points() != WelcomePoints || WelcomePoints != 10 {
		t.Fatalf("got %+v, %v", a, err)
	}
	if _, err := NewWelcomeAward(" "); !errors.Is(err, ErrInvalidPointsAward) {
		t.Fatalf("a welcome needs a customer, got %v", err)
	}
}

func TestAnAwardFromPersistenceMustHaveAKnownSource(t *testing.T) {
	var invalid *InvalidPointsAwardError
	if _, err := ReconstitutePointsAward("REFERRAL", "x", "c-1", 5); !errors.As(err, &invalid) || invalid.Reason != ReasonInvalidSource {
		t.Fatalf("got %v", err)
	}
}
