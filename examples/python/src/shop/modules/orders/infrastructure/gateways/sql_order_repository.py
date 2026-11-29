import json
import sqlite3
from dataclasses import asdict
from typing import Callable, Optional

from ...domain.order import Order
from .order_persistence_model import OrderLineRow, OrderRow, to_domain, to_rows
from .published_order_events import to_published


class SqlOrderRepository:
    def __init__(self, connection: sqlite3.Connection, after_commit: Callable[[], None] = lambda: None) -> None:
        self._db = connection
        self._after_commit = after_commit  # main passes the outbox relay's drain: publish right after the commit

    def find_by_id(self, order_id: str) -> Optional[Order]:
        row = self._db.execute("SELECT id, customer_id, status FROM orders WHERE id = ?", (order_id,)).fetchone()
        if row is None:
            return None
        lines = self._db.execute(
            "SELECT order_id, position, product_id, quantity, unit_price_cents FROM order_lines "
            "WHERE order_id = ? ORDER BY position",
            (order_id,),
        ).fetchall()
        return to_domain(OrderRow(*row), [OrderLineRow(*l) for l in lines])

    def save(self, order: Order) -> None:
        row, lines = to_rows(order)
        events = [to_published(event) for event in order.pull_events()]
        with self._db:  # one transaction: the order, its lines and its events (the outbox)
            self._db.execute(
                "INSERT INTO orders (id, customer_id, status) VALUES (?, ?, ?) "
                "ON CONFLICT (id) DO UPDATE SET customer_id = excluded.customer_id, status = excluded.status",
                row,
            )
            self._db.execute("DELETE FROM order_lines WHERE order_id = ?", (row.id,))
            self._db.executemany(
                "INSERT INTO order_lines (order_id, position, product_id, quantity, unit_price_cents) VALUES (?, ?, ?, ?, ?)",
                lines,
            )
            self._db.executemany(
                "INSERT INTO orders_outbox (type, payload) VALUES (?, ?)",
                [(event.type, json.dumps(asdict(event))) for event in events],
            )
        if events:
            self._after_commit()
