# Event — Python

The complete, tested version of this code is [`examples/python`](../../../examples/python): the same application in every language.

Files: the domain event in `src/<package>/modules/<a>/domain/events/`, the contract in `src/<package>/modules/<a>/application/ports/published/<event>_v<n>.py`, the mapper, the outbox migration and the outbox gateway in `src/<package>/modules/<a>/infrastructure/gateways/`, the subscriber in `src/<package>/modules/<b>/infrastructure/subscribers/`, the relay and the bus in `src/<package>/platform/events/`. Here `orders` (and `customers`, the same way) publish through their outboxes and `loyalty` reacts.

## The domain event, recorded by the entity (orders)

```python
"""A DOMAIN EVENT: something the business cares about happened. Plain, immutable data.

Order.create records it; the repository stores it in orders' outbox in the same transaction as the order, and the
infrastructure maps it to the published contract (ports/published). Other modules react to it (loyalty awards
points; an audit log records it) and the use case never knows who.
"""
from __future__ import annotations

from dataclasses import dataclass
from typing import TYPE_CHECKING

if TYPE_CHECKING:  # the entity records the event: importing it at runtime would be circular
    from ..order import Order


@dataclass(frozen=True)
class OrderPlaced:
    order_id: str
    customer_id: str
    total_cents: int
    type: str = "OrderPlaced"

    @classmethod
    def of(cls, order: Order) -> OrderPlaced:
        return cls(order_id=order.id, customer_id=order.customer_id, total_cents=order.total_cents)
```

```python
"""Enterprise business rules of the orders module. The customer is referenced by id only."""
from __future__ import annotations

from dataclasses import dataclass, field
from typing import Literal

from .errors import InvalidOrderError
from .events.order_placed import OrderPlaced

OrderStatus = Literal["PENDING", "CANCELLED"]


@dataclass(frozen=True)
class OrderLine:
    product_id: str
    quantity: int
    unit_price_cents: int


@dataclass(frozen=True)
class Order:
    id: str
    customer_id: str
    lines: tuple[OrderLine, ...]
    status: OrderStatus
    # Domain events recorded by this instance and not yet handed to the repository, which stores them in the same
    # transaction as the order (the outbox): an order is never saved without its events, nor an event without its order.
    _events: list[OrderPlaced] = field(default_factory=list, init=False, repr=False, compare=False)

    def __post_init__(self) -> None:
        if not self.customer_id.strip():
            raise InvalidOrderError("CUSTOMER_REQUIRED", "Order must reference a customer")
        if not self.lines:
            raise InvalidOrderError("NO_LINES", "Order must have at least one line")
        for line in self.lines:
            if not line.product_id.strip():
                raise InvalidOrderError("PRODUCT_REQUIRED", "Line product id must not be empty")
            if not isinstance(line.quantity, int) or line.quantity <= 0:
                raise InvalidOrderError("INVALID_QUANTITY", "Line quantity must be a positive integer")
            if not isinstance(line.unit_price_cents, int) or line.unit_price_cents < 0:
                raise InvalidOrderError("INVALID_UNIT_PRICE", "Unit price must be a non-negative integer (cents)")

    @classmethod
    def create(cls, id: str, customer_id: str, lines: list[OrderLine]) -> Order:
        order = cls(id=id, customer_id=customer_id, lines=tuple(lines), status="PENDING")
        order._events.append(OrderPlaced.of(order))
        return order

    # Rebuild from persistence: nothing happened, so nothing is recorded.
    @classmethod
    def reconstitute(cls, id: str, customer_id: str, lines: list[OrderLine], status: OrderStatus) -> Order:
        return cls(id=id, customer_id=customer_id, lines=tuple(lines), status=status)

    def pull_events(self) -> list[OrderPlaced]:
        """The events recorded since the last call, oldest first; they are handed over once."""
        events = list(self._events)
        self._events.clear()
        return events

    @property
    def total_cents(self) -> int:
        return sum(line.quantity * line.unit_price_cents for line in self.lines)

    def can_be_cancelled(self) -> bool:
        """Critical Business Rule."""
        return self.status == "PENDING"
```

## The published contract (orders)

```python
"""A PUBLISHED CONTRACT (integration event): what `orders` announces to other modules.

Part of the module's public surface, like application/ports/input. Plain, versioned data: it imports nothing, so a
subscriber depends on this file only, never on orders' domain. A change that breaks a subscriber is a new version
(v2), published beside v1.
"""
from dataclasses import dataclass

ORDER_PLACED_V1 = "orders.order-placed.v1"


@dataclass(frozen=True)
class OrderPlacedV1:
    order_id: str
    customer_id: str
    total_cents: int
    type: str = ORDER_PLACED_V1
```

