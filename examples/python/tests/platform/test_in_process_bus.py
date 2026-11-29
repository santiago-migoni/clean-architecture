from dataclasses import dataclass

import pytest

from shop.platform.events.in_process_bus import DeliveryError, InProcessBus


@dataclass(frozen=True)
class Event:
    type: str


PLACED, OTHER = Event("orders.order-placed.v1"), Event("customers.customer-registered.v1")


def test_delivers_to_the_subscribers_of_its_type_in_order_and_to_every_catch_all_subscriber():
    bus, seen = InProcessBus(), []
    bus.subscribe(PLACED.type, lambda e: seen.append("first"))
    bus.subscribe(PLACED.type, lambda e: seen.append("second"))
    bus.subscribe_all(lambda e: seen.append(f"all:{e.type}"))
    bus.publish(PLACED)
    bus.publish(OTHER)
    assert seen == ["first", "second", "all:orders.order-placed.v1", "all:customers.customer-registered.v1"]


def test_a_failing_subscriber_never_stops_the_others_and_the_failure_is_reported_to_the_publisher():
    bus, after = InProcessBus(), []
    boom = RuntimeError("loyalty is down")

    def failing(_):
        raise boom

    bus.subscribe(PLACED.type, failing)
    bus.subscribe(PLACED.type, after.append)
    bus.subscribe_all(after.append)
    with pytest.raises(DeliveryError) as raised:
        bus.publish(PLACED)
    assert after == [PLACED, PLACED]  # everyone else got it
    assert raised.value.errors == [boom] and "orders.order-placed.v1" in str(raised.value)
