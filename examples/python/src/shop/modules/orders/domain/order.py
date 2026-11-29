"""Enterprise business rules of the orders module. The customer is referenced by id only."""
from __future__ import annotations

from dataclasses import dataclass, field
from typing import Literal

from .errors import InvalidOrderError
from .events.order_placed import OrderPlaced

OrderStatus = Literal["PENDING", "CANCELLED"]


@dataclass(frozen=True)
class OrderLine:
    product_id: str
    quantity: int
    unit_price_cents: int


@dataclass(frozen=True)
class Order:
    id: str
    customer_id: str
    lines: tuple[OrderLine, ...]
    status: OrderStatus
    # Domain events recorded by this instance and not yet handed to the repository, which stores them in the same
    # transaction as the order (the outbox): an order is never saved without its events, nor an event without its order.
    _events: list[OrderPlaced] = field(default_factory=list, init=False, repr=False, compare=False)

    def __post_init__(self) -> None:
        if not self.customer_id.strip():
            raise InvalidOrderError("CUSTOMER_REQUIRED", "Order must reference a customer")
        if not self.lines:
            raise InvalidOrderError("NO_LINES", "Order must have at least one line")
        for line in self.lines:
            if not line.product_id.strip():
                raise InvalidOrderError("PRODUCT_REQUIRED", "Line product id must not be empty")
            if not isinstance(line.quantity, int) or line.quantity <= 0:
                raise InvalidOrderError("INVALID_QUANTITY", "Line quantity must be a positive integer")
            if not isinstance(line.unit_price_cents, int) or line.unit_price_cents < 0:
                raise InvalidOrderError("INVALID_UNIT_PRICE", "Unit price must be a non-negative integer (cents)")

    @classmethod
    def create(cls, id: str, customer_id: str, lines: list[OrderLine]) -> Order:
        order = cls(id=id, customer_id=customer_id, lines=tuple(lines), status="PENDING")
        order._events.append(OrderPlaced.of(order))
        return order

    # Rebuild from persistence: nothing happened, so nothing is recorded.
    @classmethod
    def reconstitute(cls, id: str, customer_id: str, lines: list[OrderLine], status: OrderStatus) -> Order:
        return cls(id=id, customer_id=customer_id, lines=tuple(lines), status=status)

    def pull_events(self) -> list[OrderPlaced]:
        """The events recorded since the last call, oldest first; they are handed over once."""
        events = list(self._events)
        self._events.clear()
        return events

    @property
    def total_cents(self) -> int:
        return sum(line.quantity * line.unit_price_cents for line in self.lines)

    def can_be_cancelled(self) -> bool:
        """Critical Business Rule."""
        return self.status == "PENDING"
