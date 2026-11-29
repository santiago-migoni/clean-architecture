"""Publishes what the modules wrote to their outboxes: at-least-once delivery.

Each module keeps its own outbox table, written in the same transaction as its change, and a store in its
infrastructure that reads it. The stores satisfy OutboxStore structurally: a module never imports platform. main
creates one relay with every store and calls drain() right after each commit and, as a safety net, every few seconds.

drain() takes each store's pending rows in id order and publishes them on the bus: a row delivered to every subscriber
is marked published; a row whose delivery failed is marked failed (one attempt more) and stays pending, until
max_attempts, when it is given up (left out of pending, kept for whoever investigates) and reported. drain() never
raises: a failure is reported through on_error and never reaches the use case whose save triggered it.
"""
from typing import Any, Callable, Optional, Protocol, Sequence


class OutboxRecord(Protocol):
    @property
    def id(self) -> int: ...

    @property
    def event(self) -> Any: ...  # a published contract: any object with a `type` attribute

    @property
    def attempts(self) -> int: ...  # failed attempts so far


class OutboxStore(Protocol):
    def pending(self, limit: int) -> Sequence[OutboxRecord]: ...

    def mark_published(self, id: int) -> None: ...

    def mark_failed(self, id: int, error: str, give_up: bool) -> None: ...


class Publisher(Protocol):
    def publish(self, event: Any) -> None: ...


# (error, the event it failed on or None, whether the event was given up)
OnError = Callable[[Exception, Optional[Any], bool], None]


class OutboxRelay:
    def __init__(
        self,
        stores: Sequence[OutboxStore],
        bus: Publisher,
        max_attempts: int,
        on_error: OnError,
        batch_size: int = 100,
    ) -> None:
        if max_attempts < 1:
            raise ValueError("max_attempts must be at least 1")
        self._stores = list(stores)
        self._bus = bus
        self._max_attempts = max_attempts
        self._on_error = on_error
        self._batch_size = batch_size
        self._draining = False
        self._again = False

    def drain(self) -> None:
        # A subscriber that saves an aggregate triggers drain() again from inside this one: it only asks for one more
        # pass, so two drains never publish the same row at once.
        if self._draining:
            self._again = True
            return
        self._draining = True
        try:
            while True:
                self._again = False
                for store in self._stores:
                    self._drain_store(store)
                if not self._again:
                    return
        finally:
            self._draining = False

    def _drain_store(self, store: OutboxStore) -> None:
        try:
            records = store.pending(self._batch_size)
        except Exception as error:  # noqa: BLE001 — the store is down: the next drain tries again
            self._on_error(error, None, False)
            return
        for record in records:
            try:
                self._bus.publish(record.event)
            except Exception as error:  # noqa: BLE001 — a failed delivery is retried, never raised
                give_up = record.attempts + 1 >= self._max_attempts
                self._safely(lambda: store.mark_failed(record.id, str(error), give_up), record.event)
                self._on_error(error, record.event, give_up)
                continue
            self._safely(lambda: store.mark_published(record.id), record.event)

    def _safely(self, mark: Callable[[], None], event: Any) -> None:
        try:
            mark()
        except Exception as error:  # noqa: BLE001 — unmarked, the row is delivered again: subscribers are idempotent
            self._on_error(error, event, False)
