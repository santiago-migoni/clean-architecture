from shop.modules.orders.application.ports.published.order_placed_v1 import ORDER_PLACED_V1, OrderPlacedV1
from shop.modules.orders.domain.events.order_placed import OrderPlaced
from shop.modules.orders.infrastructure.gateways.published_order_events import CONTRACTS, to_published


def test_maps_the_domain_event_to_the_published_contract():
    published = to_published(OrderPlaced("o-1", "c-1", 2500))
    assert published == OrderPlacedV1(order_id="o-1", customer_id="c-1", total_cents=2500)
    assert published.type == "orders.order-placed.v1"


def test_knows_how_to_rebuild_every_contract_it_publishes():
    assert CONTRACTS == {ORDER_PLACED_V1: OrderPlacedV1}
