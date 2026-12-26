// Package medication holds the rules for allergies and dose times.
package medication

import (
	"strings"
	"time"
)

const (
	MaxPerDay = 4
	MaxDays   = 90
	// Window is how early a dose may be given, and how late before it is overdue.
	Window = time.Hour
)

// rounds are the hours at which a ward gives medicines, by doses per day.
var rounds = map[int][]int{1: {8}, 2: {8, 20}, 3: {8, 14, 20}, 4: {6, 12, 18, 22}}

// Schedule returns the time of every dose in a course, starting with the next
// ward round after start.
func Schedule(start time.Time, perDay, days int) []time.Time {
	hours := rounds[perDay]
	out := make([]time.Time, 0, perDay*days)
	y, m, d := start.Date()
	for day := 0; len(hours) > 0 && len(out) < perDay*days; day++ {
		for _, h := range hours {
			at := time.Date(y, m, d+day, h, 0, 0, 0, start.Location())
			if at.After(start) && len(out) < perDay*days {
				out = append(out, at)
			}
		}
	}
	return out
}

// AllergyMatch reports the first of a medicine's names or allergen groups that
// appears in the patient's recorded allergies. It prefers false alarms to
// silence, but cannot catch an allergy worded differently.
func AllergyMatch(recorded, medicine, allergens string) (string, bool) {
	recorded = strings.ToLower(recorded)
	for _, word := range append(strings.Split(allergens, ","), medicine) {
		if w := strings.TrimSpace(word); w != "" && strings.Contains(recorded, strings.ToLower(w)) {
			return w, true
		}
	}
	return "", false
}
