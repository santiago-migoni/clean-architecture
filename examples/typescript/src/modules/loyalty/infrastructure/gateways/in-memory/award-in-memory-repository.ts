// Non-production implementation of IAwardRepository: the test composition root and the use case tests.
import type { IAwardRepository } from '../../../application/ports/output/award-repository';
import type { PointsAward } from '../../../domain/points-award';

export class AwardInMemoryRepository implements IAwardRepository {
  private readonly bySource = new Map<string, PointsAward>();

  async add(award: PointsAward): Promise<boolean> {
    const key = `${award.source}:${award.sourceId}`;
    if (this.bySource.has(key)) return false;
    this.bySource.set(key, award);
    return true;
  }

  async pointsOf(customerId: string): Promise<number> {
    return [...this.bySource.values()].filter((a) => a.customerId === customerId).reduce((sum, a) => sum + a.points, 0);
  }
}
