package observation

import "math"

type RarityFlag int

const (
	SurprisalConstant float64 = 3.0
)

const (
	NoRarity     RarityFlag = 0b000
	RareType     RarityFlag = 0b001
	RareOperator RarityFlag = 0b010
	RareCountry  RarityFlag = 0b100
)

// RarityNotifyToggles selects which rarity dimensions may trigger desktop notifications.
type RarityNotifyToggles struct {
	Type, Operator, Country bool
}

func isRare(thisCount int, totalCount int) bool {
	return surprisal(thisCount, totalCount)
}

// surprisal score returns how many powers of 10 an event is from being
// guaranteed:
//
// Fraction  | Surprisal Score | Meaning
// 1/1       | 0               | Expected (zero surprise)
// 1/10      | 1               | Moderately surprising
// 1/100     | 2               | Very surprising
// 1/1000    | 3               | Rare
// 1/1000000 | 6               | Extreme outlier
//
// SurprisalConstant should be pegged to one of these levels.
func surprisal(thisCount int, totalCount int) bool {
	return SurprisalConstant < math.Log10(float64(totalCount/thisCount))
}
