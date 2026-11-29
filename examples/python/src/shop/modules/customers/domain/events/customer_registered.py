"""A DOMAIN EVENT in customers' vocabulary. Customer.create records it; the repository stores it in customers' outbox
in the same transaction as the customer, and the infrastructure maps it to the published contract."""
from __future__ import annotations

from dataclasses import dataclass
from typing import TYPE_CHECKING

if TYPE_CHECKING:  # the entity records the event: importing it at runtime would be circular
    from ..customer import Customer


@dataclass(frozen=True)
class CustomerRegistered:
    customer_id: str
    type: str = "CustomerRegistered"

    @classmethod
    def of(cls, customer: Customer) -> CustomerRegistered:
        return cls(customer_id=customer.id)
