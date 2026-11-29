"""Delivers integration events to the subscribers main registered, in the same process. A driver, like the database:
replacing it with a broker changes no module.

Delivery is synchronous and in order. Every subscriber gets the event even when another one fails; then publish
raises a DeliveryError naming the failures, so the outbox relay (outbox_relay.py) keeps the event and delivers it
again later. A re-delivery reaches every subscriber, the ones that had succeeded too: subscribers are idempotent.
"""
from collections import defaultdict
from typing import Any, Callable

Handler = Callable[[Any], None]  # an event is any object with a `type` attribute


class DeliveryError(Exception):
    def __init__(self, event_type: str, errors: list[Exception]) -> None:
        details = "; ".join(f"{type(e).__name__}: {e}" for e in errors)
        super().__init__(f"{len(errors)} subscriber(s) failed on {event_type}: {details}")
        self.errors = errors


class InProcessBus:
    def __init__(self) -> None:
        self._by_type: dict[str, list[Handler]] = defaultdict(list)
        self._all: list[Handler] = []

    def subscribe(self, event_type: str, handler: Handler) -> None:
        self._by_type[event_type].append(handler)

    def subscribe_all(self, handler: Handler) -> None:
        """Every event, whatever its type: an audit log, a tracer."""
        self._all.append(handler)

    def publish(self, event: Any) -> None:
        errors: list[Exception] = []
        for handler in [*self._by_type.get(event.type, []), *self._all]:
            try:
                handler(event)
            except Exception as error:  # noqa: BLE001 — one failing subscriber never stops the others
                errors.append(error)
        if errors:
            raise DeliveryError(event.type, errors)
