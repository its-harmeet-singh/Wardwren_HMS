package roster

import "testing"

func TestRested(t *testing.T) {
	for _, c := range []struct {
		today, tomorrow Period
		want            bool
	}{
		{Early, Early, true}, {Early, Night, true}, {Late, Late, true}, {Night, Night, true},
		{Late, Early, false}, {Night, Early, false}, {Night, Late, false},
	} {
		if got := Rested(c.today, c.tomorrow); got != c.want {
			t.Errorf("%s then %s: %v", c.today, c.tomorrow, got)
		}
	}
}
