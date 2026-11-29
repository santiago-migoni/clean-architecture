"""The same HTTP scenarios against the PRODUCTION composition root (real SQLite) and the TEST one (in-memory)."""
import json
import sqlite3

import pytest
from fastapi.testclient import TestClient

from shop.main.app import create_app
from shop.main.compose.loyalty import MIGRATIONS as LOYALTY_MIGRATIONS
from shop.main.testing import create_test_app


@pytest.fixture(params=["production", "in-memory"])
def client(request):
    app = create_app(":memory:", audit_log=lambda line: None) if request.param == "production" else create_test_app().app
    return TestClient(app, raise_server_exceptions=False)


def register(client, email="ada@example.com"):
    return client.post("/customers", json={"name": "Ada", "email": email})


def test_registers_a_customer_reads_it_back_and_404s_on_an_unknown_one(client):
    created = register(client, "ADA@example.com")
    assert created.status_code == 201
    found = client.get(f"/customers/{created.json()['customerId']}")
    assert found.status_code == 200 and found.json()["email"] == "ada@example.com"
    assert client.get("/customers/ghost").status_code == 404


def test_a_duplicate_email_is_409_and_the_first_customer_survives(client):
    first = register(client).json()["customerId"]
    second = register(client)
    assert second.status_code == 409
    assert second.json() == {"code": "EMAIL_ALREADY_REGISTERED", "message": "Email ada@example.com is already registered"}
    assert client.get(f"/customers/{first}").status_code == 200


def test_an_invalid_customer_is_400(client):
    response = client.post("/customers", json={"name": "Ada", "email": "nope"})
    assert response.status_code == 400 and response.json() == {"code": "INVALID_CUSTOMER", "message": "Customer email is not valid"}


def test_places_an_order_formatted_by_the_presenter(client):
    customer_id = register(client).json()["customerId"]
    items = [{"productId": "p1", "quantity": 3, "unitPriceCents": 250}, {"productId": "p2", "quantity": 1, "unitPriceCents": 1000}]
    response = client.post("/orders", json={"customerId": customer_id, "items": items})
    assert response.status_code == 201
    assert response.json()["statusLabel"] == "Pending" and response.json()["total"] == "$17.50"


def test_presenter_error_codes_become_http_statuses(client):
    customer_id = register(client).json()["customerId"]
    unknown = client.post("/orders", json={"customerId": "ghost", "items": [{"productId": "p1", "quantity": 1, "unitPriceCents": 1}]})
    assert unknown.status_code == 404 and unknown.json() == {"code": "CUSTOMER_NOT_FOUND", "message": "Customer ghost not found"}
    empty = client.post("/orders", json={"customerId": customer_id, "items": []})
    assert empty.status_code == 400 and empty.json()["code"] == "INVALID_ORDER"


def test_a_new_customer_gets_the_welcome_bonus_through_customers_published_event(client):
    customer_id = register(client).json()["customerId"]
    response = client.get(f"/loyalty/{customer_id}")
    assert (response.status_code, response.json()) == (200, {"customerId": customer_id, "points": 10})
    assert client.get("/loyalty/ghost").json() == {"customerId": "ghost", "points": 0}


def test_awards_loyalty_points_for_each_placed_order_through_orders_published_event(client):
    customer_id = register(client).json()["customerId"]
    item = lambda quantity, cents=250: {"productId": "p1", "quantity": quantity, "unitPriceCents": cents}  # noqa: E731
    client.post("/orders", json={"customerId": customer_id, "items": [item(3), item(1, 1000)]})  # $17.50 -> 17 points
    assert client.get(f"/loyalty/{customer_id}").json()["points"] == 27  # 10 welcome + 17
    client.post("/orders", json={"customerId": customer_id, "items": [item(2)]})  # $5.00 -> 5 points
    client.post("/orders", json={"customerId": customer_id, "items": []})  # not placed: no event, no points
    assert client.get(f"/loyalty/{customer_id}").json() == {"customerId": customer_id, "points": 32}


