// Package roster holds the rules for shift planning.
package roster

type Period string

const (
	Early Period = "early" // 07:00 to 15:00
	Late  Period = "late"  // 15:00 to 23:00
	Night Period = "night" // 23:00 to 07:00
)

const (
	length  = 8
	MinRest = 11 // hours between two shifts
)

var starts = map[Period]int{Early: 7, Late: 15, Night: 23}

func Valid(p Period) bool { _, ok := starts[p]; return ok }

// Rested reports whether a shift leaves enough rest before one on the next day.
func Rested(today, tomorrow Period) bool {
	return 24+starts[tomorrow]-(starts[today]+length) >= MinRest
}
