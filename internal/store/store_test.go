package store

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"hms/internal/alert"
	"hms/internal/auth"
	"hms/internal/vitals"
)

var ctx = context.Background()

type fixture struct {
	*Store
	t             *testing.T
	mu            sync.Mutex
	clock         time.Time
	path          string
	nurse, doctor Actor
	ward          int64
	beds          []int64
}

func (f *fixture) now() time.Time { f.mu.Lock(); defer f.mu.Unlock(); return f.clock }
func (f *fixture) advance(d time.Duration) {
	f.mu.Lock()
	f.clock = f.clock.Add(d)
	f.mu.Unlock()
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantKind(t *testing.T, err error, k Kind) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || e.Kind != k {
		t.Fatalf("got error %v, want kind %v", err, k)
	}
}

func setup(t *testing.T) *fixture {
	f := &fixture{t: t, clock: time.Date(2026, 3, 1, 10, 0, 0, 0, time.Local), path: filepath.Join(t.TempDir(), "t.db")}
	f.Store = must[*Store](t)(Open(f.path, f.now, nil))
	t.Cleanup(func() { f.Close() })
	id := must[int64](t)
	f.ward = id(f.CreateWard(ctx, System, "General", "GEN"))
	for range 3 {
		f.beds = append(f.beds, id(f.AddBed(ctx, System, f.ward)))
	}
	f.nurse = Actor{ID: id(f.CreateStaff(ctx, System, NewStaff{Username: "n", Name: "Nurse", Role: auth.Nurse, Password: "password123"})), Name: "Nurse"}
	f.doctor = Actor{ID: id(f.CreateStaff(ctx, System, NewStaff{Username: "d", Name: "Doctor", Role: auth.Doctor, Password: "password123"})), Name: "Doctor"}
	return f
}

func (f *fixture) patient(name string) int64 {
	f.t.Helper()
	return must[int64](f.t)(f.CreatePatient(ctx, System, PatientInput{Name: name, Sex: "female"}))
}

func (f *fixture) request(name string) int64 {
	f.t.Helper()
	return must[int64](f.t)(f.RequestAdmission(ctx, f.doctor, f.patient(name), f.ward, "observation"))
}

func (f *fixture) admit(name string, bed int64) int64 {
	f.t.Helper()
	a := f.request(name)
	ok(f.t, f.ReserveBed(ctx, f.nurse, a, bed))
	ok(f.t, f.ConfirmArrival(ctx, f.nurse, a))
	return a
}

func (f *fixture) bedState(id int64) string {
	var s string
	ok(f.t, f.db.QueryRow(`SELECT state FROM beds WHERE id=?`, id).Scan(&s))
	return s
}

// race runs fn n times at once and returns how many succeeded.
func race(n int, fn func(i int) error) (won int) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			if fn(i) == nil {
				mu.Lock()
				won++
				mu.Unlock()
			}
		})
	}
	close(start)
	wg.Wait()
	return won
}

func TestOneBedGoesToOnePatient(t *testing.T) {
	f := setup(t)
	var adm []int64
	for i := range 20 {
		adm = append(adm, f.request(string(rune('A'+i))))
	}
	if won := race(20, func(i int) error { return f.ReserveBed(ctx, f.nurse, adm[i], f.beds[0]) }); won != 1 {
		t.Fatalf("%d patients got the bed", won)
	}
}

func TestDatabaseRefusesASharedBed(t *testing.T) {
	f := setup(t)
	f.admit("A", f.beds[0])
	_, err := f.db.Exec(`INSERT INTO admissions(patient_id,ward_id,bed_id,state,reason,requested_at) VALUES(?,?,?,'active','',0)`,
		f.patient("B"), f.ward, f.beds[0])
	if err == nil {
		t.Fatal("database accepted two patients in one bed")
	}
}

func TestCallNextGivesEachPatientToOneDoctor(t *testing.T) {
	f := setup(t)
	dep := must[[]Department](t)(f.Departments(ctx))[0].ID
	for _, n := range []string{"A", "B", "C"} {
		_, err := f.IssueToken(ctx, System, f.patient(n), dep)
		ok(t, err)
	}
	seen := map[int64]int{}
	var mu sync.Mutex
	won := race(10, func(i int) error {
		d := must[int64](t)(f.CreateStaff(ctx, System, NewStaff{Username: "doc" + string(rune('a'+i)), Name: "X", Role: auth.Doctor, Password: "password123"}))
		id, err := f.CallNext(ctx, Actor{ID: d, Name: "X"}, dep)
		if err == nil {
			mu.Lock()
			seen[id]++
			mu.Unlock()
		}
		return err
	})
	if won != 3 || len(seen) != 3 {
		t.Fatalf("won %d, distinct %d; want 3 and 3", won, len(seen))
	}
}

func TestTokenNumbersRestartDaily(t *testing.T) {
	f := setup(t)
	dep := must[[]Department](t)(f.Departments(ctx))[0].ID
	issue := func(n string) int { return must[Token](t)(f.IssueToken(ctx, System, f.patient(n), dep)).Number }
	if a, b := issue("A"), issue("B"); a != 1 || b != 2 {
		t.Fatalf("got %d,%d", a, b)
	}
	f.advance(24 * time.Hour)
	if n := issue("C"); n != 1 {
		t.Fatalf("next day started at %d", n)
	}
}