def test_answers_in_the_language_of_accept_language_and_in_english_when_it_is_not_spoken(client):
    es = {"accept-language": "es-AR,es;q=0.9,en;q=0.5"}
    customer_id = register(client).json()["customerId"]
    invalid = client.post("/customers", json={"name": "Ada", "email": "nope"}, headers=es)
    assert (invalid.status_code, invalid.json()) == (400, {"code": "INVALID_CUSTOMER", "message": "El email del cliente no es válido"})
    missing = client.get("/customers/ghost", headers=es)
    assert (missing.status_code, missing.json()) == (404, {"code": "CUSTOMER_NOT_FOUND", "message": "No existe el cliente ghost"})
    empty = client.post("/orders", json={"customerId": customer_id, "items": []}, headers=es)
    assert (empty.status_code, empty.json()) == (400, {"code": "INVALID_ORDER", "message": "El pedido debe tener al menos una línea"})
    placed = client.post("/orders", json={"customerId": customer_id, "items": [{"productId": "p1", "quantity": 1, "unitPriceCents": 250}]}, headers=es)
    assert placed.status_code == 201 and (placed.json()["statusLabel"], placed.json()["total"]) == ("Pendiente", "$2.50")
    malformed = client.post("/orders", content=b"{", headers={"content-type": "application/json", **es})
    assert (malformed.status_code, malformed.json()) == (400, {"code": "MALFORMED_JSON", "message": "JSON mal formado"})
    french = client.get("/customers/ghost", headers={"accept-language": "fr-FR,de;q=0.8"})
    assert french.json()["message"] == "Customer ghost not found"


def test_malformed_json_is_400_not_500(client):
    response = client.post("/orders", content=b"{", headers={"content-type": "application/json"})
    assert response.status_code == 400 and response.json() == {"code": "MALFORMED_JSON", "message": "Malformed JSON"}


def test_a_failing_subscriber_never_fails_the_change_and_a_later_drain_delivers_its_events(tmp_path, caplog):
    path = str(tmp_path / "shop.db")
    client = TestClient(create_app(path, audit_log=lambda line: None), raise_server_exceptions=False)
    with sqlite3.connect(path) as db:
        db.execute("DROP TABLE loyalty_awards")  # loyalty breaks; customers and orders must not notice
    customer_id = register(client).json()["customerId"]
    response = client.post("/orders", json={"customerId": customer_id, "items": [{"productId": "p1", "quantity": 4, "unitPriceCents": 250}]})
    assert response.status_code == 201 and response.json()["statusLabel"] == "Pending"
    assert "Delivery failed on customers.customer-registered.v1" in caplog.text
    assert "Delivery failed on orders.order-placed.v1" in caplog.text
    with sqlite3.connect(path) as db:  # loyalty is repaired
        db.executescript(next(m.sql for m in LOYALTY_MIGRATIONS if "loyalty_awards" in m.sql))
    register(client, "grace@example.com")  # any later commit (or the retry loop) drains the outboxes again
    assert client.get(f"/loyalty/{customer_id}").json()["points"] == 20  # 10 welcome + $10.00, delivered late


def test_a_failed_delivery_is_retried_on_the_in_memory_composition_too():
    test = create_test_app()
    client = TestClient(test.app)
    flaky = {"fail": True}

    def subscriber(event):
        if flaky.pop("fail", False):
            raise RuntimeError("down once")

    test.bus.subscribe("orders.order-placed.v1", subscriber)
    customer_id = register(client).json()["customerId"]
    placed = client.post("/orders", json={"customerId": customer_id, "items": [{"productId": "p1", "quantity": 1, "unitPriceCents": 250}]})
    assert placed.status_code == 201 and len(test.failures) == 1
    test.drain()
    types = [event.type for event in test.published]
    # at least once: the retry reaches every subscriber again; loyalty counts the order once
    assert types == ["customers.customer-registered.v1", "orders.order-placed.v1", "orders.order-placed.v1"]
    assert client.get(f"/loyalty/{customer_id}").json()["points"] == 12


def test_the_audit_log_records_every_integration_event():
    lines = []
    client = TestClient(create_app(":memory:", audit_log=lines.append))
    customer_id = register(client).json()["customerId"]
    order_id = client.post("/orders", json={"customerId": customer_id, "items": [{"productId": "p1", "quantity": 1, "unitPriceCents": 250}]}).json()["orderId"]
    assert [json.loads(line) for line in lines] == [
        {"customer_id": customer_id, "type": "customers.customer-registered.v1"},
        {"order_id": order_id, "customer_id": customer_id, "total_cents": 250, "type": "orders.order-placed.v1"},
    ]
