UPDATE customers_outbox SET published_at = datetime('now') WHERE id = ?;
