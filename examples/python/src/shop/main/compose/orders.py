"""Composition of the orders module."""
import sqlite3
from dataclasses import dataclass
from pathlib import Path
from typing import Callable

import shop.modules.orders.infrastructure.gateways as orders_gateways
from shop.modules.customers.application.ports.input.get_customer import GetCustomer
from shop.modules.orders.application.interactors.place_order import PlaceOrderInteractor
from shop.modules.orders.infrastructure.controllers.place_order_controller import PlaceOrderController
from shop.modules.orders.infrastructure.gateways.customer_lookup_gateway import CustomerLookupGateway
from shop.modules.orders.infrastructure.gateways.sql_order_outbox import SqlOrderOutbox
from shop.modules.orders.infrastructure.gateways.sql_order_repository import SqlOrderRepository
from shop.modules.orders.infrastructure.presenters.place_order_messages import PLACE_ORDER_MESSAGES
from shop.modules.orders.infrastructure.presenters.place_order_presenter import PlaceOrderPresenter
from shop.platform.db.migrate import Migration
from shop.platform.i18n.translator import create_translator

MIGRATIONS = [
    Migration(f"orders/{p.stem}", p.read_text())
    for p in sorted((Path(orders_gateways.__file__).parent / "migrations").glob("*.sql"))
]


@dataclass(frozen=True)
class OrdersModule:
    make_place_order: Callable[[str], tuple[PlaceOrderPresenter, PlaceOrderController]]
    outbox: SqlOrderOutbox  # read by the relay main wires: orders announces, never knows who listens


def compose_orders(
    db: sqlite3.Connection,
    new_id: Callable[[], str],
    get_customer: GetCustomer,  # customers' INPUT port: the only legal cross-module link
    default_locale: str,
    after_commit: Callable[[], None],  # the outbox relay's drain
) -> OrdersModule:
    orders = SqlOrderRepository(db, after_commit)
    customers = CustomerLookupGateway(get_customer)
    t = create_translator(PLACE_ORDER_MESSAGES, default_locale)

    def make_place_order(locale: str) -> tuple[PlaceOrderPresenter, PlaceOrderController]:
        # Presenters are stateful: a NEW presenter + interactor + controller per request, in the request's locale.
        presenter = PlaceOrderPresenter(t, locale)
        interactor = PlaceOrderInteractor(presenter, orders, customers, new_id)
        return presenter, PlaceOrderController(interactor)

    return OrdersModule(make_place_order, SqlOrderOutbox(db))
