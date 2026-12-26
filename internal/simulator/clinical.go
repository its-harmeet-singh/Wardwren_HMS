package simulator

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"hms/internal/auth"
	"hms/internal/store"
)

// patience is how long the simulated staff leave work for a visitor to do.
const patience = 45 * time.Second

var medicines = []struct {
	name, strength, form, allergens string
	reorder, stock                  int
}{
	{"Amoxicillin", "500 mg", "capsule", "penicillin", 200, 900},
	{"Co-amoxiclav", "625 mg", "tablet", "penicillin", 100, 350},
	{"Paracetamol", "500 mg", "tablet", "", 500, 4000},
	{"Ibuprofen", "400 mg", "tablet", "aspirin, nsaid", 200, 800},
	{"Aspirin", "75 mg", "tablet", "nsaid", 200, 1100},
	{"Metformin", "500 mg", "tablet", "", 200, 950},
	{"Amlodipine", "5 mg", "tablet", "", 150, 620},
	{"Omeprazole", "20 mg", "capsule", "", 150, 700},
	{"Azithromycin", "250 mg", "tablet", "macrolide", 80, 45},
	{"Furosemide", "40 mg", "tablet", "", 100, 380},
	{"Salbutamol", "100 mcg", "puff", "", 200, 1200},
	{"Ondansetron", "4 mg", "tablet", "", 60, 0},
}

var consultations = []store.NoteInput{
	{Complaint: "Productive cough and fever for four days", Findings: "Crackles at the right base. Not distressed.", Diagnosis: "Community-acquired pneumonia", Plan: "Antibiotics, fluids, repeat bloods tomorrow."},
	{Complaint: "Central chest pain, now settled", Findings: "Heart sounds normal. Chest clear.", Diagnosis: "Chest pain, cause to be confirmed", Plan: "Monitor. Repeat troponin."},
	{Complaint: "Pain after a fall at home", Findings: "Tender over the left hip. Pulses present.", Diagnosis: "Suspected hip fracture", Plan: "Pain relief, imaging, surgical review."},
	{Complaint: "Vomiting for two days", Findings: "Dry mucous membranes. Abdomen soft.", Diagnosis: "Dehydration from gastroenteritis", Plan: "Fluids and check kidney function."},
}

var nursingNotes = []string{
	"Settled and comfortable. Eating and drinking well.",
	"Helped to walk to the chair. Tolerated well.",
	"Slept most of the night. No pain reported.",
	"Family visited. Questions answered and plan explained.",
}

// refused hides refusals, which are normal when a visitor got there first.
func refused(err error) error {
	var known *store.Error
	if errors.As(err, &known) {
		return nil
	}
	return err
}

