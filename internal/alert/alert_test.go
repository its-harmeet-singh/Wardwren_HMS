package alert

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func TestSeverity(t *testing.T) {
	for _, c := range []struct {
		total, single int
		want          Severity
	}{{0, 0, None}, {4, 2, None}, {3, 3, Urgent}, {5, 2, Urgent}, {6, 3, Urgent}, {7, 2, Critical}, {12, 3, Critical}} {
		if got := SeverityOf(c.total, c.single); got != c.want {
			t.Errorf("SeverityOf(%d,%d)=%v want %v", c.total, c.single, got, c.want)
		}
	}
}

func TestNoAlertForNormalReading(t *testing.T) {
	if Next(nil, None, 1, t0) != nil {
		t.Fatal("alert raised for a normal reading")
	}
}

func TestWorseningKeepsOneAlertAndItsClock(t *testing.T) {
	a := Next(nil, Urgent, 5, t0)
	b := Next(a, Critical, 9, t0.Add(time.Minute))
	if b.Severity != Critical || b.Score != 9 || !b.RaisedAt.Equal(t0) {
		t.Fatalf("got %+v", b)
	}
}

func TestAcknowledgedAlertReopensOnlyWhenItWorsens(t *testing.T) {
	a := Next(nil, Urgent, 5, t0)
	a.Status = Acknowledged
	if b := Next(a, Urgent, 6, t0.Add(time.Minute)); b.Status != Acknowledged {
		t.Fatal("same severity reopened the alert")
	}
	c := Next(a, Critical, 8, t0.Add(3*time.Minute))
	if c.Status != Open || !c.RaisedAt.Equal(t0.Add(3*time.Minute)) {
		t.Fatalf("got %+v", c)
	}
}

func TestClosesAfterTwoNormalReadingsInARow(t *testing.T) {
	a := Next(nil, Urgent, 5, t0)
	a = Next(a, None, 2, t0)
	if a.Status == Closed {
		t.Fatal("closed after one")
	}
	a = Next(a, Urgent, 5, t0)
	a = Next(a, None, 2, t0)
	if a.Status == Closed {
		t.Fatal("streak was not reset")
	}
	if a = Next(a, None, 1, t0); a.Status != Closed {
		t.Fatal("still open after two")
	}
}

func TestLevel(t *testing.T) {
	a := *Next(nil, Urgent, 5, t0)
	for after, want := range map[time.Duration]int{
		0: 0, 2*time.Minute - 1: 0, 2 * time.Minute: 1, 5*time.Minute - 1: 1, 5 * time.Minute: 2,
	} {
		if got := Level(a, t0.Add(after)); got != want {
			t.Errorf("after %v: %d want %d", after, got, want)
		}
	}
	a.Status = Acknowledged
	if Level(a, t0.Add(time.Hour)) != 0 {
		t.Error("acknowledged alert escalated")
	}
}
