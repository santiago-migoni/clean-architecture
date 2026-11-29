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
