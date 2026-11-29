//go:build integration

package gateways

import (
	"context"
	"database/sql"
	"io/fs"
	"testing"

	_ "modernc.org/sqlite" // the test opens its own database; production registers the driver in platform/db

	"example.com/shop/internal/modules/orders/application/ports/published"
	"example.com/shop/internal/modules/orders/domain"
)

func openDB(t *testing.T) *sql.DB {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	files, _ := fs.Glob(Migrations, "migrations/*.sql")
	for _, file := range files {
		migration, _ := fs.ReadFile(Migrations, file)
		if _, err := db.Exec(string(migration)); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestRoundTripsAnOrderAndReplacesItsLinesOnSave(t *testing.T) {
	ctx := context.Background()
	repo := NewSQLOrderRepository(openDB(t), nil)
	first, _ := domain.NewOrder("o-1", "c-1", []domain.Line{{ProductID: "p1", Quantity: 2, UnitPriceCents: 1000}, {ProductID: "p2", Quantity: 1, UnitPriceCents: 250}})
	if err := repo.Save(ctx, first); err != nil {
		t.Fatal(err)
	}
	found, err := repo.FindByID(ctx, "o-1")
	if err != nil || found.TotalCents() != 2250 || found.Lines()[0].ProductID != "p1" {
		t.Fatalf("got %+v, %v", found, err)
	}
	second, _ := domain.NewOrder("o-1", "c-1", []domain.Line{{ProductID: "p3", Quantity: 1, UnitPriceCents: 100}})
	_ = repo.Save(ctx, second)
	if found, _ := repo.FindByID(ctx, "o-1"); len(found.Lines()) != 1 || found.Lines()[0].ProductID != "p3" {
		t.Fatalf("lines were not replaced: %+v", found.Lines())
	}
	if missing, err := repo.FindByID(ctx, "missing"); missing != nil || err != nil {
		t.Fatalf("missing id: %+v, %v", missing, err)
	}
}

func TestSaveWritesTheOrderAndItsEventToTheOutboxThenRunsAfterCommit(t *testing.T) {
	ctx, db := context.Background(), openDB(t)
	committed := 0
	repo, outbox := NewSQLOrderRepository(db, func(context.Context) { committed++ }), NewSQLOrderOutbox(db)
	order, _ := domain.NewOrder("o-1", "c-1", []domain.Line{{ProductID: "p1", Quantity: 1, UnitPriceCents: 1750}})
	if err := repo.Save(ctx, order); err != nil {
		t.Fatal(err)
	}
	pending, err := outbox.Pending(ctx, 10)
	want := published.OrderPlacedV1{OrderID: "o-1", CustomerID: "c-1", TotalCents: 1750}
	if err != nil || len(pending) != 1 || pending[0].Event != want || pending[0].Attempts != 0 || committed != 1 {
		t.Fatalf("pending %+v, %v, afterCommit ran %d times", pending, err, committed)
	}
	_ = repo.Save(ctx, order) // saved again: no new event, nothing to drain
	if pending, _ := outbox.Pending(ctx, 10); len(pending) != 1 || committed != 1 {
		t.Fatalf("a second save wrote %d rows, afterCommit ran %d times", len(pending), committed)
	}
}

func TestIfTheOutboxCannotBeWrittenTheOrderIsNotStoredEither(t *testing.T) {
	ctx, db := context.Background(), openDB(t)
	committed := false
	repo := NewSQLOrderRepository(db, func(context.Context) { committed = true })
	if _, err := db.Exec("DROP TABLE orders_outbox"); err != nil {
		t.Fatal(err)
	}
	order, _ := domain.NewOrder("o-1", "c-1", []domain.Line{{ProductID: "p1", Quantity: 1, UnitPriceCents: 100}})
	if err := repo.Save(ctx, order); err == nil {
		t.Fatal("want the outbox failure back")
	}
	if found, _ := repo.FindByID(ctx, "o-1"); found != nil || committed {
		t.Fatalf("the order was stored without its event: %+v, afterCommit %v", found, committed)
	}
}

func TestTheOutboxMarksRowsPublishedOrFailedAndGivesUpForGood(t *testing.T) {
	ctx, db := context.Background(), openDB(t)
	repo, outbox := NewSQLOrderRepository(db, nil), NewSQLOrderOutbox(db)
	for _, id := range []string{"o-1", "o-2", "o-3"} {
		order, _ := domain.NewOrder(id, "c-1", []domain.Line{{ProductID: "p1", Quantity: 1, UnitPriceCents: 100}})
		_ = repo.Save(ctx, order)
	}
	pending, _ := outbox.Pending(ctx, 10)
	if len(pending) != 3 || pending[0].ID >= pending[1].ID || pending[1].ID >= pending[2].ID {
		t.Fatalf("want three rows in id order, got %+v", pending)
	}
	_ = outbox.MarkPublished(ctx, pending[0].ID)
	_ = outbox.MarkFailed(ctx, pending[1].ID, "loyalty is down", false)
	_ = outbox.MarkFailed(ctx, pending[2].ID, "loyalty is down", true)
	left, _ := outbox.Pending(ctx, 10)
	if len(left) != 1 || left[0].ID != pending[1].ID || left[0].Attempts != 1 {
		t.Fatalf("got %+v", left)
	}
	var lastError string
	_ = db.QueryRow("SELECT last_error FROM orders_outbox WHERE id = ?", pending[2].ID).Scan(&lastError)
	if lastError != "loyalty is down" {
		t.Fatalf("a given-up row keeps its error, got %q", lastError)
	}
	if limited, _ := outbox.Pending(ctx, 0); len(limited) != 0 {
		t.Fatalf("limit ignored: %+v", limited)
	}
}
