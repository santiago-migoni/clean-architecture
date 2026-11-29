"""Non-production gateway, same contract as the SQL one (including the conflict, and the events stored with the
customer)."""
from typing import Callable, Optional

from ....application.errors import EmailAlreadyRegisteredError
from ....domain.customer import Customer
from ..published_customer_events import to_published
from .customer_in_memory_outbox import CustomerInMemoryOutbox


class CustomerInMemoryRepository:
    def __init__(
        self,
        *seed: Customer,
        outbox: Optional[CustomerInMemoryOutbox] = None,
        after_commit: Callable[[], None] = lambda: None,
    ) -> None:
        self._by_id: dict[str, Customer] = {c.id: c for c in seed}
        self.outbox = outbox or CustomerInMemoryOutbox()
        self._after_commit = after_commit

    def find_by_id(self, customer_id: str) -> Optional[Customer]:
        return self._by_id.get(customer_id)

    def save(self, customer: Customer) -> None:
        if any(c.id != customer.id and c.email == customer.email for c in self._by_id.values()):
            raise EmailAlreadyRegisteredError(customer.email)  # nothing stored: neither the customer nor its events
        events = [to_published(event) for event in customer.pull_events()]
        self._by_id[customer.id] = customer
        for event in events:
            self.outbox.append(event)
        if events:
            self._after_commit()
