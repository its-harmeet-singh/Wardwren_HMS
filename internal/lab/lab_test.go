package lab

import "testing"

func TestFlag(t *testing.T) {
	lo, hi := 2.5, 6.5
	r := Range{3.5, 5.3, &lo, &hi}
	for v, want := range map[float64]Flag{2.5: Critical, 2.6: Low, 3.4: Low, 3.5: Normal, 5.3: Normal, 5.4: High, 6.4: High, 6.5: Critical} {
		if got := r.Flag(v); got != want {
			t.Errorf("%g: %s, want %s", v, got, want)
		}
	}
	if (Range{Low: 0, High: 5}).Flag(900) != High {
		t.Error("missing critical limit was applied")
	}
}
