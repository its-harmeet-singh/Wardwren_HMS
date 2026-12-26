package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"hms/internal/auth"
	"hms/internal/lab"
)

func (f *fixture) medicine(allergens string, quantities map[string]int) int64 {
	f.t.Helper()
	id := must[int64](f.t)(f.AddMedicine(ctx, System, MedicineInput{Name: "Amoxicillin", Strength: "500 mg", Form: "capsule", Allergens: allergens, ReorderLevel: 10}))
	for day, n := range quantities {
		must[int64](f.t)(f.ReceiveBatch(ctx, System, id, BatchInput{Number: day, ExpiresOn: day, Quantity: n}))
	}
	return id
}

func course(medicine int64) PrescriptionInput {
	return PrescriptionInput{MedicineID: medicine, UnitsPerDose: 1, TimesPerDay: 3, Days: 2}
}

func TestStage1DatabaseIsUpgraded(t *testing.T) {
	f := setup(t)
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := openDB(path)
	ok(t, err)
	s := &Store{db: old, now: f.now}
	ok(t, s.migrate(ctx, 1))
	_, err = old.Exec(`INSERT INTO staff(id,username,name,role,password_hash,created_at) VALUES(5,'n','N','nurse','x',0);
		INSERT INTO audit(at,actor_id,actor_name,action,entity) VALUES(0,5,'N','signin','staff')`)
	ok(t, err)
	old.Close()
	up := must[*Store](t)(Open(path, f.now, nil))
	defer up.Close()
	if l := must[[]Staff](t)(up.StaffList(ctx)); len(l) != 1 || l[0].ID != 5 {
		t.Fatalf("staff lost: %+v", l)
	}
	must[int64](t)(up.CreateStaff(ctx, System, NewStaff{Username: "l", Name: "L", Role: auth.Lab, Password: "password123"}))
	if _, err := up.db.Exec(`INSERT INTO sessions VALUES('x',999,0)`); err == nil {
		t.Fatal("foreign keys are off after the upgrade")
	}
}

func TestOneSlotGoesToOnePatient(t *testing.T) {
	f := setup(t)
	at := ms(time.Date(2026, 3, 1, 11, 15, 0, 0, time.Local))
	var who []int64
	for i := range 10 {
		who = append(who, f.patient(string(rune('A'+i))))
	}
	book := func(p int64) error {
		_, err := f.Book(ctx, System, Booking{PatientID: p, DoctorID: f.doctor.ID, DepartmentID: 1, StartsAt: at, Reason: "x"})
		return err
	}
	if won := race(10, func(i int) error { return book(who[i]) }); won != 1 {
		t.Fatalf("%d bookings for one slot", won)
	}
	for _, bad := range []time.Time{time.Date(2026, 3, 1, 9, 0, 0, 0, time.Local), time.Date(2026, 3, 2, 17, 0, 0, 0, time.Local), time.Date(2026, 3, 2, 10, 5, 0, 0, time.Local)} {
		_, err := f.Book(ctx, System, Booking{PatientID: who[0], DoctorID: f.doctor.ID, DepartmentID: 1, StartsAt: ms(bad), Reason: "x"})
		wantKind(t, err, Invalid)
	}
}

func TestCheckedInPatientWaitsForTheirOwnDoctor(t *testing.T) {
	f := setup(t)
	other := Actor{ID: must[int64](t)(f.CreateStaff(ctx, System, NewStaff{Username: "d2", Name: "D2", Role: auth.Doctor, Password: "password123"}))}
	a := must[int64](t)(f.Book(ctx, System, Booking{PatientID: f.patient("A"), DoctorID: f.doctor.ID, DepartmentID: 1,
		StartsAt: ms(time.Date(2026, 3, 1, 11, 0, 0, 0, time.Local)), Reason: "x"}))
	must[Token](t)(f.CheckIn(ctx, System, a))
	_, err := f.CallNext(ctx, other, 1)
	wantKind(t, err, Conflict)
	token := must[int64](t)(f.CallNext(ctx, f.doctor, 1))
	ok(t, f.MoveToken(ctx, f.doctor, token, "in_consultation"))
	ok(t, f.MoveToken(ctx, f.doctor, token, "done"))
	if l := must[[]Appointment](t)(f.Appointments(ctx, "")); l[0].State != "completed" {
		t.Fatalf("appointment is %s", l[0].State)
	}
}

func TestAllergyNeedsAReason(t *testing.T) {
	f := setup(t)
	m := f.medicine("penicillin", nil)
	p := must[int64](t)(f.CreatePatient(ctx, System, PatientInput{Name: "A", Sex: "female", Allergies: "Penicillin"}))
	_, err := f.Prescribe(ctx, f.doctor, p, course(m))
	var e *Error
	if !errors.As(err, &e) || e.Code != "allergy" {
		t.Fatalf("got %v", err)
	}
	in := course(m)
	in.OverrideReason = "tolerated before"
	must[int64](t)(f.Prescribe(ctx, f.doctor, p, in))
	_, err = f.Prescribe(ctx, f.doctor, p, in)
	wantKind(t, err, Conflict) // already taking it
}

