-- One more failed attempt; with give_up (the 2nd parameter) the row leaves the queue for good, keeping its error.
UPDATE customers_outbox SET attempts = attempts + 1, last_error = ?, failed_at = CASE WHEN ? THEN datetime('now') END WHERE id = ?;
