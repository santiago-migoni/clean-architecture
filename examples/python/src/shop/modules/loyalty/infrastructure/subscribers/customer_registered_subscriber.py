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
