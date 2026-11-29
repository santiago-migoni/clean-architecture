from shop.modules.customers.application.ports.published.customer_registered_v1 import CustomerRegisteredV1
from shop.modules.customers.domain.events.customer_registered import CustomerRegistered
from shop.modules.customers.infrastructure.gateways.published_customer_events import to_published


def test_maps_the_domain_event_to_the_published_contract_with_the_id_only():
    published = to_published(CustomerRegistered("c-1"))
    assert published == CustomerRegisteredV1(customer_id="c-1")
    assert published.type == "customers.customer-registered.v1"
