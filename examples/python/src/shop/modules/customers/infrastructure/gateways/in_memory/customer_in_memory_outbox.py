"""Non-production customers outbox: what the in-memory repository writes and the relay reads, in the test composition
root and the use case tests. Same behaviour as SqlCustomerOutbox."""
from dataclasses import dataclass
from typing import Any, Optional


@dataclass
class CustomerOutboxRow:
    id: int
    event: Any  # a published contract of customers
    attempts: int = 0
    last_error: Optional[str] = None
    published: bool = False
    failed: bool = False


class CustomerInMemoryOutbox:
    def __init__(self) -> None:
        self.rows: list[CustomerOutboxRow] = []

    def append(self, event: Any) -> None:
        self.rows.append(CustomerOutboxRow(id=len(self.rows) + 1, event=event))

    def pending(self, limit: int) -> list[CustomerOutboxRow]:
        return [r for r in self.rows if not r.published and not r.failed][:limit]

    def mark_published(self, id: int) -> None:
        self._row(id).published = True

    def mark_failed(self, id: int, error: str, give_up: bool) -> None:
        row = self._row(id)
        row.attempts += 1
        row.last_error = error
        row.failed = give_up

    def _row(self, id: int) -> CustomerOutboxRow:
        return next(r for r in self.rows if r.id == id)
