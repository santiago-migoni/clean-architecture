// Package gateways implements the orders module's ports: SQL persistence with its outbox, and the customers lookup.
// The *sql.DB and the afterCommit hook are injected by internal/bootstrap; this package never imports platform.
package gateways

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"

	"example.com/shop/internal/modules/orders/application/ports/output"
	"example.com/shop/internal/modules/orders/domain"
	"example.com/shop/internal/modules/orders/domain/events"
)

// Migrations are this module's schema; bootstrap hands them to the runner in platform/db.
//
//go:embed migrations/*.sql
var Migrations embed.FS

var (
	//go:embed queries/find_order.sql
	findOrder string
	//go:embed queries/find_order_lines.sql
	findOrderLines string
	//go:embed queries/upsert_order.sql
	upsertOrder string
	//go:embed queries/delete_order_lines.sql
	deleteOrderLines string
	//go:embed queries/insert_order_line.sql
	insertOrderLine string
	//go:embed queries/insert_outbox.sql
	insertOutbox string
)

type SQLOrderRepository struct {
	db          *sql.DB
	afterCommit func(context.Context)
}

var _ output.OrderRepository = (*SQLOrderRepository)(nil)

// NewSQLOrderRepository: afterCommit runs once an order and its events are stored. bootstrap passes the relay's
// drain, so the events are published right away; if that fails they wait in the outbox for the next drain. It never
// fails the save. nil means nothing to run.
func NewSQLOrderRepository(db *sql.DB, afterCommit func(context.Context)) *SQLOrderRepository {
	if afterCommit == nil {
		afterCommit = func(context.Context) {}
	}
	return &SQLOrderRepository{db: db, afterCommit: afterCommit}
}

func (r *SQLOrderRepository) FindByID(ctx context.Context, id string) (*domain.Order, error) {
	var customerID, status string
	err := r.db.QueryRowContext(ctx, findOrder, id).Scan(&id, &customerID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, findOrderLines, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []domain.Line
	for rows.Next() {
		var l domain.Line
		if err := rows.Scan(&l.ProductID, &l.Quantity, &l.UnitPriceCents); err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return domain.Reconstitute(id, customerID, lines, domain.Status(status))
}

// Save stores the order, replaces its lines and writes one outbox row per recorded event, in one transaction.
func (r *SQLOrderRepository) Save(ctx context.Context, o *domain.Order) error {
	recorded := o.PullEvents()
	if err := r.save(ctx, o, recorded); err != nil {
		return err
	}
	if len(recorded) > 0 {
		r.afterCommit(ctx)
	}
	return nil
}

func (r *SQLOrderRepository) save(ctx context.Context, o *domain.Order, recorded []events.OrderPlaced) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if _, err := tx.ExecContext(ctx, upsertOrder, o.ID(), o.CustomerID(), string(o.Status())); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, deleteOrderLines, o.ID()); err != nil {
		return err
	}
	for position, l := range o.Lines() {
		if _, err := tx.ExecContext(ctx, insertOrderLine, o.ID(), position, l.ProductID, l.Quantity, l.UnitPriceCents); err != nil {
			return err
		}
	}
	// The OUTBOX: the events are stored in the same transaction as the order, so both happen or neither does.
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
