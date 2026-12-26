package medication

import (
	"testing"
	"time"
)

func TestScheduleStartsAtTheNextRound(t *testing.T) {
	start := time.Date(2026, 5, 1, 14, 0, 0, 0, time.UTC)
	got := Schedule(start, 3, 2)
	want := []string{"01 20:00", "02 08:00", "02 14:00", "02 20:00", "03 08:00", "03 14:00"}
	if len(got) != len(want) {
		t.Fatalf("got %d doses", len(got))
	}
	for i, w := range want {
		if got[i].Format("02 15:04") != w {
			t.Errorf("dose %d at %v, want %s", i, got[i], w)
		}
	}
	for n := 1; n <= MaxPerDay; n++ {
		if len(Schedule(start, n, 5)) != 5*n {
			t.Errorf("%d a day gives the wrong number of doses", n)
		}
	}
}

func TestAllergyMatch(t *testing.T) {
	for _, c := range []struct {
		recorded, name, groups string
		want                   bool
	}{
		{"PENICILLIN (rash)", "Amoxicillin", "penicillin", true},
		{"amoxicillin", "Amoxicillin", "", true},
		{"Peanuts", "Amoxicillin", "penicillin", false},
		{"", "Amoxicillin", "penicillin", false},
		{"Aspirin", "Ibuprofen", "aspirin, nsaid", true},
	} {
		if _, got := AllergyMatch(c.recorded, c.name, c.groups); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}