func TestTransferIsOneStep(t *testing.T) {
	f := setup(t)
	a, b := f.admit("A", f.beds[0]), f.admit("B", f.beds[1])
	wantKind(t, f.Transfer(ctx, f.nurse, a, f.beds[1]), Conflict)
	if f.bedState(f.beds[0]) != "occupied" {
		t.Fatal("failed transfer changed the old bed")
	}
	ok(t, f.Transfer(ctx, f.nurse, a, f.beds[2]))
	if f.bedState(f.beds[0]) != "cleaning" || f.bedState(f.beds[2]) != "occupied" {
		t.Fatal("beds are wrong after transfer")
	}
	ok(t, f.Discharge(ctx, f.doctor, b, leaving))
	if f.bedState(f.beds[1]) != "cleaning" {
		t.Fatal("bed was not sent to cleaning")
	}
	ok(t, f.MarkClean(ctx, f.nurse, f.beds[1]))
	if f.bedState(f.beds[1]) != "free" {
		t.Fatal("bed is not free")
	}
}

func TestReservationExpires(t *testing.T) {
	f := setup(t)
	a := f.request("A")
	ok(t, f.ReserveBed(ctx, f.nurse, a, f.beds[0]))
	f.advance(31 * time.Minute)
	wantKind(t, f.ConfirmArrival(ctx, f.nurse, a), Conflict)
	ok(t, f.Tick(ctx))
	if f.bedState(f.beds[0]) != "free" {
		t.Fatal("bed is stuck")
	}
	ok(t, f.ReserveBed(ctx, f.nurse, a, f.beds[0]))
	ok(t, f.ConfirmArrival(ctx, f.nurse, a))
}

func TestPatientCannotBeAdmittedTwice(t *testing.T) {
	f := setup(t)
	p := f.patient("A")
	_, err := f.RequestAdmission(ctx, f.doctor, p, f.ward, "x")
	ok(t, err)
	_, err = f.RequestAdmission(ctx, f.doctor, p, f.ward, "x")
	wantKind(t, err, Conflict)
}

func ill() vitals.Reading {
	return vitals.Reading{RespRate: 26, SpO2: 90, Systolic: 95, Diastolic: 60, Pulse: 120, Consciousness: vitals.Alert, Temperature: 38.5}
}

func TestAlertSurvivesRestartAndClosesOnDischarge(t *testing.T) {
	f := setup(t)
	a := f.admit("A", f.beds[0])
	ok(t, f.RecordVitals(ctx, f.nurse, a, "nurse", ill()))
	ok(t, f.RecordVitals(ctx, f.nurse, a, "nurse", ill()))
	f.Close()
	f.advance(3 * time.Minute)
	f.Store = must[*Store](t)(Open(f.path, f.now, nil))

	list := must[[]AlertView](t)(f.Alerts(ctx))
	if len(list) != 1 || list[0].Severity != alert.Critical || list[0].Level != 1 {
		t.Fatalf("got %+v", list)
	}
	ok(t, f.Acknowledge(ctx, f.nurse, list[0].ID))
	wantKind(t, f.Acknowledge(ctx, f.doctor, list[0].ID), Conflict)
	ok(t, f.Discharge(ctx, f.doctor, a, leaving))
	if list = must[[]AlertView](t)(f.Alerts(ctx)); len(list) != 0 {
		t.Fatal("alert is still open after discharge")
	}
	wantKind(t, f.RecordVitals(ctx, f.nurse, a, "nurse", ill()), Conflict)
}

func TestEscalationIsAnnouncedOnce(t *testing.T) {
	f := setup(t)
	ok(t, f.RecordVitals(ctx, f.nurse, f.admit("A", f.beds[0]), "nurse", ill()))
	ok(t, f.Tick(ctx))
	told := 0
	f.announce = func(topic string) {
		if topic == TopicAlerts {
			told++
		}
	}
	f.advance(2 * time.Minute)
	ok(t, f.Tick(ctx))
	ok(t, f.Tick(ctx))
	if told != 1 {
		t.Fatalf("announced %d times", told)
	}
}

func TestAdmissionLeavesEmergencyQueue(t *testing.T) {
	f := setup(t)
	p := f.patient("A")
	_, err := f.EmergencyArrive(ctx, f.nurse, p, "chest pain")
	ok(t, err)
	a := must[int64](t)(f.RequestAdmission(ctx, f.doctor, p, f.ward, "x"))
	ok(t, f.ReserveBed(ctx, f.nurse, a, f.beds[0]))
	if len(must[[]EmergencyView](t)(f.Emergency(ctx))) != 1 {
		t.Fatal("left the queue before arriving on the ward")
	}
	ok(t, f.ConfirmArrival(ctx, f.nurse, a))
	if len(must[[]EmergencyView](t)(f.Emergency(ctx))) != 0 {
		t.Fatal("still in the emergency queue")
	}
}

func TestAuditIsWrittenAndCannotBeChanged(t *testing.T) {
	f := setup(t)
	p := f.patient("A")
	ok(t, f.LogPatientView(ctx, f.nurse, p))
	ok(t, f.LogPatientView(ctx, f.nurse, p)) // a refresh is the same viewing
	views := 0
	for _, e := range must[[]AuditEntry](t)(f.Audit(ctx, 0)) {
		if e.Action == "patient.view" {
			views++
		}
	}
	if views != 1 {
		t.Fatalf("%d view entries", views)
	}
	for _, q := range []string{`DELETE FROM audit`, `UPDATE audit SET action='x'`} {
		if _, err := f.db.Exec(q); err == nil {
			t.Errorf("%s was allowed", q)
		}
	}
}

func TestDeactivatedStaffLoseTheirSession(t *testing.T) {
	f := setup(t)
	token := must[string](t)(f.CreateSession(ctx, f.nurse.ID))
	if _, err := f.SessionStaff(ctx, token); err != nil {
		t.Fatal(err)
	}
	ok(t, f.UpdateStaff(ctx, System, f.nurse.ID, StaffUpdate{Role: auth.Nurse, Active: false}))
	if _, err := f.SessionStaff(ctx, token); err == nil {
		t.Fatal("session still works")
	}
}
