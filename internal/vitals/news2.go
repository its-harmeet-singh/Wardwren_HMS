// Package vitals holds vital-sign readings and scores them with NEWS2, the
// early-warning score published by the UK Royal College of Physicians.
// Only oxygen saturation scale 1 is implemented.
package vitals

import (
	"errors"
	"fmt"
	"math"
)

type Consciousness string

const (
	Alert   Consciousness = "alert"
	Altered Consciousness = "altered" // new confusion, or responds only to voice or pain, or unresponsive
)

type Reading struct {
	RespRate      int           `json:"respRate"`
	SpO2          int           `json:"spo2"`
	OnOxygen      bool          `json:"onOxygen"`
	Systolic      int           `json:"systolic"`
	Diastolic     int           `json:"diastolic"`
	Pulse         int           `json:"pulse"`
	Consciousness Consciousness `json:"consciousness"`
	Temperature   float64       `json:"temperature"`
}

type Result struct {
	Total     int // sum of all measures
	MaxSingle int // highest score of any one measure
}

// Validate rejects readings that are missing or not physically plausible.
func Validate(r Reading) error {
	for _, c := range []struct {
		name          string
		value, lo, hi float64
	}{
		{"Breathing rate", float64(r.RespRate), 1, 80},
		{"Oxygen saturation", float64(r.SpO2), 40, 100},
		{"Systolic pressure", float64(r.Systolic), 30, 300},
		{"Diastolic pressure", float64(r.Diastolic), 10, 200},
		{"Pulse", float64(r.Pulse), 10, 300},
		{"Temperature", r.Temperature, 25, 45},
	} {
		if math.IsNaN(c.value) || c.value < c.lo || c.value > c.hi {
			return fmt.Errorf("%s must be between %g and %g", c.name, c.lo, c.hi)
		}
	}
	if r.Diastolic >= r.Systolic {
		return errors.New("diastolic pressure must be lower than systolic")
	}
	if r.Consciousness != Alert && r.Consciousness != Altered {
		return errors.New("consciousness must be recorded")
	}
	return nil
}

// Score applies the NEWS2 table. The reading must already be valid.
func Score(r Reading) Result {
	var res Result
	add := func(points int) {
		res.Total += points
		res.MaxSingle = max(res.MaxSingle, points)
	}

	switch v := r.RespRate; {
	case v <= 8 || v >= 25:
		add(3)
	case v >= 21:
		add(2)
	case v <= 11:
		add(1)
	}
	switch v := r.SpO2; {
	case v <= 91:
		add(3)
	case v <= 93:
		add(2)
	case v <= 95:
		add(1)
	}
	if r.OnOxygen {
		add(2)
	}
	switch v := r.Systolic; {
	case v <= 90 || v >= 220:
		add(3)
	case v <= 100:
		add(2)
	case v <= 110:
		add(1)
	}
	switch v := r.Pulse; {
	case v <= 40 || v >= 131:
		add(3)
	case v >= 111:
		add(2)
	case v <= 50 || v >= 91:
		add(1)
	}
	if r.Consciousness != Alert {
		add(3)
	}
	// Work in tenths of a degree so that boundaries are exact.
	switch v := int(math.Round(r.Temperature * 10)); {
	case v <= 350:
		add(3)
	case v >= 391:
		add(2)
	case v <= 360 || v >= 381:
		add(1)
	}
	return res
}
