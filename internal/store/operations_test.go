package store

import (
	"path/filepath"
	"testing"
	"time"

	"hms/internal/auth"
	"hms/internal/roster"
)

var leaving = SummaryInput{Diagnosis: "Pneumonia", Treatment: "Antibiotics", Instructions: "Rest"}

func at(day, hour, minute int) int64 {
	return ms(time.Date(2026, 3, day, hour, minute, 0, 0, time.Local))
}

func (f *fixture) operation(patient, theatre int64, start int64) (int64, error) {
	return f.ScheduleOperation(ctx, f.doctor, OperationInput{PatientID: patient, TheatreID: theatre, SurgeonID: f.doctor.ID, ProcedureID: 1, StartsAt: start, Minutes: 60})
}

func (f *fixture) doctorNamed(name string) Actor {
	return Actor{ID: must[int64](f.t)(f.CreateStaff(ctx, System, NewStaff{Username: name, Name: name, Role: auth.Doctor, Password: "password123"})), Name: name}
}

func (f *fixture) price(kind string, id, amount int64) {
	f.t.Helper()
	ok(f.t, f.SetPrice(ctx, System, Price{Kind: kind, ID: id, Amount: amount}))
}

func TestStage2DatabaseIsUpgraded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	f := setup(t)
	old := must[*Store](t)(func() (*Store, error) { db, err := openDB(path); return &Store{db: db, now: f.now}, err }())
	ok(t, old.migrate(ctx, 2))
	_, err := old.db.Exec(`INSERT INTO staff(id,username,name,role,password_hash,created_at) VALUES(5,'l','L','lab','x',0);
		INSERT INTO wards VALUES(1,'G','G'); INSERT INTO beds(id,ward_id,code,state) VALUES(1,1,'G-01','occupied');
		INSERT INTO patients(id,name,sex,created_at) VALUES(1,'A','female',0);
		INSERT INTO admissions(id,patient_id,ward_id,bed_id,state,reason,requested_by,requested_at,admitted_at) VALUES(1,1,1,1,'active','x',5,0,?)`, ms(f.now()))
	ok(t, err)
	old.Close()
	up := must[*Store](t)(Open(path, f.now, nil))
	defer up.Close()
	must[int64](t)(up.CreateStaff(ctx, System, NewStaff{Username: "b", Name: "B", Role: auth.Billing, Password: "password123"}))
	ok(t, up.Discharge(ctx, System, 1, leaving)) // a stay from before the upgrade can still be charged
}

func TestOperationsCannotOverlap(t *testing.T) {
	f := setup(t)
	other := f.doctorNamed("Other")
	a, b := f.patient("A"), f.patient("B")
	must[int64](t)(f.operation(a, 1, at(1, 12, 0)))
	try := func(patient, theatre int64, surgeon Actor, start int64) error {
		_, err := f.ScheduleOperation(ctx, f.doctor, OperationInput{patient, theatre, surgeon.ID, 1, start, 60})
		return err
	}
	wantKind(t, try(b, 1, other, at(1, 12, 45)), Conflict)    // theatre
	wantKind(t, try(b, 2, f.doctor, at(1, 11, 15)), Conflict) // surgeon
	wantKind(t, try(a, 2, other, at(1, 12, 30)), Conflict)    // patient
	ok(t, try(b, 1, f.doctor, at(1, 13, 0)))                  // straight after is fine
	wantKind(t, try(b, 2, other, at(1, 15, 10)), Invalid)
	wantKind(t, try(b, 2, other, at(1, 9, 0)), Invalid)

	patients := []int64{}
	for i := range 8 {
		patients = append(patients, f.patient(string(rune('C'+i))))
	}
	surgeons := []Actor{}
	for i := range 8 {
		surgeons = append(surgeons, f.doctorNamed(string(rune('p'+i))))
	}
	if won := race(8, func(i int) error { return try(patients[i], 3, surgeons[i], at(2, 9, 0)) }); won != 1 {
		t.Fatalf("theatre booked %d times", won)
	}
	if _, err := f.db.Exec(`INSERT INTO operations(patient_id,theatre_id,surgeon_id,procedure_id,starts_at,ends_at,created_at) SELECT patient_id,theatre_id,surgeon_id,procedure_id,starts_at,ends_at,0 FROM operations LIMIT 1`); err == nil {
		t.Fatal("the database accepted an overlap")
	}
}

