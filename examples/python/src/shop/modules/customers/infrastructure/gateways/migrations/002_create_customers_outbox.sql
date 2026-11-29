-- Owned by the `customers` module: its OUTBOX. The repository writes one row per domain event in the same transaction
-- as the customer; the relay (platform/events) publishes the rows afterwards and retries the ones that failed.
-- payload is the published contract as JSON. A row leaves the queue when published (published_at) or given up
-- after too many attempts (failed_at), with the last error kept for whoever investigates.
CREATE TABLE customers_outbox (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  type         TEXT    NOT NULL,
  payload      TEXT    NOT NULL,
  attempts     INTEGER NOT NULL DEFAULT 0,
  last_error   TEXT,
  published_at TEXT,
  failed_at    TEXT
);