func TestDispensingUsesTheOldestUsableBatch(t *testing.T) {
	f := setup(t)
	m := f.medicine("", map[string]int{"2026-03-01": 50, "2026-06-01": 4, "2027-01-01": 10})
	f.advance(24 * time.Hour) // the first batch has now expired
	id := must[int64](t)(f.Prescribe(ctx, f.doctor, f.patient("A"), course(m)))
	ok(t, f.Dispense(ctx, f.nurse, id))
	got := must[[]Medicine](t)(f.Medicines(ctx))[0]
	if got.Stock != 8 || len(got.Batches) != 2 || !got.Batches[0].Expired || got.Batches[0].Quantity != 50 {
		t.Fatalf("got %+v", got)
	}
}

func TestLastStockIsDispensedOnce(t *testing.T) {
	f := setup(t)
	m := f.medicine("", map[string]int{"2027-01-01": 6})
	var ids []int64
	for i := range 8 {
		ids = append(ids, must[int64](t)(f.Prescribe(ctx, f.doctor, f.patient(string(rune('A'+i))), course(m))))
	}
	if won := race(8, func(i int) error { return f.Dispense(ctx, f.nurse, ids[i]) }); won != 1 {
		t.Fatalf("dispensed %d times", won)
	}
	if n := len(must[[]Prescription](t)(f.ToDispense(ctx))); n != 7 {
		t.Fatalf("%d still waiting, want 7", n)
	}
}

func TestDoseIsRecordedOnceAndDischargeCancelsTheRest(t *testing.T) {
	f := setup(t) // the clock is at 10:00
	m := f.medicine("", map[string]int{"2027-01-01": 100})
	a := f.admit("A", f.beds[0])
	patient := must[int64](t)(f.AdmissionPatient(ctx, a))
	ok(t, f.Dispense(ctx, f.nurse, must[int64](t)(f.Prescribe(ctx, f.doctor, patient, course(m)))))
	first := must[[]Dose](t)(f.Doses(ctx))[0]
	if h := time.UnixMilli(first.DueAt).Hour(); h != 14 {
		t.Fatalf("first dose at %d:00", h)
	}
	wantKind(t, f.RecordDose(ctx, f.nurse, first.ID, "given", ""), Conflict) // too early
	f.advance(3*time.Hour + time.Minute)
	wantKind(t, f.RecordDose(ctx, f.nurse, first.ID, "withheld", " "), Invalid)
	if won := race(6, func(int) error { return f.RecordDose(ctx, f.nurse, first.ID, "given", "") }); won != 1 {
		t.Fatalf("recorded %d times", won)
	}
	ok(t, f.Discharge(ctx, f.doctor, a, leaving))
	var due int
	ok(t, f.db.QueryRow(`SELECT COUNT(*) FROM doses WHERE state='due'`).Scan(&due))
	if due != 0 {
		t.Fatalf("%d doses still due after discharge", due)
	}
}

func TestResultReachesTheDoctorWhoAsked(t *testing.T) {
	f := setup(t)
	p := f.patient("A")
	ok(t, f.OrderTests(ctx, f.doctor, p, []int64{5}, true)) // potassium
	wantKind(t, f.OrderTests(ctx, f.doctor, p, []int64{5}, true), Conflict)
	id, v := must[[]LabOrder](t)(f.LabWork(ctx))[0].ID, 6.9
	wantKind(t, f.EnterResult(ctx, f.nurse, id, &v, ""), Conflict) // not collected
	ok(t, f.CollectSample(ctx, f.nurse, id))
	wantKind(t, f.EnterResult(ctx, f.nurse, id, nil, ""), Invalid)
	ok(t, f.EnterResult(ctx, f.nurse, id, &v, ""))
	wantKind(t, f.ReviewResult(ctx, f.nurse, id), Conflict)
	if l := must[[]LabOrder](t)(f.UnseenResults(ctx, f.doctor)); len(l) != 1 || l[0].Flag != lab.Critical {
		t.Fatalf("got %+v", l)
	}
	ok(t, f.ReviewResult(ctx, f.doctor, id))
	if l := must[[]LabOrder](t)(f.UnseenResults(ctx, f.doctor)); len(l) != 0 {
		t.Fatal("still unseen")
	}
}

func TestSavedNoteCannotBeChanged(t *testing.T) {
	f := setup(t)
	p := f.patient("A")
	_, err := f.AddNote(ctx, f.doctor, p, "consultation", NoteInput{Findings: "x"})
	wantKind(t, err, Invalid)
	must[int64](t)(f.AddNote(ctx, f.doctor, p, "consultation", NoteInput{Complaint: "cough", Findings: "clear chest", Diagnosis: "viral"}))
	if _, err := f.db.Exec(`UPDATE notes SET findings='y'`); err == nil {
		t.Fatal("note was changed")
	}
	if c := must[Chart](t)(f.Chart(ctx, p)); len(c.Notes) != 1 || c.Notes[0].Author != "Doctor" {
		t.Fatalf("got %+v", c.Notes)
	}
}
