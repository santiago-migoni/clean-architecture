package gateways

import (
	"context"
	"database/sql"
	_ "embed"
)

var (
	//go:embed queries/pending_outbox.sql
	pendingOutbox string
	//go:embed queries/mark_outbox_published.sql
	markOutboxPublished string
	//go:embed queries/mark_outbox_failed.sql
	markOutboxFailed string
)

// SQLCustomerOutbox is customers' outbox as the relay reads it. The rows are written by SQLCustomerRepository,
// inside its transaction; this type only reads them and records what happened to each. It has the shape of the
// relay's OutboxStore (platform/events) without importing it: bootstrap adapts it.
type SQLCustomerOutbox struct{ db *sql.DB }

func NewSQLCustomerOutbox(db *sql.DB) *SQLCustomerOutbox { return &SQLCustomerOutbox{db: db} }

// Pending returns the rows still to publish, oldest first.
func (o *SQLCustomerOutbox) Pending(ctx context.Context, limit int) ([]OutboxRecord, error) {
	rows, err := o.db.QueryContext(ctx, pendingOutbox, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []OutboxRecord
	for rows.Next() {
		var (
			r         OutboxRecord
			eventType string
			payload   []byte
		)
		if err := rows.Scan(&r.ID, &eventType, &payload, &r.Attempts); err != nil {
			return nil, err
		}
		if r.Event, err = fromPayload(eventType, payload); err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	return records, rows.Err()
}

func (o *SQLCustomerOutbox) MarkPublished(ctx context.Context, id int64) error {
	_, err := o.db.ExecContext(ctx, markOutboxPublished, id)
	return err
}

// MarkFailed counts one more failed attempt; with giveUp the row leaves the queue for good (and keeps its error).
func (o *SQLCustomerOutbox) MarkFailed(ctx context.Context, id int64, reason string, giveUp bool) error {
	_, err := o.db.ExecContext(ctx, markOutboxFailed, reason, giveUp, id)
	return err
}
