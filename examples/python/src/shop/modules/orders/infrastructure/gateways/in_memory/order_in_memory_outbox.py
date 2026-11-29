"""Non-production orders outbox: what the in-memory repository writes and the relay reads, in the test composition
root and the use case tests. Same behaviour as SqlOrderOutbox."""
from dataclasses import dataclass
from typing import Any, Optional


@dataclass
class OrderOutboxRow:
    id: int
    event: Any  # a published contract of orders
    attempts: int = 0
    last_error: Optional[str] = None
    published: bool = False
    failed: bool = False


class OrderInMemoryOutbox:
    def __init__(self) -> None:
        self.rows: list[OrderOutboxRow] = []

    def append(self, event: Any) -> None:
        self.rows.append(OrderOutboxRow(id=len(self.rows) + 1, event=event))

    def pending(self, limit: int) -> list[OrderOutboxRow]:
        return [r for r in self.rows if not r.published and not r.failed][:limit]

    def mark_published(self, id: int) -> None:
        self._row(id).published = True

    def mark_failed(self, id: int, error: str, give_up: bool) -> None:
        row = self._row(id)
        row.attempts += 1
        row.last_error = error
        row.failed = give_up

    def _row(self, id: int) -> OrderOutboxRow:
        return next(r for r in self.rows if r.id == id)