func TestSurgeonCannotBeInClinicAndTheatre(t *testing.T) {
	f := setup(t)
	book := func(start int64) error {
		_, err := f.Book(ctx, System, Booking{PatientID: f.patient("A"), DoctorID: f.doctor.ID, DepartmentID: 1, StartsAt: start, Reason: "x"})
		return err
	}
	ok(t, book(at(2, 9, 0)))
	_, err := f.operation(f.patient("B"), 1, at(2, 8, 15))
	wantKind(t, err, Conflict)
	must[int64](t)(f.operation(f.patient("C"), 1, at(2, 9, 15)))
	wantKind(t, book(at(2, 10, 0)), Conflict)
	ok(t, book(at(2, 10, 15)))
}

func TestOperationFromChecksToRecovery(t *testing.T) {
	f := setup(t)
	adm := f.admit("A", f.beds[0])
	patient := must[int64](t)(f.AdmissionPatient(ctx, adm))
	first := must[int64](t)(f.operation(patient, 1, at(1, 10, 30)))
	next := must[int64](t)(f.operation(f.patient("B"), 1, at(1, 11, 30)))
	all := Checklist{true, true, true}
	wantKind(t, f.StartOperation(ctx, f.nurse, first, Checklist{Identity: true, Site: true}), Invalid)
	wantKind(t, f.StartOperation(ctx, f.nurse, next, all), Conflict) // too early
	ok(t, f.StartOperation(ctx, f.nurse, first, all))
	f.advance(90 * time.Minute)
	wantKind(t, f.StartOperation(ctx, f.nurse, next, all), Conflict) // theatre still in use
	wantKind(t, f.CancelOperation(ctx, f.doctor, first, "x"), Conflict)
	wantKind(t, f.Discharge(ctx, f.doctor, adm, leaving), Conflict)
	ok(t, f.FinishOperation(ctx, f.nurse, first))
	wantKind(t, f.FinishOperation(ctx, f.nurse, first), Conflict)
	ok(t, f.StartOperation(ctx, f.nurse, next, all)) // recovery frees the theatre
	wantKind(t, f.Discharge(ctx, f.doctor, adm, leaving), Conflict)
	ok(t, f.LeaveRecovery(ctx, f.nurse, first))
	ok(t, f.Discharge(ctx, f.doctor, adm, leaving))
	if v := must[Summary](t)(f.DischargeSummary(ctx, adm)); len(v.Operations) != 1 {
		t.Fatalf("summary lists %v", v.Operations)
	}
}

func TestDischargeNeedsASummaryThatStays(t *testing.T) {
	f := setup(t)
	m := f.medicine("", map[string]int{"2027-01-01": 100})
	adm := f.admit("A", f.beds[0])
	patient := must[int64](t)(f.AdmissionPatient(ctx, adm))
	ok(t, f.Dispense(ctx, f.nurse, must[int64](t)(f.Prescribe(ctx, f.doctor, patient, course(m)))))
	wantKind(t, f.Discharge(ctx, f.doctor, adm, SummaryInput{Diagnosis: "x"}), Invalid)
	late := leaving
	late.FollowUpOn = "2026-02-01"
	wantKind(t, f.Discharge(ctx, f.doctor, adm, late), Invalid)
	if f.bedState(f.beds[0]) != "occupied" {
		t.Fatal("a refused discharge changed the bed")
	}
	ok(t, f.Discharge(ctx, f.doctor, adm, leaving))
	if v := must[Summary](t)(f.DischargeSummary(ctx, adm)); len(v.Medicines) != 1 || v.Doctor != "Doctor" || v.Diagnosis != "Pneumonia" {
		t.Fatalf("got %+v", v)
	}
	if _, err := f.db.Exec(`UPDATE discharge_summaries SET diagnosis='y'`); err == nil {
		t.Fatal("summary was changed")
	}
}

func TestEachWardChargesItsOwnNights(t *testing.T) {
	f := setup(t)
	icu := must[int64](t)(f.CreateWard(ctx, System, "Intensive", "ICU"))
	icuBed := must[int64](t)(f.AddBed(ctx, System, icu))
	f.price("ward", f.ward, 10_000)
	f.price("ward", icu, 90_000)
	total := func(patient int64) (sum int64) {
		for _, c := range must[[]Charge](t)(f.OpenCharges(ctx, patient)) {
			sum += c.Quantity * c.UnitPrice
		}
		return
	}
	a := f.admit("A", icuBed)
	pa := must[int64](t)(f.AdmissionPatient(ctx, a))
	day := f.admit("Day", f.beds[1])
	pd := must[int64](t)(f.AdmissionPatient(ctx, day))
	f.advance(3 * time.Hour)
	ok(t, f.Discharge(ctx, f.doctor, day, leaving))
	f.advance(48 * time.Hour)
	ok(t, f.Transfer(ctx, f.nurse, a, f.beds[0]))
	f.advance(24 * time.Hour)
	ok(t, f.Discharge(ctx, f.doctor, a, leaving))
	if got := total(pa); got != 2*90_000+10_000 {
		t.Errorf("two nights in intensive care and one on the ward cost %d", got)
	}
	if got := total(pd); got != 10_000 {
		t.Errorf("a day stay costs %d", got)
	}
}

