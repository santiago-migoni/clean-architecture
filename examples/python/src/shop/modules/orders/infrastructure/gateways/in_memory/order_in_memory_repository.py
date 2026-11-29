"""Non-production gateway, same contract as the SQL one: the order and its events are stored together."""
from typing import Callable, Optional

from ....domain.order import Order
from ..published_order_events import to_published
from .order_in_memory_outbox import OrderInMemoryOutbox


class OrderInMemoryRepository:
    def __init__(self, outbox: Optional[OrderInMemoryOutbox] = None, after_commit: Callable[[], None] = lambda: None) -> None:
        self._by_id: dict[str, Order] = {}
        self.outbox = outbox or OrderInMemoryOutbox()
        self._after_commit = after_commit

    def find_by_id(self, order_id: str) -> Optional[Order]:
        return self._by_id.get(order_id)

    def save(self, order: Order) -> None:
        events = [to_published(event) for event in order.pull_events()]
        self._by_id[order.id] = order
        for event in events:
            self.outbox.append(event)
        if events:
            self._after_commit()

    def find_all(self) -> list[Order]:
        return list(self._by_id.values())
