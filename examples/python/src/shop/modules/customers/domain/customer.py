"""Enterprise business rules of the customers module. May import only shop.shared."""
from __future__ import annotations

import re
from dataclasses import dataclass, field

from .errors import InvalidCustomerError
from .events.customer_registered import CustomerRegistered

_EMAIL = re.compile(r"^[^@\s]+@[^@\s]+\.[^@\s]+$")


@dataclass(frozen=True)
class Customer:
    id: str
    name: str
    email: str
    # Domain events not yet handed to the repository, which stores them in the outbox with the customer.
    _events: list[CustomerRegistered] = field(default_factory=list, init=False, repr=False, compare=False)

    def __post_init__(self) -> None:
        # Runs on create() and reconstitute() alike: stored data must satisfy the same invariants.
        if not self.name:
            raise InvalidCustomerError("NAME_REQUIRED", "Customer name must not be empty")
        if not _EMAIL.match(self.email):
            raise InvalidCustomerError("INVALID_EMAIL", "Customer email is not valid")

    @classmethod
    def create(cls, id: str, name: str, email: str) -> Customer:
        customer = cls(id=id, name=name.strip(), email=email.strip().lower())
        customer._events.append(CustomerRegistered.of(customer))
        return customer

    # Rebuild from persistence: nothing happened, so nothing is recorded.
    @classmethod
    def reconstitute(cls, id: str, name: str, email: str) -> Customer:
        return cls(id=id, name=name, email=email)

    def pull_events(self) -> list[CustomerRegistered]:
        """The events recorded since the last call, oldest first; they are handed over once."""
        events = list(self._events)
        self._events.clear()
        return events
