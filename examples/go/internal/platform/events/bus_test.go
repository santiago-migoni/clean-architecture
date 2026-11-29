package events

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

type event string

func (e event) EventType() string { return string(e) }

const placed, other = event("orders.order-placed.v1"), event("customers.customer-registered.v1")

func TestDeliversToTheSubscribersOfItsTypeInOrderAndToEveryCatchAllSubscriber(t *testing.T) {
	bus := NewBus()
	var seen []string
	record := func(s string) Handler {
		return func(_ context.Context, e Event) error { seen = append(seen, s+e.EventType()); return nil }
	}
	bus.Subscribe(placed.EventType(), record("first:"))
	bus.Subscribe(placed.EventType(), record("second:"))
	bus.SubscribeAll(record("all:"))
	if err := bus.Publish(context.Background(), placed); err != nil {
		t.Fatal(err)
	}
	_ = bus.Publish(context.Background(), other)
	want := []string{"first:" + string(placed), "second:" + string(placed), "all:" + string(placed), "all:" + string(other)}
	if !slices.Equal(seen, want) {
		t.Fatalf("got %v", seen)
	}
}

func TestAFailingSubscriberNeverStopsTheOthersAndEveryFailureIsReturned(t *testing.T) {
	bus := NewBus()
	boom := errors.New("loyalty is down")
	after := 0
	bus.Subscribe(placed.EventType(), func(context.Context, Event) error { return boom })
	bus.Subscribe(placed.EventType(), func(context.Context, Event) error { panic("a bug") })
	bus.Subscribe(placed.EventType(), func(context.Context, Event) error { after++; return nil })
	err := bus.Publish(context.Background(), placed)
	if after != 1 || !errors.Is(err, boom) || !strings.Contains(err.Error(), "2 subscriber(s) failed") || !strings.Contains(err.Error(), "a bug") {
		t.Fatalf("err %v, after %d", err, after)
	}
}