The mapper, pure, used by the SQL and the in-memory repository alike:

```python
"""Maps orders' domain events (its own vocabulary) to its published contracts (what other modules may rely on).

Pure: the repositories call it when they write the outbox, so the SQL and the in-memory gateways publish exactly the
same thing. CONTRACTS turns a stored row back into its contract when the outbox is read.
"""
from ...application.ports.published.order_placed_v1 import ORDER_PLACED_V1, OrderPlacedV1
from ...domain.events.order_placed import OrderPlaced

CONTRACTS = {ORDER_PLACED_V1: OrderPlacedV1}


def to_published(event: OrderPlaced) -> OrderPlacedV1:
    return OrderPlacedV1(order_id=event.order_id, customer_id=event.customer_id, total_cents=event.total_cents)
```

## The outbox (orders)

The table belongs to `orders`, created by its own migration:

```sql
-- Owned by the `orders` module: its OUTBOX. The repository writes one row per domain event in the same transaction
-- as the order; the relay (platform/events) publishes the rows afterwards and retries the ones that failed.
-- payload is the published contract as JSON. A row leaves the queue when published (published_at) or given up
-- after too many attempts (failed_at), with the last error kept for whoever investigates.
CREATE TABLE orders_outbox (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  type         TEXT    NOT NULL,
  payload      TEXT    NOT NULL,
  attempts     INTEGER NOT NULL DEFAULT 0,
  last_error   TEXT,
  published_at TEXT,
  failed_at    TEXT
);
```

