package events

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
)

// store is an OutboxStore in memory, as each module's store behaves.
type store struct {
	rows []*row
	fail error // Pending fails with it
}

type row struct {
	OutboxRecord
	published, gaveUp bool
	lastError         string
}

func newStore(evs ...Event) *store {
	s := &store{}
	for i, e := range evs {
		s.rows = append(s.rows, &row{OutboxRecord: OutboxRecord{ID: int64(i + 1), Event: e}})
	}
	return s
}

func (s *store) Pending(_ context.Context, limit int) ([]OutboxRecord, error) {
	var out []OutboxRecord
	for _, r := range s.rows {
		if !r.published && !r.gaveUp && len(out) < limit {
			out = append(out, r.OutboxRecord)
		}
	}
	return out, s.fail
}
func (s *store) MarkPublished(_ context.Context, id int64) error {
	s.rows[id-1].published = true
	return nil
}
func (s *store) MarkFailed(_ context.Context, id int64, reason string, giveUp bool) error {
	r := s.rows[id-1]
	r.Attempts++
	r.lastError, r.gaveUp = reason, giveUp
	return nil
}

// bus records what it delivers and fails while failing[type] > 0, once per publish.
type bus struct {
	delivered []string
	failing   map[string]int
	onPublish func()
}

func (b *bus) Publish(_ context.Context, e Event) error {
	if b.onPublish != nil {
		b.onPublish()
	}
	if b.failing[e.EventType()] > 0 {
		b.failing[e.EventType()]--
		return fmt.Errorf("subscriber failed on %s", e.EventType())
	}
	b.delivered = append(b.delivered, e.EventType())
	return nil
}

type report struct {
	event  Event
	gaveUp bool
}

func relay(b *bus, maxAttempts int, stores ...OutboxStore) (*Relay, *[]report) {
	reports := &[]report{}
	return NewRelay(stores, b, maxAttempts, func(_ error, e Event, gaveUp bool) {
		*reports = append(*reports, report{e, gaveUp})
	}), reports
}

func TestPublishesEveryOutboxInIdOrderAndMarksThemPublished(t *testing.T) {
	b := &bus{}
	customers, orders := newStore(event("c1"), event("c2")), newStore(event("o1"))
	r, reports := relay(b, 3, customers, orders)
	r.Drain(context.Background())
	if !slices.Equal(b.delivered, []string{"c1", "c2", "o1"}) || len(*reports) != 0 {
		t.Fatalf("delivered %v, reports %v", b.delivered, *reports)
	}
	if p, _ := customers.Pending(context.Background(), 10); len(p) != 0 {
		t.Fatalf("still pending: %v", p)
	}
	r.Drain(context.Background())
	if len(b.delivered) != 3 {
		t.Fatalf("a published row was delivered again: %v", b.delivered)
	}
}

func TestAFailedEventStaysWithOneMoreAttemptHoldsBackItsOutboxAndIsRetriedOnTheNextDrain(t *testing.T) {
	b := &bus{failing: map[string]int{"o1": 1}}
	orders, customers := newStore(event("o1"), event("o2")), newStore(event("c1"))
	r, reports := relay(b, 3, orders, customers)
	r.Drain(context.Background())
	if !slices.Equal(b.delivered, []string{"c1"}) || orders.rows[0].Attempts != 1 || orders.rows[0].lastError != "subscriber failed on o1" {
		t.Fatalf("delivered %v, rows %+v", b.delivered, orders.rows[0])
	}
	if len(*reports) != 1 || (*reports)[0] != (report{event("o1"), false}) {
		t.Fatalf("reports %v", *reports)
	}
	r.Drain(context.Background())
	if !slices.Equal(b.delivered, []string{"c1", "o1", "o2"}) {
		t.Fatalf("after the retry: %v", b.delivered)
	}
}

func TestGivesUpAtMaxAttemptsReportsItAndGoesOnWithTheNextEvent(t *testing.T) {
	b := &bus{failing: map[string]int{"o1": 99}}
	orders := newStore(event("o1"), event("o2"))
	r, reports := relay(b, 3, orders)
	for range 3 {
		r.Drain(context.Background())
	}
	if !orders.rows[0].gaveUp || orders.rows[0].Attempts != 3 || !slices.Equal(b.delivered, []string{"o2"}) {
		t.Fatalf("row %+v, delivered %v", orders.rows[0], b.delivered)
	}
	if got := *reports; len(got) != 3 || got[0].gaveUp || got[1].gaveUp || !got[2].gaveUp {
		t.Fatalf("reports %v", got)
	}
	r.Drain(context.Background())
	if len(*reports) != 3 {
		t.Fatal("a given-up event is not retried")
	}
}

func TestAnOutboxThatCannotBeReadIsReportedAndTheOthersAreStillDrained(t *testing.T) {
	b := &bus{}
	broken, orders := newStore(), newStore(event("o1"))
	broken.fail = errors.New("database is locked")
	r, reports := relay(b, 3, broken, orders)
	r.Drain(context.Background())
	if !slices.Equal(b.delivered, []string{"o1"}) || len(*reports) != 1 || (*reports)[0].event != nil {
		t.Fatalf("delivered %v, reports %v", b.delivered, *reports)
	}
}

func TestADrainAskedForDuringADrainIsNotNestedButTheRunningOneGoesRoundAgain(t *testing.T) {
	b := &bus{}
	orders := newStore(event("o1"))
	r, _ := relay(b, 3, orders)
	b.onPublish = func() {
		if len(orders.rows) == 1 { // a subscriber's save commits a new event and asks for a drain
			orders.rows = append(orders.rows, &row{OutboxRecord: OutboxRecord{ID: 2, Event: event("o2")}})
			r.Drain(context.Background())
		}
	}
	r.Drain(context.Background())
	if !slices.Equal(b.delivered, []string{"o1", "o2"}) {
		t.Fatalf("delivered %v", b.delivered)
	}
}
