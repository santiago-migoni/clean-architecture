"""A DOMAIN EVENT: something the business cares about happened. Plain, immutable data.

Order.create records it; the repository stores it in orders' outbox in the same transaction as the order, and the
infrastructure maps it to the published contract (ports/published). Other modules react to it (loyalty awards
points; an audit log records it) and the use case never knows who.
"""
from __future__ import annotations

from dataclasses import dataclass
from typing import TYPE_CHECKING

if TYPE_CHECKING:  # the entity records the event: importing it at runtime would be circular
    from ..order import Order


@dataclass(frozen=True)
class OrderPlaced:
    order_id: str
    customer_id: str
    total_cents: int
    type: str = "OrderPlaced"

    @classmethod
    def of(cls, order: Order) -> OrderPlaced:
        return cls(order_id=order.id, customer_id=order.customer_id, total_cents=order.total_cents)
