package simulator

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"hms/internal/store"
)

func TestTenMinutesOfActivity(t *testing.T) {
	ctx, now := context.Background(), time.Date(2026, 5, 1, 9, 0, 0, 0, time.Local)
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"), func() time.Time { return now }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s, err := New(ctx, st, func(time.Duration) {})
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := st.Alerts(ctx); len(a) != 0 {
		t.Fatalf("healthy patients start with %d alerts", len(a))
	}
	if v, _ := st.Monitor(ctx); len(v) == 0 {
		t.Fatal("no patients on the wards")
	}
	raised := false
	for range 600 {
		now = now.Add(time.Second)
		var known *store.Error
		if err := s.Step(ctx); err != nil && !errors.As(err, &known) {
			t.Fatal(err)
		}
		a, err := st.Alerts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		raised = raised || len(a) > 0
	}
	if !raised {
		t.Fatal("nobody deteriorated")
	}
	d, err := st.Dashboard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if d.Waiting == 0 && d.OldestEmergency == 0 {
		t.Fatal("the hospital is empty")
	}
}
