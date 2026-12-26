package vitals

import "testing"

func normal() Reading {
	return Reading{RespRate: 16, SpO2: 98, Systolic: 120, Diastolic: 80, Pulse: 70, Consciousness: Alert, Temperature: 37}
}

func TestScoreBoundaries(t *testing.T) {
	resp := func(v int) Reading { r := normal(); r.RespRate = v; return r }
	spo2 := func(v int) Reading { r := normal(); r.SpO2 = v; return r }
	sys := func(v int) Reading { r := normal(); r.Systolic = v; return r }
	pulse := func(v int) Reading { r := normal(); r.Pulse = v; return r }
	temp := func(v float64) Reading { r := normal(); r.Temperature = v; return r }
	oxygen, altered := normal(), normal()
	oxygen.OnOxygen = true
	altered.Consciousness = Altered

	for _, c := range []struct {
		name string
		r    Reading
		want int
	}{
		{"normal", normal(), 0},
		{"resp 8", resp(8), 3}, {"resp 9", resp(9), 1}, {"resp 11", resp(11), 1}, {"resp 12", resp(12), 0},
		{"resp 20", resp(20), 0}, {"resp 21", resp(21), 2}, {"resp 24", resp(24), 2}, {"resp 25", resp(25), 3},
		{"spo2 91", spo2(91), 3}, {"spo2 92", spo2(92), 2}, {"spo2 93", spo2(93), 2}, {"spo2 94", spo2(94), 1},
		{"spo2 95", spo2(95), 1}, {"spo2 96", spo2(96), 0},
		{"on oxygen", oxygen, 2},
		{"sys 90", sys(90), 3}, {"sys 91", sys(91), 2}, {"sys 100", sys(100), 2}, {"sys 101", sys(101), 1},
		{"sys 110", sys(110), 1}, {"sys 111", sys(111), 0}, {"sys 219", sys(219), 0}, {"sys 220", sys(220), 3},
		{"pulse 40", pulse(40), 3}, {"pulse 41", pulse(41), 1}, {"pulse 50", pulse(50), 1}, {"pulse 51", pulse(51), 0},
		{"pulse 90", pulse(90), 0}, {"pulse 91", pulse(91), 1}, {"pulse 110", pulse(110), 1}, {"pulse 111", pulse(111), 2},
		{"pulse 130", pulse(130), 2}, {"pulse 131", pulse(131), 3},
		{"altered", altered, 3},
		{"temp 35.0", temp(35.0), 3}, {"temp 35.1", temp(35.1), 1}, {"temp 36.0", temp(36.0), 1}, {"temp 36.1", temp(36.1), 0},
		{"temp 38.0", temp(38.0), 0}, {"temp 38.1", temp(38.1), 1}, {"temp 39.0", temp(39.0), 1}, {"temp 39.1", temp(39.1), 2},
	} {
		got := Score(c.r)
		if got.Total != c.want || got.MaxSingle != c.want {
			t.Errorf("%s: got %+v, want %d", c.name, got, c.want)
		}
	}
}

func TestScoreAddsUp(t *testing.T) {
	r := Reading{RespRate: 25, SpO2: 91, OnOxygen: true, Systolic: 90, Diastolic: 50, Pulse: 131, Consciousness: Altered, Temperature: 39.1}
	if got := Score(r); got.Total != 19 || got.MaxSingle != 3 {
		t.Fatalf("got %+v, want total 19, single 3", got)
	}
}

func TestValidate(t *testing.T) {
	if err := Validate(normal()); err != nil {
		t.Fatalf("normal reading rejected: %v", err)
	}
	for name, change := range map[string]func(*Reading){
		"oxygen above 100":      func(r *Reading) { r.SpO2 = 101 },
		"missing resp":          func(r *Reading) { r.RespRate = 0 },
		"missing pulse":         func(r *Reading) { r.Pulse = 0 },
		"missing temperature":   func(r *Reading) { r.Temperature = 0 },
		"fahrenheit":            func(r *Reading) { r.Temperature = 98.6 },
		"diastolic over":        func(r *Reading) { r.Diastolic = 130 },
		"missing consciousness": func(r *Reading) { r.Consciousness = "" },
	} {
		r := normal()
		change(&r)
		if Validate(r) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
