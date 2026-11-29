// src/modules/loyalty/domain/points-award.ts
// Layer: domain. Dependencies: at most src/shared/.
// Points a customer earned, and why: an ORDER they placed or their WELCOME on registering. The order and the
// customer belong to other modules: they are referenced by id only, and loyalty keeps its own copy of the one
// number it needs (an order's total). Each (source, sourceId) earns once: that is what makes a repeated event safe.
import { InvalidPointsAwardError } from './errors/invalid-points-award-error';

export type AwardSource = 'ORDER' | 'WELCOME';

/** Critical Business Rule: a new customer earns 10 points. */
export const WELCOME_POINTS = 10;

export interface PointsAwardProps {
  source: AwardSource;
  sourceId: string; // the order id for ORDER, the customer id for WELCOME
  customerId: string;
  points: number;
}

export class PointsAward {
  private constructor(private readonly props: PointsAwardProps) {
    if (props.sourceId.trim() === '') throw new InvalidPointsAwardError('SOURCE_REQUIRED', 'An award must reference what earned it');
    if (props.customerId.trim() === '') throw new InvalidPointsAwardError('CUSTOMER_REQUIRED', 'An award must reference a customer');
    if (!Number.isInteger(props.points) || props.points < 0) throw new InvalidPointsAwardError('INVALID_TOTAL', 'Points must be a non-negative integer');
  }

  // Critical Business Rule: one point per whole dollar spent.
  static forOrder(orderId: string, customerId: string, totalCents: number): PointsAward {
    if (!Number.isInteger(totalCents) || totalCents < 0) throw new InvalidPointsAwardError('INVALID_TOTAL', 'An order total must be a non-negative integer (cents)');
    return new PointsAward({ source: 'ORDER', sourceId: orderId, customerId, points: Math.floor(totalCents / 100) });
  }

  // Once per customer: the customer is its own source.
  static welcome(customerId: string): PointsAward {
    return new PointsAward({ source: 'WELCOME', sourceId: customerId, customerId, points: WELCOME_POINTS });
  }

  static reconstitute(props: PointsAwardProps): PointsAward {
    return new PointsAward(props);
  }

  get source(): AwardSource { return this.props.source; }
  get sourceId(): string { return this.props.sourceId; }
  get customerId(): string { return this.props.customerId; }
  get points(): number { return this.props.points; }
}