func TestCareIsChargedOnceAndInvoicedOnce(t *testing.T) {
	f := setup(t)
	m := f.medicine("", map[string]int{"2027-01-01": 100})
	f.price("medicine", m, 50)
	p := f.patient("A")
	must[Token](t)(f.IssueToken(ctx, System, p, 1))
	token := must[int64](t)(f.CallNext(ctx, f.doctor, 1))
	ok(t, f.MoveToken(ctx, f.doctor, token, "in_consultation"))
	ok(t, f.MoveToken(ctx, f.doctor, token, "done"))
	rx := must[int64](t)(f.Prescribe(ctx, f.doctor, p, course(m))) // 6 units
	race(4, func(int) error { return f.Dispense(ctx, f.nurse, rx) })
	ok(t, f.OrderTests(ctx, f.doctor, p, []int64{5}, false))
	order, v := must[[]LabOrder](t)(f.LabWork(ctx))[0].ID, 4.0
	ok(t, f.CollectSample(ctx, f.nurse, order))
	ok(t, f.EnterResult(ctx, f.nurse, order, &v, ""))

	charges := must[[]Charge](t)(f.OpenCharges(ctx, p))
	if len(charges) != 3 {
		t.Fatalf("got %+v", charges)
	}
	wantKind(t, f.VoidCharge(ctx, System, charges[2].ID, " "), Invalid)
	ok(t, f.VoidCharge(ctx, System, charges[2].ID, "repeat test"))
	if won := race(6, func(int) error { _, err := f.IssueInvoice(ctx, System, p); return err }); won != 1 {
		t.Fatalf("invoiced %d times", won)
	}
	wantKind(t, f.VoidCharge(ctx, System, charges[0].ID, "late"), Conflict)
	if d := must[InvoiceDetail](t)(f.InvoiceDetail(ctx, 1)); d.Total != 8000+6*50 || len(d.Charges) != 2 {
		t.Fatalf("got %+v", d)
	}
}

// invoice makes a patient owe exactly 80.00, the consultation fee.
func (f *fixture) invoice() (patient, invoice int64) {
	f.t.Helper()
	patient = f.patient("A")
	must[Token](f.t)(f.IssueToken(ctx, System, patient, 1))
	token := must[int64](f.t)(f.CallNext(ctx, f.doctor, 1))
	ok(f.t, f.MoveToken(ctx, f.doctor, token, "in_consultation"))
	ok(f.t, f.MoveToken(ctx, f.doctor, token, "done"))
	return patient, must[int64](f.t)(f.IssueInvoice(ctx, System, patient))
}

func TestPaymentsNeverExceedTheInvoice(t *testing.T) {
	f := setup(t)
	_, id := f.invoice()
	if won := race(10, func(int) error { return f.TakePayment(ctx, System, id, 3000, "card") }); won != 2 {
		t.Fatalf("took 30.00 %d times for an 80.00 invoice", won)
	}
	wantKind(t, f.TakePayment(ctx, System, id, 2001, "cash"), Conflict)
	wantKind(t, f.TakePayment(ctx, System, id, 100, "insurer"), Invalid)
	ok(t, f.TakePayment(ctx, System, id, 2000, "cash"))
	if _, err := f.db.Exec(`INSERT INTO payments(invoice_id,amount,method,paid_at) VALUES(?,1,'cash',0)`, id); err == nil {
		t.Fatal("the database accepted an overpayment")
	}
}

func TestClaimHoldsBackTheInsuredPart(t *testing.T) {
	f := setup(t)
	patient, id := f.invoice()
	wantKind(t, f.SubmitClaim(ctx, System, id), Conflict) // not insured
	ok(t, f.SetInsurance(ctx, System, patient, Insurance{"Northfield", "N-1", 75}))
	ok(t, f.SubmitClaim(ctx, System, id))
	wantKind(t, f.SubmitClaim(ctx, System, id), Conflict)
	wantKind(t, f.TakePayment(ctx, System, id, 2001, "card"), Conflict)
	claim := func() *Claim { return must[InvoiceDetail](t)(f.InvoiceDetail(ctx, id)).Claim }
	wantKind(t, f.MoveClaim(ctx, System, claim().ID, "rejected", 0, ""), Invalid)
	ok(t, f.MoveClaim(ctx, System, claim().ID, "rejected", 0, "Wrong policy number"))
	ok(t, f.SubmitClaim(ctx, System, id)) // a rejected claim can be made again
	wantKind(t, f.MoveClaim(ctx, System, claim().ID, "paid", 0, ""), Conflict)
	wantKind(t, f.MoveClaim(ctx, System, claim().ID, "approved", 6001, ""), Invalid)
	ok(t, f.MoveClaim(ctx, System, claim().ID, "approved", 5000, ""))
	ok(t, f.TakePayment(ctx, System, id, 3000, "card")) // the patient covers what was not approved
	c := claim().ID
	if won := race(5, func(int) error { return f.MoveClaim(ctx, System, c, "paid", 0, "") }); won != 1 {
		t.Fatalf("insurer paid %d times", won)
	}
	if d := must[InvoiceDetail](t)(f.InvoiceDetail(ctx, id)); d.Paid != d.Total || d.PatientDue != 0 {
		t.Fatalf("got %+v", d.Invoice)
	}
}

