package observation

import "math"

type RarityFlag int

const (
	SurprisalConstant float64 = 3.7
)

const (
	NoRarity        RarityFlag = 0b00000
	RareType        RarityFlag = 0b00001
	RareOperator    RarityFlag = 0b00010
	RareCountry     RarityFlag = 0b00100
	RareOrigin      RarityFlag = 0b01000
	RareDestination RarityFlag = 0b10000

	TocRarityMask RarityFlag = RareType | RareOperator | RareCountry
	OdRarityMask  RarityFlag = RareOrigin | RareDestination
)

// RarityNotifyToggles selects which rarity dimensions may trigger desktop notifications.
type RarityNotifyToggles struct {
	Type        bool
	Operator    bool
	Country     bool
	Origin      bool
	Destination bool
}

func isRare(thisCount int, totalCount int) bool {
	return surprisal(thisCount, totalCount)
}

// surprisal score returns how many powers of 10 an event is from being
// guaranteed:
//
// Fraction  | Surprisal Score | Meaning
// ----------|-----------------|--------------------------
// 1/1       | 0               | Expected (zero surprise)
// 1/10      | 1               | Moderately surprising
// 1/100     | 2               | Very surprising
// 1/1000    | 3               | Rare
// 1/1000000 | 6               | Extreme outlier
//
// SurprisalConstant should be pegged to one of these levels.
func surprisal(thisCount int, totalCount int) bool {
	return math.Log10(float64(totalCount)/float64(thisCount)) > SurprisalConstant
}
