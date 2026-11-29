"""Maps customers' domain events (its own vocabulary) to its published contracts (what other modules may rely on).

Pure: the repositories call it when they write the outbox, so the SQL and the in-memory gateways publish exactly the
same thing. CONTRACTS turns a stored row back into its contract when the outbox is read.
"""
from ...application.ports.published.customer_registered_v1 import CUSTOMER_REGISTERED_V1, CustomerRegisteredV1
from ...domain.events.customer_registered import CustomerRegistered

CONTRACTS = {CUSTOMER_REGISTERED_V1: CustomerRegisteredV1}


def to_published(event: CustomerRegistered) -> CustomerRegisteredV1:
    return CustomerRegisteredV1(customer_id=event.customer_id)
