// Package lab flags laboratory results against a reference range.
package lab

type Flag string

const (
	Normal   Flag = "normal"
	Low      Flag = "low"
	High     Flag = "high"
	Critical Flag = "critical"
)

// Range is a test's reference range. The critical limits are optional.
type Range struct {
	Low          float64  `json:"low"`
	High         float64  `json:"high"`
	CriticalLow  *float64 `json:"criticalLow"`
	CriticalHigh *float64 `json:"criticalHigh"`
}

func (r Range) Flag(v float64) Flag {
	switch {
	case r.CriticalLow != nil && v <= *r.CriticalLow, r.CriticalHigh != nil && v >= *r.CriticalHigh:
		return Critical
	case v < r.Low:
		return Low
	case v > r.High:
		return High
	}
	return Normal
}
