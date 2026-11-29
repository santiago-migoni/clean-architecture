"""Customers' outbox, read by the relay that main wires (platform/events/outbox_relay). It has the shape the relay
expects (a Protocol) without importing it: a module never imports platform. The rows are written by SqlCustomerRepository,
inside its transaction; this class only reads them and records what happened to each."""
import json
import sqlite3
from dataclasses import dataclass
from typing import Any

from .published_customer_events import CONTRACTS


@dataclass(frozen=True)
class CustomerOutboxRecord:
    id: int
    event: Any  # a published contract of customers
    attempts: int


class SqlCustomerOutbox:
    def __init__(self, connection: sqlite3.Connection) -> None:
        self._db = connection

    def pending(self, limit: int) -> list[CustomerOutboxRecord]:
        """The rows still to publish, oldest first."""
        rows = self._db.execute(
            "SELECT id, type, payload, attempts FROM customers_outbox "
            "WHERE published_at IS NULL AND failed_at IS NULL ORDER BY id LIMIT ?",
            (limit,),
        ).fetchall()
        return [CustomerOutboxRecord(id, CONTRACTS[type](**json.loads(payload)), attempts) for id, type, payload, attempts in rows]

    def mark_published(self, id: int) -> None:
        with self._db:
            self._db.execute("UPDATE customers_outbox SET published_at = datetime('now') WHERE id = ?", (id,))

    def mark_failed(self, id: int, error: str, give_up: bool) -> None:
        """One more failed attempt; with give_up the row leaves the queue for good (and keeps its error)."""
        with self._db:
            self._db.execute(
                "UPDATE customers_outbox SET attempts = attempts + 1, last_error = ?, "
                "failed_at = CASE WHEN ? THEN datetime('now') END WHERE id = ?",
                (error, give_up, id),
            )
