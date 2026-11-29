import { describe, it, expect, vi } from 'vitest';
import { CustomerRegisteredSubscriber } from '@/modules/loyalty/infrastructure/subscribers/customer-registered-subscriber';
import type { AwardWelcomeBonusInteractor } from '@/modules/loyalty/application/interactors/award-welcome-bonus';

describe('CustomerRegisteredSubscriber', () => {
  it("translates customers' event into loyalty's own request", async () => {
    const useCase = { execute: vi.fn().mockResolvedValue({ awarded: true, points: 10 }) };
    await new CustomerRegisteredSubscriber(useCase as unknown as AwardWelcomeBonusInteractor)
      .handle({ type: 'customers.customer-registered.v1', customerId: 'c-1' });
    expect(useCase.execute).toHaveBeenCalledWith({ customerId: 'c-1' });
  });
});