The repository stores the order and its events in one transaction, then calls `after_commit` (the relay's drain, injected by `main/`):

```python
import json
import sqlite3
from dataclasses import asdict
from typing import Callable, Optional

from ...domain.order import Order
from .order_persistence_model import OrderLineRow, OrderRow, to_domain, to_rows
from .published_order_events import to_published


class SqlOrderRepository:
    def __init__(self, connection: sqlite3.Connection, after_commit: Callable[[], None] = lambda: None) -> None:
        self._db = connection
        self._after_commit = after_commit  # main passes the outbox relay's drain: publish right after the commit

    def find_by_id(self, order_id: str) -> Optional[Order]:
        row = self._db.execute("SELECT id, customer_id, status FROM orders WHERE id = ?", (order_id,)).fetchone()
        if row is None:
            return None
        lines = self._db.execute(
            "SELECT order_id, position, product_id, quantity, unit_price_cents FROM order_lines "
            "WHERE order_id = ? ORDER BY position",
            (order_id,),
        ).fetchall()
        return to_domain(OrderRow(*row), [OrderLineRow(*l) for l in lines])

    def save(self, order: Order) -> None:
        row, lines = to_rows(order)
        events = [to_published(event) for event in order.pull_events()]
        with self._db:  # one transaction: the order, its lines and its events (the outbox)
            self._db.execute(
                "INSERT INTO orders (id, customer_id, status) VALUES (?, ?, ?) "
                "ON CONFLICT (id) DO UPDATE SET customer_id = excluded.customer_id, status = excluded.status",
                row,
            )
            self._db.execute("DELETE FROM order_lines WHERE order_id = ?", (row.id,))
            self._db.executemany(
                "INSERT INTO order_lines (order_id, position, product_id, quantity, unit_price_cents) VALUES (?, ?, ?, ?, ?)",
                lines,
            )
            self._db.executemany(
                "INSERT INTO orders_outbox (type, payload) VALUES (?, ?)",
                [(event.type, json.dumps(asdict(event))) for event in events],
            )
        if events:
            self._after_commit()
```

The outbox gateway the relay reads. It has the relay's shape (a `Protocol`) without importing it:

```python
"""Orders' outbox, read by the relay that main wires (platform/events/outbox_relay). It has the shape the relay
expects (a Protocol) without importing it: a module never imports platform. The rows are written by SqlOrderRepository,
inside its transaction; this class only reads them and records what happened to each."""
import json
import sqlite3
from dataclasses import dataclass
from typing import Any

from .published_order_events import CONTRACTS


@dataclass(frozen=True)
class OrderOutboxRecord:
    id: int
    event: Any  # a published contract of orders
    attempts: int


class SqlOrderOutbox:
    def __init__(self, connection: sqlite3.Connection) -> None:
        self._db = connection

    def pending(self, limit: int) -> list[OrderOutboxRecord]:
        """The rows still to publish, oldest first."""
        rows = self._db.execute(
            "SELECT id, type, payload, attempts FROM orders_outbox "
            "WHERE published_at IS NULL AND failed_at IS NULL ORDER BY id LIMIT ?",
            (limit,),
        ).fetchall()
        return [OrderOutboxRecord(id, CONTRACTS[type](**json.loads(payload)), attempts) for id, type, payload, attempts in rows]

    def mark_published(self, id: int) -> None:
        with self._db:
            self._db.execute("UPDATE orders_outbox SET published_at = datetime('now') WHERE id = ?", (id,))

    def mark_failed(self, id: int, error: str, give_up: bool) -> None:
        """One more failed attempt; with give_up the row leaves the queue for good (and keeps its error)."""
        with self._db:
            self._db.execute(
                "UPDATE orders_outbox SET attempts = attempts + 1, last_error = ?, "
                "failed_at = CASE WHEN ? THEN datetime('now') END WHERE id = ?",
                (error, give_up, id),
            )
```

## The subscribers (loyalty)

```python
"""A driving adapter, like a controller: it turns orders' integration event into loyalty's own request.

Importing orders' PUBLISHED CONTRACT is the second legal crossing between modules (the first is a call to another
module's ports/input); orders never knows that loyalty exists. The event may arrive more than once (the outbox
delivers at least once): the use case counts it once.
"""
from shop.modules.orders.application.ports.published.order_placed_v1 import OrderPlacedV1

from ...application.interactors.award_points import AwardPointsInteractor, AwardPointsRequest


class OrderPlacedSubscriber:
    def __init__(self, award_points: AwardPointsInteractor) -> None:
        self._award_points = award_points

    def handle(self, event: OrderPlacedV1) -> None:
        self._award_points.execute(AwardPointsRequest(event.order_id, event.customer_id, event.total_cents))
```

```python
"""A driving adapter: it turns customers' integration event into loyalty's own request (the welcome bonus).

It imports customers' PUBLISHED CONTRACT only; customers never knows that loyalty exists. The event may arrive more
than once (the outbox delivers at least once): the use case counts it once.
"""
from shop.modules.customers.application.ports.published.customer_registered_v1 import CustomerRegisteredV1

from ...application.interactors.award_welcome_bonus import AwardWelcomeBonusInteractor, AwardWelcomeBonusRequest


class CustomerRegisteredSubscriber:
    def __init__(self, award_welcome_bonus: AwardWelcomeBonusInteractor) -> None:
        self._award_welcome_bonus = award_welcome_bonus

    def handle(self, event: CustomerRegisteredV1) -> None:
        self._award_welcome_bonus.execute(AwardWelcomeBonusRequest(event.customer_id))
```

The use case is loyalty's own, idempotent by the source of the award (the table's primary key is `(source, source_id)`):

```python
"""Awards the welcome bonus of a newly registered customer, once.

Like AwardPoints, it knows nothing of how it is called: the subscriber in infrastructure translates customers' event
into this request.
"""
from dataclasses import dataclass

from ...domain.points_award import PointsAward
from ..ports.output.award_repository import AwardRepository
from .award_points import AwardPointsResponse


@dataclass(frozen=True)
class AwardWelcomeBonusRequest:
    customer_id: str


class AwardWelcomeBonusInteractor:
    def __init__(self, awards: AwardRepository) -> None:
        self._awards = awards

    def execute(self, request: AwardWelcomeBonusRequest) -> AwardPointsResponse:
        award = PointsAward.welcome(request.customer_id)
        return AwardPointsResponse(awarded=self._awards.add(award), points=award.points)  # idempotent per customer
```

```python
"""The connection is created in platform/db and injected by main: this gateway never imports platform."""
import sqlite3

from ...domain.points_award import PointsAward


class SqlAwardRepository:
    def __init__(self, connection: sqlite3.Connection) -> None:
        self._db = connection

    def add(self, award: PointsAward) -> bool:
        with self._db:  # one transaction
            # ON CONFLICT DO NOTHING: a second award for the same source is ignored, never added and never replaced.
            cursor = self._db.execute(
                "INSERT INTO loyalty_awards (source, source_id, customer_id, points) VALUES (?, ?, ?, ?) "
                "ON CONFLICT (source, source_id) DO NOTHING",
                (award.source, award.source_id, award.customer_id, award.points),
            )
        return cursor.rowcount == 1

    def points_of(self, customer_id: str) -> int:
        row = self._db.execute(
            "SELECT COALESCE(SUM(points), 0) FROM loyalty_awards WHERE customer_id = ?", (customer_id,)
        ).fetchone()
        return int(row[0])
```

