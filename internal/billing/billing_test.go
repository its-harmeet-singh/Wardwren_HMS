package billing

import (
	"testing"
	"time"
)

func TestNights(t *testing.T) {
	at := func(d, h int) time.Time { return time.Date(2026, 3, d, h, 0, 0, 0, time.Local) }
	for _, c := range []struct {
		from, to time.Time
		want     int64
	}{{at(1, 9), at(1, 22), 0}, {at(1, 23), at(2, 1), 1}, {at(1, 9), at(4, 8), 3}, {at(1, 9), at(31, 9), 30}, {at(2, 1), at(1, 1), 0}} {
		if got := Nights(c.from, c.to); got != c.want {
			t.Errorf("%v to %v: %d nights, want %d", c.from, c.to, got, c.want)
		}
	}
}

func TestCover(t *testing.T) {
	for _, c := range [][3]int64{{10000, 80, 8000}, {101, 50, 51}, {999, 100, 999}, {0, 80, 0}} {
		if got := Cover(c[0], c[1]); got != c[2] {
			t.Errorf("%d%% of %d is %d", c[1], c[0], got)
		}
	}
}
