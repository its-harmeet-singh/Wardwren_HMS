package queue

import (
	"slices"
	"testing"
	"time"
)

func TestTriageOrder(t *testing.T) {
	at := func(m int) time.Time { return time.Unix(int64(m)*60, 0) }
	in := []Entry{{ID: 1, Level: 5, Arrived: at(0)}, {ID: 2, Level: 3, Arrived: at(1)}, {ID: 3, Level: 0, Arrived: at(9)},
		{ID: 4, Level: 2, Arrived: at(8)}, {ID: 5, Level: 1, Arrived: at(10)}, {ID: 6, Level: 3, Arrived: at(0)}}
	slices.SortFunc(in, Compare)
	var got []int64
	for _, e := range in {
		got = append(got, e.ID)
	}
	if want := []int64{5, 4, 3, 6, 2, 1}; !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestTargets(t *testing.T) {
	for level, want := range map[int]int{1: 0, 2: 10, 3: 60, 4: 120, 5: 240} {
		if got, ok := TargetWait(level); !ok || got != time.Duration(want)*time.Minute {
			t.Errorf("level %d: %v", level, got)
		}
	}
	if _, ok := TargetWait(0); ok {
		t.Error("untriaged patient has a target")
	}
}
