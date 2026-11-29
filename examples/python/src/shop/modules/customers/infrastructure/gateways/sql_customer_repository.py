"""The connection is created in platform/db and injected by main: this gateway never imports platform."""
import json
import sqlite3
from dataclasses import asdict
from typing import Callable, Optional

from ...application.errors import EmailAlreadyRegisteredError
from ...domain.customer import Customer
from .customer_persistence_model import CustomerRow, to_domain, to_row
from .published_customer_events import to_published


class SqlCustomerRepository:
    def __init__(self, connection: sqlite3.Connection, after_commit: Callable[[], None] = lambda: None) -> None:
        self._db = connection
        self._after_commit = after_commit  # main passes the outbox relay's drain: publish right after the commit

    def find_by_id(self, customer_id: str) -> Optional[Customer]:
        row = self._db.execute("SELECT id, name, email FROM customers WHERE id = ?", (customer_id,)).fetchone()
        return to_domain(CustomerRow(*row)) if row else None

    def save(self, customer: Customer) -> None:
        row = to_row(customer)
        events = [to_published(event) for event in customer.pull_events()]
        try:
            with self._db:  # one transaction: the customer and its events (the outbox)
                # Upsert by id. NEVER "INSERT OR REPLACE": it would delete another customer with the same email.
                self._db.execute(
                    "INSERT INTO customers (id, name, email) VALUES (?, ?, ?) "
                    "ON CONFLICT (id) DO UPDATE SET name = excluded.name, email = excluded.email",
                    row,
                )
                self._db.executemany(
                    "INSERT INTO customers_outbox (type, payload) VALUES (?, ?)",
                    [(event.type, json.dumps(asdict(event))) for event in events],
                )
        except sqlite3.IntegrityError as error:
            # Translate the driver's error into the one the port declares (anti-corruption).
            if "customers.email" in str(error):
                raise EmailAlreadyRegisteredError(row.email) from error
            raise
        if events:
            self._after_commit()
