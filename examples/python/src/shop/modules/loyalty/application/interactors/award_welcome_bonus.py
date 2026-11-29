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
