"""Non-production gateway, same contract as the SQL one (one award per source)."""
from ....domain.points_award import PointsAward


class AwardInMemoryRepository:
    def __init__(self) -> None:
        self._by_source: dict[tuple[str, str], PointsAward] = {}

    def add(self, award: PointsAward) -> bool:
        key = (award.source, award.source_id)
        if key in self._by_source:
            return False
        self._by_source[key] = award
        return True

    def points_of(self, customer_id: str) -> int:
        return sum(a.points for a in self._by_source.values() if a.customer_id == customer_id)
