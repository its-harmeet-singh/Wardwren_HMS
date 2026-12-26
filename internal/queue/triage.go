// Package queue holds the ordering rules for emergency triage.
package queue

import (
	"cmp"
	"time"
)

// Entry is a waiting emergency patient. Level is 1 (most urgent) to 5, or 0
// while awaiting triage.
type Entry struct {
	ID      int64
	Level   int
	Arrived time.Time
}

var targets = map[int]time.Duration{
	1: 0, 2: 10 * time.Minute, 3: 60 * time.Minute, 4: 120 * time.Minute, 5: 240 * time.Minute,
}

// TargetWait returns the longest acceptable wait for a triage level.
func TargetWait(level int) (time.Duration, bool) {
	d, ok := targets[level]
	return d, ok
}

// Compare orders by urgency, then arrival. Untriaged patients could be
// seriously ill, so they come before levels 3 to 5.
func Compare(a, b Entry) int {
	return cmp.Or(cmp.Compare(rank(a.Level), rank(b.Level)), a.Arrived.Compare(b.Arrived), cmp.Compare(a.ID, b.ID))
}

func rank(level int) float64 {
	if level == 0 {
		return 2.5
	}
	return float64(level)
}
