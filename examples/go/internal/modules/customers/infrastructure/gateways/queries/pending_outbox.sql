SELECT id, type, payload, attempts FROM customers_outbox WHERE published_at IS NULL AND failed_at IS NULL ORDER BY id LIMIT ?;
