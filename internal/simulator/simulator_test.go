package simulator

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"hms/internal/auth"
	"hms/internal/store"
)

func TestTenMinutesOfActivity(t *testing.T) {
	// The clock starts as in demo mode, then runs faster than real time.
	var clock Clock
	ctx, ahead := context.Background(), time.Duration(0)
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"), func() time.Time { return clock.Now().Add(ahead) }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s, err := New(ctx, st, clock.SetBehind)
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := st.Alerts(ctx); len(a) != 0 {
		t.Fatalf("healthy patients start with %d alerts", len(a))
	}
	if v, _ := st.Monitor(ctx); len(v) == 0 {
		t.Fatal("no patients on the wards")
	}
	for name, check := range map[string]func() (int, error){
		"prescriptions": func() (int, error) { l, err := st.ToDispense(ctx); return len(l), err },
		"lab work":      func() (int, error) { l, err := st.LabWork(ctx); return len(l), err },
		"medicines":     func() (int, error) { l, err := st.Medicines(ctx); return len(l), err },
		"doses":         func() (int, error) { l, err := st.Doses(ctx); return len(l), err },
		"accounts":      func() (int, error) { l, err := st.Accounts(ctx); return len(l), err },
		"invoices":      func() (int, error) { l, err := st.Invoices(ctx); return len(l), err },
		"operations":    func() (int, error) { l, err := st.Operations(ctx, ""); return len(l), err },
		"history": func() (int, error) {
			r, err := st.Report(ctx, time.Now().AddDate(0, 0, -historyDays).Format(time.DateOnly), "")
			return min(r.Discharges, int(r.Collected), r.Days[0].Emergency, r.EmergencySeen), err
		},
		"results": func() (int, error) { l, err := st.UnseenResults(ctx, s.demo[auth.Doctor]); return len(l), err },
	} {
		if n, err := check(); err != nil || n == 0 {
			t.Errorf("no %s after seeding (%v)", name, err)
		}
	}
	raised := false
	for range 600 {
		ahead += time.Second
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
