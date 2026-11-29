from shop.modules.customers.application.ports.published.customer_registered_v1 import CustomerRegisteredV1
from shop.modules.loyalty.application.interactors.award_welcome_bonus import AwardWelcomeBonusRequest
from shop.modules.loyalty.infrastructure.subscribers.customer_registered_subscriber import CustomerRegisteredSubscriber


def test_translates_customers_event_into_loyaltys_own_request():
    class AwardWelcomeBonus:
        requests = []

        def execute(self, request):
            self.requests.append(request)

    use_case = AwardWelcomeBonus()
    CustomerRegisteredSubscriber(use_case).handle(CustomerRegisteredV1("c-1"))
    assert use_case.requests == [AwardWelcomeBonusRequest("c-1")]
