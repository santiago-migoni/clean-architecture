// Layer: application. Awards the welcome bonus of a new customer, once. Like AwardPoints, it knows nothing of how
// it is called: the subscriber in infrastructure translates customers' event into this request.
import { PointsAward } from '../../domain/points-award';
import type { IAwardRepository } from '../ports/output/award-repository';

export interface AwardWelcomeBonusRequest {
  customerId: string;
}

export interface AwardWelcomeBonusResponse {
  awarded: boolean; // false when this customer had already been welcomed
  points: number;
}

export class AwardWelcomeBonusInteractor {
  constructor(private readonly awards: IAwardRepository) {}

  async execute(request: AwardWelcomeBonusRequest): Promise<AwardWelcomeBonusResponse> {
    const award = PointsAward.welcome(request.customerId);
    const awarded = await this.awards.add(award); // idempotent: one welcome per customer
    return { awarded, points: award.points };
  }
}
