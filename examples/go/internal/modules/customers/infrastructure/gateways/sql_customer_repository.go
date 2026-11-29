// Package gateways implements the customers module's ports against SQL, with its outbox. The *sql.DB is created in
// internal/platform/db and injected by internal/bootstrap, with the afterCommit hook: this package never imports
// platform.
package gateways

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"strings"

	"example.com/shop/internal/modules/customers/application/interactors"
	"example.com/shop/internal/modules/customers/application/ports/output"
	"example.com/shop/internal/modules/customers/domain"
	"example.com/shop/internal/modules/customers/domain/events"
)

// Migrations are this module's schema; bootstrap hands them to the runner in platform/db.
//
//go:embed migrations/*.sql
var Migrations embed.FS

var (
	//go:embed queries/find_customer.sql
	findCustomer string
	//go:embed queries/upsert_customer.sql
	upsertCustomer string
	//go:embed queries/insert_outbox.sql
	insertOutbox string
)

// customerRow is the persistence model: the row shape, separate from the entity.
type customerRow struct{ id, name, email string }

func toDomain(r customerRow) (*domain.Customer, error) {
	return domain.ReconstituteCustomer(r.id, r.name, r.email) // re-validated, no creation-time effects
}

type SQLCustomerRepository struct {
	db          *sql.DB
	afterCommit func(context.Context)
}

var _ output.CustomerRepository = (*SQLCustomerRepository)(nil)

// NewSQLCustomerRepository: afterCommit runs once a customer and its events are stored. bootstrap passes the relay's
// drain, so the events are published right away; if that fails they wait in the outbox for the next drain. It never
// fails the save. nil means nothing to run.
func NewSQLCustomerRepository(db *sql.DB, afterCommit func(context.Context)) *SQLCustomerRepository {
	if afterCommit == nil {
		afterCommit = func(context.Context) {}
	}
	return &SQLCustomerRepository{db: db, afterCommit: afterCommit}
}

func (r *SQLCustomerRepository) FindByID(ctx context.Context, id string) (*domain.Customer, error) {
	var row customerRow
	err := r.db.QueryRowContext(ctx, findCustomer, id).Scan(&row.id, &row.name, &row.email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toDomain(row)
}

// Save upserts the customer and writes one outbox row per recorded event, in one transaction.
func (r *SQLCustomerRepository) Save(ctx context.Context, c *domain.Customer) error {
	recorded := c.PullEvents()
	if err := r.save(ctx, c, recorded); err != nil {
		return err
	}
	if len(recorded) > 0 {
		r.afterCommit(ctx)
	}
	return nil
}

func (r *SQLCustomerRepository) save(ctx context.Context, c *domain.Customer, recorded []events.CustomerRegistered) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	_, err = tx.ExecContext(ctx, upsertCustomer, c.ID(), c.Name(), c.Email())
	if err != nil && strings.Contains(err.Error(), "customers.email") {
		// Translate the driver's error into the one the port declares (anti-corruption).
		return &interactors.EmailAlreadyRegisteredError{Email: c.Email()}
	}
	if err != nil {
		return err
	}
	// The OUTBOX: the events are stored in the same transaction as the customer, so both happen or neither does.
	for _, e := range recorded {
		contract := ToPublished(e)
		payload, err := json.Marshal(contract)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, insertOutbox, contract.EventType(), string(payload)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
