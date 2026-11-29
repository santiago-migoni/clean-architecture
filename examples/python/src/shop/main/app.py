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
