// Package billing holds the arithmetic of hospital bills. Money is in cents.
package billing

import "time"

// Nights counts the midnights between two moments, in the first one's time zone.
func Nights(from, to time.Time) int64 {
	day := func(t time.Time) time.Time {
		y, m, d := t.In(from.Location()).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	return max(0, int64(day(to).Sub(day(from)).Hours()/24))
}

// Cover is the insured part of an amount, rounded to the nearest cent.
func Cover(amount, percent int64) int64 { return (amount*percent + 50) / 100 }