## The relay and the bus (platform/events)

```python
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
```

```python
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
```

## The wiring (main)

```python
"""MAIN COMPONENT (composition root): the ONLY place that knows every module and layer. Nothing imports it.

A factory, so tests can build the app without starting a server; __main__.py is the entry point.
It never reads the environment: __main__.py loads the configuration (config.py) and passes the values in.
"""
import asyncio
import json
import logging
import uuid
from contextlib import asynccontextmanager
from dataclasses import asdict
from typing import Any, Callable, Optional

from fastapi import FastAPI

from shop.main.compose import customers as customers_composition
from shop.main.compose import loyalty as loyalty_composition
from shop.main.compose import orders as orders_composition
from shop.main.locales import LOCALES
from shop.modules.customers.application.ports.published.customer_registered_v1 import CUSTOMER_REGISTERED_V1
from shop.modules.loyalty.infrastructure.gateways.sql_award_repository import SqlAwardRepository
from shop.modules.orders.application.ports.published.order_placed_v1 import ORDER_PLACED_V1
from shop.platform.db.connection import connect
from shop.platform.db.migrate import run_migrations
from shop.platform.events.in_process_bus import InProcessBus
from shop.platform.events.outbox_relay import OutboxRelay
from shop.platform.web.app import RouteHandlers, build_app

# An event whose delivery failed this many times is given up: kept in its outbox with the last error, and logged.
MAX_ATTEMPTS = 10


def report_outbox_error(error: Exception, event: Optional[Any], gave_up: bool) -> None:
    log = logging.getLogger("shop")
    if event is None:
        log.error("Outbox relay failed", exc_info=error)
    elif gave_up:
        log.error("Gave up delivering %s after %d attempts", event.type, MAX_ATTEMPTS, exc_info=error)
    else:
        log.warning("Delivery failed on %s, will retry: %s", event.type, error)


def create_app(
    db_path: Optional[str] = None,
    audit_log: Optional[Callable[[str], None]] = None,
    outbox_retry_seconds: Optional[float] = None,  # None: drain only after each commit (tests)
) -> FastAPI:
    # 1. Drivers (platform)
    db = connect(db_path or ":memory:")
    run_migrations(db, customers_composition.MIGRATIONS + orders_composition.MIGRATIONS + loyalty_composition.MIGRATIONS)
    new_id = lambda: str(uuid.uuid4())  # noqa: E731 — randomness is injected, never used by business rules
    bus = InProcessBus()
    drain = lambda: relay.drain()  # noqa: E731 — the relay needs the modules' outboxes, so it is created below

    # 2. Modules in dependency order. Two kinds of tie between modules: orders CALLS customers through its input
    #    port; loyalty REACTS to orders' and customers' published events, wired here as subscriptions. Each module
    #    stores its events in its own outbox, in the same transaction as its change; the relay publishes them.
    default_locale = LOCALES[0]
    customers = customers_composition.compose_customers(db, new_id, default_locale, after_commit=drain)
    orders = orders_composition.compose_orders(db, new_id, customers.get_customer, default_locale, after_commit=drain)
    loyalty = loyalty_composition.compose_loyalty(SqlAwardRepository(db))
    bus.subscribe(ORDER_PLACED_V1, loyalty.order_placed.handle)
    bus.subscribe(CUSTOMER_REGISTERED_V1, loyalty.customer_registered.handle)
    write_audit = audit_log or (lambda line: print(f"audit {line}", flush=True))
    bus.subscribe_all(lambda event: write_audit(json.dumps(asdict(event))))  # every integration event
    relay = OutboxRelay([customers.outbox, orders.outbox], bus, MAX_ATTEMPTS, report_outbox_error)

    # 3. Delivery
    app = build_app(
        RouteHandlers(customers.register_controller, customers.get_controller, orders.make_place_order, loyalty.get_points),
        LOCALES,
    )
    if outbox_retry_seconds is not None:
        app.router.lifespan_context = _retrying(relay.drain, outbox_retry_seconds)
    return app


def _retrying(drain: Callable[[], None], every_seconds: float):
    """The safety net: events whose delivery failed (or that a crash left behind) are retried while the app runs.
    On the server's event loop, like the handlers, so it never uses the connection at the same time as a request."""

    @asynccontextmanager
    async def lifespan(_app: FastAPI):
        async def loop() -> None:
            while True:
                drain()  # also delivers, at startup, what the previous process left in the outboxes
                await asyncio.sleep(every_seconds)

        task = asyncio.create_task(loop())
        try:
            yield
        finally:
            task.cancel()

    return lifespan
```

