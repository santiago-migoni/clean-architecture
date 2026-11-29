import pytest

from shop.modules.loyalty.domain.errors import InvalidPointsAwardError
from shop.modules.loyalty.domain.points_award import WELCOME_POINTS, PointsAward
from shop.shared.domain_error import DomainError


@pytest.mark.parametrize("cents, points", [(0, 0), (99, 0), (100, 1), (1750, 17), (123456, 1234)])
def test_one_point_per_whole_dollar(cents, points):
    assert PointsAward.for_order("o-1", "c-1", cents) == PointsAward("ORDER", "o-1", "c-1", points)


def test_a_new_customer_gets_10_welcome_points_once_per_customer():
    assert WELCOME_POINTS == 10
    assert PointsAward.welcome("c-1") == PointsAward("WELCOME", "c-1", "c-1", 10)


@pytest.mark.parametrize(
    "order_id, customer_id, cents, reason",
    [("", "c-1", 100, "SOURCE_REQUIRED"), ("o-1", " ", 100, "CUSTOMER_REQUIRED"), ("o-1", "c-1", -1, "INVALID_TOTAL"), ("o-1", "c-1", 1.5, "INVALID_TOTAL")],
)
def test_rejects_an_invalid_award_with_a_stable_reason(order_id, customer_id, cents, reason):
    with pytest.raises(InvalidPointsAwardError) as raised:
        PointsAward.for_order(order_id, customer_id, cents)
    assert raised.value.reason == reason


def test_rejects_an_unknown_source_and_a_welcome_without_a_customer():
    with pytest.raises(InvalidPointsAwardError) as raised:
        PointsAward("REFERRAL", "r-1", "c-1", 5)  # type: ignore[arg-type]
    assert raised.value.reason == "SOURCE_REQUIRED"
    with pytest.raises(InvalidPointsAwardError):
        PointsAward.welcome(" ")


def test_the_domain_error_comes_from_the_shared_kernel():
    assert issubclass(InvalidPointsAwardError, DomainError)
