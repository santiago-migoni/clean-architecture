"""The points a customer earned for one reason: an order, or registering (the welcome bonus).

The order and the customer belong to other modules: they are referenced by id only, and loyalty keeps its own copy of
the one number it needs (the total). An award is identified by its source: one per order, one welcome per customer.
"""
from __future__ import annotations

from dataclasses import dataclass
from typing import Literal

from .errors import InvalidPointsAwardError

AwardSource = Literal["ORDER", "WELCOME"]

# Critical Business Rule: every new customer starts with these points.
WELCOME_POINTS = 10


@dataclass(frozen=True)
class PointsAward:
    source: AwardSource
    source_id: str  # the order id, or the customer id for the welcome bonus
    customer_id: str
    points: int

    def __post_init__(self) -> None:
        if self.source not in ("ORDER", "WELCOME") or not self.source_id.strip():
            raise InvalidPointsAwardError("SOURCE_REQUIRED", "An award must reference what earned it")
        if not self.customer_id.strip():
            raise InvalidPointsAwardError("CUSTOMER_REQUIRED", "An award must reference a customer")
        if not isinstance(self.points, int) or self.points < 0:
            raise InvalidPointsAwardError("INVALID_TOTAL", "Points must be a non-negative integer")

    # Critical Business Rule: one point per whole dollar spent.
    @classmethod
    def for_order(cls, order_id: str, customer_id: str, total_cents: int) -> PointsAward:
        if not isinstance(total_cents, int) or total_cents < 0:
            raise InvalidPointsAwardError("INVALID_TOTAL", "An order total must be a non-negative integer (cents)")
        return cls("ORDER", order_id, customer_id, total_cents // 100)

    @classmethod
    def welcome(cls, customer_id: str) -> PointsAward:
        return cls("WELCOME", customer_id, customer_id, WELCOME_POINTS)