The entry point drains on a timer, for the retries:

```python
"""Entry point: python -m shop.main. Reads the configuration, builds the app and serves it. Nothing else.

The only module of the project that touches os.environ.
"""
import os

import uvicorn

from shop.main.app import create_app
from shop.main.config import load_config

# How often the outbox relay retries what failed. A fixed operational choice, not a setting.
OUTBOX_RETRY_SECONDS = 5

if __name__ == "__main__":
    config = load_config(os.environ)  # a wrong setting stops here, before anything starts
    app = create_app(config.db_path, outbox_retry_seconds=OUTBOX_RETRY_SECONDS)
    uvicorn.run(app, host="127.0.0.1", port=config.port)
```

## Tests

The repository and the outbox, against a real database:

```python
import sqlite3

import pytest

from shop.main.compose.orders import MIGRATIONS
from shop.modules.orders.application.ports.published.order_placed_v1 import OrderPlacedV1
from shop.modules.orders.domain.order import Order, OrderLine
from shop.modules.orders.infrastructure.gateways.sql_order_outbox import SqlOrderOutbox
from shop.modules.orders.infrastructure.gateways.sql_order_repository import SqlOrderRepository
from shop.platform.db.migrate import run_migrations


def database():
    db = sqlite3.connect(":memory:")
    run_migrations(db, MIGRATIONS)
    return db


def repository(after_commit=lambda: None):
    return SqlOrderRepository(database(), after_commit)


def test_round_trips_an_order_with_its_lines_in_order():
    repo = repository()
    repo.save(Order.create("o-1", "c-1", [OrderLine("p1", 2, 1000), OrderLine("p2", 1, 250)]))
    found = repo.find_by_id("o-1")
    assert [l.product_id for l in found.lines] == ["p1", "p2"] and found.total_cents == 2250


def test_saving_again_replaces_the_lines_instead_of_duplicating_them():
    repo = repository()
    repo.save(Order.create("o-1", "c-1", [OrderLine("p1", 2, 1000)]))
    repo.save(Order.create("o-1", "c-1", [OrderLine("p3", 1, 100)]))
    assert [l.product_id for l in repo.find_by_id("o-1").lines] == ["p3"]


def test_returns_none_for_a_missing_id():
    assert repository().find_by_id("missing") is None


def test_stores_the_recorded_event_in_the_outbox_and_drains_after_the_commit():
    db, drained = database(), []
    repo, outbox = SqlOrderRepository(db, lambda: drained.append(SqlOrderOutbox(db).pending(10))), SqlOrderOutbox(db)
    repo.save(Order.create("o-1", "c-1", [OrderLine("p1", 2, 1000)]))
    [record] = outbox.pending(10)
    assert (record.event, record.attempts) == (OrderPlacedV1("o-1", "c-1", 2000), 0)
    assert drained == [[record]]  # after_commit ran once the row was visible
    repo.save(repo.find_by_id("o-1"))  # a reconstituted order recorded nothing: no row, no drain
    assert len(outbox.pending(10)) == 1 and len(drained) == 1


def test_the_order_and_its_event_are_stored_together_or_not_at_all():
    db, drained = database(), []
    repo = SqlOrderRepository(db, lambda: drained.append(True))
    db.execute("DROP TABLE orders_outbox")  # the event cannot be stored
    with pytest.raises(sqlite3.OperationalError):
        repo.save(Order.create("o-1", "c-1", [OrderLine("p1", 1, 100)]))
    assert repo.find_by_id("o-1") is None and drained == []


def test_the_outbox_marks_published_and_failed_rows_and_gives_up_for_good():
    db = database()
    repo, outbox = SqlOrderRepository(db), SqlOrderOutbox(db)
    for order_id in ("o-1", "o-2", "o-3"):
        repo.save(Order.create(order_id, "c-1", [OrderLine("p1", 1, 100)]))
    first, second, third = outbox.pending(10)
    assert [first.id, second.id, third.id] == sorted([first.id, second.id, third.id])  # oldest first
    outbox.mark_published(first.id)
    outbox.mark_failed(second.id, "loyalty is down", give_up=False)
    outbox.mark_failed(third.id, "still down", give_up=True)
    [retry] = outbox.pending(10)
    assert (retry.id, retry.attempts) == (second.id, 1)
    assert db.execute("SELECT attempts, last_error FROM orders_outbox WHERE id = ?", (third.id,)).fetchone() == (1, "still down")
```

