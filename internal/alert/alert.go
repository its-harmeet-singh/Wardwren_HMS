// Package alert decides when a patient's readings raise, worsen, escalate or
// close an alert.
package alert

import "time"

type Severity int

const (
	None Severity = iota
	Urgent
	Critical
)

type Status string

const (
	Open         Status = "open"
	Acknowledged Status = "acknowledged"
	Closed       Status = "closed"
)

const (
	doctorsAfter   = 2 * time.Minute
	dashboardAfter = 5 * time.Minute
	closeAfter     = 2 // normal readings in a row
)

type State struct {
	Severity     Severity
	Status       Status
	Score        int
	RaisedAt     time.Time // when the current unacknowledged period began
	NormalStreak int
}

func SeverityOf(total, maxSingle int) Severity {
	switch {
	case total >= 7:
		return Critical
	case total >= 5 || maxSingle >= 3:
		return Urgent
	}
	return None
}

// Next returns the alert after a new reading, or nil if there is none.
// cur is the patient's unclosed alert, or nil. cur is not modified.
func Next(cur *State, sev Severity, score int, now time.Time) *State {
	if cur == nil {
		if sev == None {
			return nil
		}
		return &State{Severity: sev, Status: Open, Score: score, RaisedAt: now}
	}
	n := *cur
	n.Score = score
	if sev == None {
		n.NormalStreak++
		if n.NormalStreak >= closeAfter {
			n.Status = Closed
		}
		return &n
	}
	n.NormalStreak = 0
	if sev > n.Severity {
		n.Severity = sev
		if n.Status == Acknowledged {
			n.Status = Open
			n.RaisedAt = now
		}
	}
	return &n
}

// Level reports how far an unanswered alert has escalated: 0 ward nurses,
// 1 also doctors, 2 also flagged on the dashboard.
func Level(s State, now time.Time) int {
	if s.Status != Open {
		return 0
	}
	switch waited := now.Sub(s.RaisedAt); {
	case waited >= dashboardAfter:
		return 2
	case waited >= doctorsAfter:
		return 1
	}
	return 0
}
