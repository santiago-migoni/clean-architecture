//go:build integration

package gateways_test

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"testing"

	_ "modernc.org/sqlite" // the test opens its own database; production registers the driver in platform/db

	"example.com/shop/internal/modules/customers/application/interactors"
	"example.com/shop/internal/modules/customers/application/ports/output"
	"example.com/shop/internal/modules/customers/application/ports/published"
	"example.com/shop/internal/modules/customers/domain"
	"example.com/shop/internal/modules/customers/infrastructure/gateways"
	"example.com/shop/internal/modules/customers/infrastructure/gateways/inmemory"
)

// An external test package: inmemory imports gateways, so a test inside gateways could not import inmemory.

func openDB(t *testing.T) *sql.DB {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1) // one connection: an in-memory database lives in its connection
	files, _ := fs.Glob(gateways.Migrations, "migrations/*.sql")
	for _, file := range files {
		migration, _ := fs.ReadFile(gateways.Migrations, file)
		if _, err := db.Exec(string(migration)); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func sqlRepository(t *testing.T) output.CustomerRepository {
	return gateways.NewSQLCustomerRepository(openDB(t), nil)
}

// The same scenarios against the SQL and the in-memory repository: both honour the port's contract.
func TestCustomerRepositoryContract(t *testing.T) {
	implementations := map[string]func(*testing.T) output.CustomerRepository{
		"sql":       sqlRepository,
		"in-memory": func(*testing.T) output.CustomerRepository { return inmemory.NewCustomerRepository(nil, nil) },
	}
	for name, newRepo := range implementations {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := newRepo(t)
			ada, _ := domain.NewCustomer("c-1", "Ada", "ada@example.com")
			renamed, _ := domain.NewCustomer("c-1", "Ada L.", "ada@example.com")
			other, _ := domain.NewCustomer("c-2", "Other", "ada@example.com")
			if err := repo.Save(ctx, ada); err != nil {
				t.Fatal(err)
			}
			if err := repo.Save(ctx, renamed); err != nil { // an upsert by id is not a conflict
				t.Fatal(err)
			}
			var conflict *interactors.EmailAlreadyRegisteredError
			if err := repo.Save(ctx, other); !errors.As(err, &conflict) {
				t.Fatalf("want EmailAlreadyRegisteredError, got %v", err)
			}
			if got, _ := repo.FindByID(ctx, "c-1"); got == nil || got.Name() != "Ada L." {
				t.Fatalf("the first customer did not survive: %+v", got) // INSERT OR REPLACE would have deleted it
			}
			if got, err := repo.FindByID(ctx, "missing"); got != nil || err != nil {
				t.Fatalf("missing id: got %+v, %v", got, err)
			}
		})
	}
}

func TestSaveWritesTheCustomerAndItsEventToTheOutboxThenRunsAfterCommit(t *testing.T) {
	ctx, db := context.Background(), openDB(t)
	committed := 0
	repo, outbox := gateways.NewSQLCustomerRepository(db, func(context.Context) { committed++ }), gateways.NewSQLCustomerOutbox(db)
	ada, _ := domain.NewCustomer("c-1", "Ada", "ada@example.com")
	if err := repo.Save(ctx, ada); err != nil {
		t.Fatal(err)
	}
	pending, err := outbox.Pending(ctx, 10)
	if err != nil || len(pending) != 1 || pending[0].Event != (published.CustomerRegisteredV1{CustomerID: "c-1"}) || committed != 1 {
		t.Fatalf("pending %+v, %v, afterCommit ran %d times", pending, err, committed)
	}
	_ = outbox.MarkFailed(ctx, pending[0].ID, "loyalty is down", false)
	if again, _ := outbox.Pending(ctx, 10); len(again) != 1 || again[0].Attempts != 1 {
		t.Fatalf("a failed row stays pending with one more attempt: %+v", again)
	}
	_ = outbox.MarkPublished(ctx, pending[0].ID)
	if left, _ := outbox.Pending(ctx, 10); len(left) != 0 {
		t.Fatalf("a published row leaves the queue: %+v", left)
	}
}

func TestADuplicateEmailStoresNeitherTheCustomerNorItsEvent(t *testing.T) {
	ctx, db := context.Background(), openDB(t)
	repo, outbox := gateways.NewSQLCustomerRepository(db, nil), gateways.NewSQLCustomerOutbox(db)
	ada, _ := domain.NewCustomer("c-1", "Ada", "ada@example.com")
	other, _ := domain.NewCustomer("c-2", "Other", "ada@example.com")
	_ = repo.Save(ctx, ada)
	if err := repo.Save(ctx, other); err == nil {
		t.Fatal("want the conflict")
	}
	if pending, _ := outbox.Pending(ctx, 10); len(pending) != 1 {
		t.Fatalf("want only Ada's event, got %+v", pending)
	}
}

func TestIfTheOutboxCannotBeWrittenTheCustomerIsNotStoredEither(t *testing.T) {
	ctx, db := context.Background(), openDB(t)
	repo := gateways.NewSQLCustomerRepository(db, nil)
	if _, err := db.Exec("DROP TABLE customers_outbox"); err != nil {
		t.Fatal(err)
	}
	ada, _ := domain.NewCustomer("c-1", "Ada", "ada@example.com")
	if err := repo.Save(ctx, ada); err == nil {
		t.Fatal("want the outbox failure back")
	}
	if found, _ := repo.FindByID(ctx, "c-1"); found != nil {
		t.Fatalf("the customer was stored without its event: %+v", found)
	}
}