func (s *Simulator) seedStock(ctx context.Context) error {
	for i, m := range medicines {
		id, err := s.st.AddMedicine(ctx, s.pharmacist, store.MedicineInput{Name: m.name, Strength: m.strength, Form: m.form, Allergens: m.allergens, ReorderLevel: m.reorder})
		if err != nil {
			return err
		}
		s.medicines = append(s.medicines, id)
		// Two batches, so that the order of use can be seen.
		for b, share := range []int{m.stock / 4, m.stock - m.stock/4} {
			if share == 0 {
				continue
			}
			expires := time.Now().AddDate(0, 1+b*10, i).Format(time.DateOnly)
			if _, err := s.st.ReceiveBatch(ctx, s.pharmacist, id, store.BatchInput{Number: fmt.Sprintf("B%d%02d", b+1, i+1), ExpiresOn: expires, Quantity: share}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Simulator) prescribe(ctx context.Context, patient int64) error {
	_, err := s.st.Prescribe(ctx, pick(s.doctors), patient, store.PrescriptionInput{
		MedicineID: pick(s.medicines), UnitsPerDose: 1 + rand.IntN(2), TimesPerDay: 1 + rand.IntN(4), Days: 2 + rand.IntN(4),
		Instructions: pick([]string{"", "", "With food", "Before breakfast", "If in pain"}),
	})
	return refused(err)
}

func (s *Simulator) seedCare(ctx context.Context, patients []int64) error {
	for i, p := range patients {
		if _, err := s.st.AddNote(ctx, pick(s.doctors), p, "consultation", pick(consultations)); err != nil {
			return err
		}
		if i%2 == 0 {
			if _, err := s.st.AddNote(ctx, s.nurse, p, "nursing", store.NoteInput{Findings: pick(nursingNotes)}); err != nil {
				return err
			}
		}
		for range 2 {
			if err := s.prescribe(ctx, p); err != nil {
				return err
			}
		}
	}
	waiting, err := s.st.ToDispense(ctx)
	if err != nil {
		return err
	}
	for _, rx := range waiting {
		if err := refused(s.st.Dispense(ctx, s.pharmacist, rx.ID)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Simulator) seedAppointments(ctx context.Context) error {
	deps, err := s.st.Departments(ctx)
	if err != nil {
		return err
	}
	now := time.Now()
	for day := range 3 {
		for i := range 14 {
			doctor, dep := s.doctors[i%len(s.doctors)], deps[i%len(s.doctors)].ID
			at := time.Date(now.Year(), now.Month(), now.Day()+day, 9+rand.IntN(8), 15*rand.IntN(4), 0, 0, time.Local)
			if i%5 == 4 && at.After(now) {
				doctor, dep = s.demo[auth.Doctor], deps[0].ID
			}
			p, err := s.newPatient(ctx)
			if err != nil {
				return err
			}
			if _, err := s.st.Book(ctx, s.reception, store.Booking{PatientID: p, DoctorID: doctor.ID, DepartmentID: dep, StartsAt: at.UnixMilli(),
				Reason: pick([]string{"Follow-up", "Blood pressure review", "Test results", "New symptoms", "Medication review"})}); refused(err) != nil {
				return err
			}
		}
	}
	return nil
}

// attendPast completes appointments whose time has already passed.
func (s *Simulator) attendPast(ctx context.Context, now time.Time) error {
	all, err := s.st.Appointments(ctx, now.Format(time.DateOnly))
	if err != nil {
		return err
	}
	for _, a := range all {
		if a.State != "booked" || a.StartsAt > now.UnixMilli() {
			continue
		}
		token, err := s.st.CheckIn(ctx, s.reception, a.ID)
		if err != nil {
			return err
		}
		doctor := store.Actor{ID: a.DoctorID, Name: a.Doctor}
		id, err := s.st.CallNext(ctx, doctor, token.DepartmentID)
		if err != nil {
			return err
		}
		for _, state := range []string{"in_consultation", "done"} {
			if err := s.st.MoveToken(ctx, doctor, id, state); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Simulator) checkIn(ctx context.Context) error {
	all, err := s.st.Appointments(ctx, "")
	if err != nil {
		return err
	}
	for _, a := range all {
		if a.State == "booked" && time.Until(time.UnixMilli(a.StartsAt)) < 10*time.Minute {
			_, err := s.st.CheckIn(ctx, s.reception, a.ID)
			return err
		}
	}
	return nil
}

// giveDoses records doses due before cutoff. It leaves a few for the visitor.
func (s *Simulator) giveDoses(ctx context.Context, cutoff time.Time, most int) error {
	doses, err := s.st.Doses(ctx)
	if err != nil {
		return err
	}
	for _, d := range doses {
		if d.State != "due" || d.DueAt > cutoff.UnixMilli() || d.ID%11 == 0 || most == 0 {
			continue
		}
		most--
		outcome, reason := "given", ""
		if d.ID%29 == 0 {
			outcome, reason = "withheld", "Patient declined"
		}
		if err := refused(s.st.RecordDose(ctx, s.nurse, d.ID, outcome, reason)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Simulator) orderLab(ctx context.Context, doctor store.Actor, patient int64, tests int) error {
	all, err := s.st.LabTests(ctx)
	if err != nil {
		return err
	}
	var ids []int64
	for _, i := range rand.Perm(len(all))[:tests] {
		ids = append(ids, all[i].ID)
	}
	return refused(s.st.OrderTests(ctx, doctor, patient, ids, rand.IntN(4) == 0))
}

func result(t store.LabTest, abnormal bool) float64 {
	v := t.Low + (t.High-t.Low)*(0.1+0.8*rand.Float64())
	if abnormal {
		v = t.High * (1.1 + 0.3*rand.Float64())
	}
	return math.Round(v*10) / 10
}

// labStep moves up to most orders from one state to the next.
func (s *Simulator) labStep(ctx context.Context, from string, before time.Time, most int) error {
	work, err := s.st.LabWork(ctx)
	if err != nil {
		return err
	}
	for _, o := range work {
		if most == 0 {
			break
		}
		switch {
		case o.State != from:
			continue
		case from == "ordered" && o.OrderedAt < before.UnixMilli():
			err = s.st.CollectSample(ctx, s.labTech, o.ID)
		case from == "collected" && o.CollectedAt < before.UnixMilli():
			v := result(o.Test, rand.IntN(3) == 0)
			err = s.st.EnterResult(ctx, s.labTech, o.ID, &v, "")
		default:
			continue
		}
		most--
		if refused(err) != nil {
			return err
		}
	}
	return nil
}

// seedCritical gives the demo doctor one critical result to respond to.
func (s *Simulator) seedCritical(ctx context.Context, patient int64) error {
	tests, err := s.st.LabTests(ctx)
	if err != nil {
		return err
	}
	for _, t := range tests {
		if t.Name != "Potassium" {
			continue
		}
		if err := s.st.OrderTests(ctx, s.demo[auth.Doctor], patient, []int64{t.ID}, true); err != nil {
			return err
		}
	}
	work, err := s.st.LabWork(ctx)
	if err != nil {
		return err
	}
	for _, o := range work {
		if o.PatientID == patient && o.Test.Name == "Potassium" && o.State == "ordered" {
			if err := s.st.CollectSample(ctx, s.labTech, o.ID); err != nil {
				return err
			}
			v := 6.8
			return s.st.EnterResult(ctx, s.labTech, o.ID, &v, "Repeated and confirmed")
		}
	}
	return nil
}

func (s *Simulator) dispenseOne(ctx context.Context) error {
	waiting, err := s.st.ToDispense(ctx)
	if err != nil {
		return err
	}
	for _, rx := range waiting {
		if time.Since(time.UnixMilli(rx.OrderedAt)) < 2*patience {
			continue
		}
		err := s.st.Dispense(ctx, s.pharmacist, rx.ID)
		if refused(err) != nil || err == nil {
			return err
		} // out of stock: try the next one
	}
	return nil
}

func (s *Simulator) newOrders(ctx context.Context) error {
	admissions, err := s.st.Admissions(ctx)
	if err != nil {
		return err
	}
	if len(admissions) == 0 {
		return nil
	}
	a := pick(admissions)
	if a.State != "active" {
		return nil
	}
	if rand.IntN(2) == 0 {
		return s.prescribe(ctx, a.PatientID)
	}
	return s.orderLab(ctx, pick(append(s.doctors[:len(s.doctors):len(s.doctors)], s.demo[auth.Doctor])), a.PatientID, 1+rand.IntN(3))
}

func (s *Simulator) clinicalStep(ctx context.Context) error {
	settled := time.Now().Add(-patience)
	switch s.step % 40 {
	case 8:
		return s.theatreStep(ctx)
	case 32:
		return s.billingStep(ctx)
	case 2:
		return s.labStep(ctx, "ordered", settled, 2)
	case 12:
		return s.labStep(ctx, "collected", settled, 2)
	case 18:
		return s.dispenseOne(ctx)
	case 22:
		return s.giveDoses(ctx, time.Now().Add(-20*time.Minute), 1)
	case 28:
		return s.newOrders(ctx)
	case 38:
		return s.checkIn(ctx)
	}
	return nil
}
