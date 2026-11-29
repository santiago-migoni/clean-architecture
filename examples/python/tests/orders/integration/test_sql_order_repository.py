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