The relay:

```python
"""The relay against a fake store: no module, no database."""
from dataclasses import dataclass, field
from typing import Optional

import pytest

from shop.platform.events.outbox_relay import OutboxRelay


@dataclass(frozen=True)
class Event:
    type: str
    n: int


@dataclass
class Row:
    id: int
    event: Event
    attempts: int = 0
    published: bool = False
    failed: bool = False
    last_error: Optional[str] = None


@dataclass
class Store:
    rows: list = field(default_factory=list)

    def add(self, *events):
        for e in events:
            self.rows.append(Row(len(self.rows) + 1, e))

    def pending(self, limit):
        return [r for r in self.rows if not r.published and not r.failed][:limit]

    def mark_published(self, id):
        self.rows[id - 1].published = True

    def mark_failed(self, id, error, give_up):
        row = self.rows[id - 1]
        row.attempts, row.last_error, row.failed = row.attempts + 1, error, give_up


class Bus:
    def __init__(self, failing=()):
        self.delivered, self.failing = [], set(failing)

    def publish(self, event):
        if event.n in self.failing:
            raise RuntimeError(f"cannot deliver {event.n}")
        self.delivered.append(event.n)


def relay(stores, bus, max_attempts=3):
    errors = []
    return OutboxRelay(stores, bus, max_attempts, lambda e, ev, gave_up: errors.append((str(e), ev, gave_up))), errors


def test_publishes_every_store_in_id_order_and_marks_the_rows():
    a, b, bus = Store(), Store(), Bus()
    a.add(Event("a", 1), Event("a", 2))
    b.add(Event("b", 3))
    r, errors = relay([a, b], bus)
    r.drain()
    assert bus.delivered == [1, 2, 3] and errors == []
    assert a.pending(10) == [] and b.pending(10) == []
    r.drain()
    assert bus.delivered == [1, 2, 3]  # published once


def test_a_failed_delivery_stays_pending_and_a_later_drain_delivers_it():
    store, bus = Store(), Bus(failing={1})
    store.add(Event("a", 1), Event("a", 2))
    r, errors = relay([store], bus)
    r.drain()
    assert bus.delivered == [2] and [(row.id, row.attempts) for row in store.pending(10)] == [(1, 1)]
    assert errors == [("cannot deliver 1", Event("a", 1), False)]
    bus.failing.clear()
    r.drain()
    assert bus.delivered == [2, 1] and store.pending(10) == []


def test_gives_up_after_max_attempts_and_reports_it():
    store, bus = Store(), Bus(failing={1})
    store.add(Event("a", 1))
    r, errors = relay([store], bus, max_attempts=3)
    for _ in range(5):
        r.drain()
    assert store.rows[0].attempts == 3 and store.rows[0].failed and store.rows[0].last_error == "cannot deliver 1"
    assert [gave_up for _, _, gave_up in errors] == [False, False, True]


def test_a_broken_store_is_reported_and_never_raised():
    class Broken:
        def pending(self, limit):
            raise RuntimeError("db is down")

    store, bus = Store(), Bus()
    store.add(Event("a", 1))
    r, errors = relay([Broken(), store], bus)
    r.drain()  # does not raise
    assert errors == [("db is down", None, False)] and bus.delivered == [1]


def test_a_drain_triggered_by_a_subscriber_runs_after_the_current_one_never_inside_it():
    store = Store()
    store.add(Event("a", 1))

    class ReentrantBus(Bus):
        def publish(self, event):
            super().publish(event)
            if event.n == 1:  # a subscriber saved something that recorded a new event
                store.add(Event("a", 2))
                r.drain()

    bus = ReentrantBus()
    r, _ = relay([store], bus)
    r.drain()
    assert bus.delivered == [1, 2]


def test_max_attempts_must_be_positive():
    with pytest.raises(ValueError):
        relay([], Bus(), max_attempts=0)
```