func TestInpatientIsInvoicedAfterDischarge(t *testing.T) {
	f := setup(t)
	a := f.admit("A", f.beds[0])
	p := must[int64](t)(f.AdmissionPatient(ctx, a))
	_, err := f.IssueInvoice(ctx, System, p)
	wantKind(t, err, Conflict)
	ok(t, f.Discharge(ctx, f.doctor, a, leaving))
	must[int64](t)(f.IssueInvoice(ctx, System, p))
}

func TestShiftsLeaveTimeToRest(t *testing.T) {
	f := setup(t)
	set := func(day string, p roster.Period) error {
		return f.SetShift(ctx, System, Shift{StaffID: f.nurse.ID, Day: day, Period: p})
	}
	ok(t, set("2026-03-03", roster.Late))
	wantKind(t, set("2026-03-04", roster.Early), Conflict)
	wantKind(t, set("2026-03-02", roster.Night), Conflict)
	ok(t, set("2026-03-04", roster.Night))
	ok(t, set("2026-03-03", "")) // day off
	ok(t, set("2026-03-03", roster.Early))
	wantKind(t, set("2026-02-28", roster.Early), Invalid)
	wantKind(t, set("2026-03-05", "noon"), Invalid)
	if l := must[[]Shift](t)(f.MyShifts(ctx, f.nurse.ID)); len(l) != 2 {
		t.Fatalf("got %+v", l)
	}
	ok(t, f.UpdateStaff(ctx, System, f.nurse.ID, StaffUpdate{Role: auth.Nurse}))
	if l := must[[]Shift](t)(f.MyShifts(ctx, f.nurse.ID)); len(l) != 0 {
		t.Fatal("someone who has left still has shifts")
	}
}

func TestReportFigures(t *testing.T) {
	f := setup(t)
	a := f.admit("A", f.beds[0]) // 1 March, 10:00
	_, invoice := f.invoice()
	ok(t, f.TakePayment(ctx, System, invoice, 3000, "card"))
	for i, wait := range []time.Duration{20 * time.Minute, 40 * time.Minute} {
		e := must[int64](t)(f.EmergencyArrive(ctx, System, f.patient(string(rune('X'+i))), "pain"))
		ok(t, f.Triage(ctx, f.nurse, e, 3-i)) // targets: 60 and 10 minutes
		f.advance(wait)
		ok(t, f.CloseEmergency(ctx, f.doctor, e, "treated"))
	}
	f.advance(23 * time.Hour)
	ok(t, f.Discharge(ctx, f.doctor, a, leaving)) // 24 hours in one of three beds
	r := must[Report](t)(f.Report(ctx, "2026-03-01", "2026-03-02"))
	if d := r.Days[0]; len(r.Days) != 2 || d.Outpatients != 1 || d.Emergency != 2 || d.Admissions != 1 || d.Billed != 8000 {
		t.Errorf("days: %+v", r.Days)
	}
	if r.Discharges != 1 || r.AverageStay != (24*time.Hour).Milliseconds() {
		t.Errorf("stay: %d, %d", r.Discharges, r.AverageStay)
	}
	if r.EmergencySeen != 2 || r.EmergencyOnTarget != 1 || r.EmergencyWait != (30*time.Minute).Milliseconds() {
		t.Errorf("emergency: %+v", r)
	}
	if r.Collected != 3000 || r.Outstanding != 5000 || len(r.Income) != 1 || r.Income[0].Value != 8000 {
		t.Errorf("money: %+v", r)
	}
	// 24 occupied hours out of 3 beds × 34 hours so far.
	if got := r.Occupancy[0].Value; got < 23.5 || got > 23.6 {
		t.Errorf("occupancy %.2f", got)
	}
	_, err := f.Report(ctx, "2026-01-01", "2026-06-01")
	wantKind(t, err, Invalid)
}
