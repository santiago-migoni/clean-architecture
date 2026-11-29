"""A PUBLISHED CONTRACT (integration event): what `customers` announces to other modules.

Plain, versioned data that imports nothing. It carries the id only: a name or an email is personal data, and an event
is copied to every subscriber and kept in an outbox; a subscriber that needs more asks customers through its input
port.
"""
from dataclasses import dataclass

CUSTOMER_REGISTERED_V1 = "customers.customer-registered.v1"


@dataclass(frozen=True)
class CustomerRegisteredV1:
    customer_id: str
    type: str = CUSTOMER_REGISTERED_V1
