"""Maps orders' domain events (its own vocabulary) to its published contracts (what other modules may rely on).

Pure: the repositories call it when they write the outbox, so the SQL and the in-memory gateways publish exactly the
same thing. CONTRACTS turns a stored row back into its contract when the outbox is read.
"""
from ...application.ports.published.order_placed_v1 import ORDER_PLACED_V1, OrderPlacedV1
from ...domain.events.order_placed import OrderPlaced

CONTRACTS = {ORDER_PLACED_V1: OrderPlacedV1}


def to_published(event: OrderPlaced) -> OrderPlacedV1:
    return OrderPlacedV1(order_id=event.order_id, customer_id=event.customer_id, total_cents=event.total_cents)
