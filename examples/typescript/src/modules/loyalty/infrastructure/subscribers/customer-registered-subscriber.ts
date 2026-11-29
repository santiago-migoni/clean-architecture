// src/modules/loyalty/infrastructure/subscribers/customer-registered-subscriber.ts
// Layer: infrastructure — a driving adapter for customers' published event, like OrderPlacedSubscriber for orders'.
// customers never knows that loyalty exists.
import type { CustomerRegisteredV1 } from '../../../customers/application/ports/published/customer-registered-v1';
import type { AwardWelcomeBonusInteractor } from '../../application/interactors/award-welcome-bonus';

export class CustomerRegisteredSubscriber {
  constructor(private readonly awardWelcomeBonus: AwardWelcomeBonusInteractor) {}

  async handle(event: CustomerRegisteredV1): Promise<void> {
    await this.awardWelcomeBonus.execute({ customerId: event.customerId });
  }
}
