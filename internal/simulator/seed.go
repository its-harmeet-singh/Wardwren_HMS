// Package simulator fills a demo hospital with made-up people and keeps it
// busy. It works through the same store operations as real users.
package simulator

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"hms/internal/api"
	"hms/internal/auth"
	"hms/internal/store"
)

const demoPassword = "demo-hospital"

// Logins are the accounts shown on the sign-in page in demo mode.
var Logins = []api.DemoLogin{
	{Username: "admin", Password: demoPassword, Role: auth.Admin},
	{Username: "reception", Password: demoPassword, Role: auth.Reception},
	{Username: "nurse", Password: demoPassword, Role: auth.Nurse},
	{Username: "doctor", Password: demoPassword, Role: auth.Doctor},
	{Username: "lab", Password: demoPassword, Role: auth.Lab},
	{Username: "pharmacist", Password: demoPassword, Role: auth.Pharmacist},
	{Username: "billing", Password: demoPassword, Role: auth.Billing},
}

var (
	firstNames = []string{"Aarav", "Meera", "Rohan", "Isha", "Kabir", "Ananya", "Vikram", "Nisha", "Arjun", "Leela", "James", "Sofia", "Omar", "Grace", "Daniel", "Fatima", "Lucas", "Hannah", "Mateo", "Chloe"}
	lastNames  = []string{"Sharma", "Patel", "Iyer", "Khan", "Das", "Reddy", "Kapoor", "Nair", "Smith", "Garcia", "Brown", "Okafor", "Wilson", "Silva", "Ahmed", "Clarke"}
	allergies  = []string{"", "", "", "", "Penicillin", "Peanuts", "Latex", "Aspirin"}
	bloods     = []string{"A+", "A-", "B+", "B-", "AB+", "O+", "O+", "O-"}
	complaints = []string{"Chest pain", "Shortness of breath", "Fall from height", "High fever", "Abdominal pain", "Deep cut to hand", "Severe headache", "Sprained ankle", "Allergic reaction", "Dizziness"}
	reasons    = []string{"Observation", "Pneumonia", "Post-operative care", "Fracture care", "Dehydration", "Cardiac monitoring"}
)

func pick[T any](from []T) T { return from[rand.IntN(len(from))] }

func (s *Simulator) newPatient(ctx context.Context) (int64, error) {
	return s.st.CreatePatient(ctx, s.reception, store.PatientInput{
		Name:             pick(firstNames) + " " + pick(lastNames),
		DOB:              fmt.Sprintf("%d-%02d-%02d", 1940+rand.IntN(80), 1+rand.IntN(12), 1+rand.IntN(28)),
		Sex:              pick([]string{"female", "male"}),
		Phone:            fmt.Sprintf("555-01%02d", rand.IntN(100)),
		BloodGroup:       pick(bloods),
		Allergies:        pick(allergies),
		EmergencyContact: pick(firstNames) + " (family)",
	})
}

func (s *Simulator) seed(ctx context.Context, ago func(time.Duration)) error {
	ago((historyDays + 1) * 24 * time.Hour)
	for _, l := range Logins {
		name := "Demo " + string(l.Role)
		id, err := s.st.CreateStaff(ctx, store.System, store.NewStaff{Username: l.Username, Name: name, Role: l.Role, Password: l.Password, OnDuty: true})
		if err != nil {
			return err
		}
		s.demo[l.Role] = store.Actor{ID: id, Name: name}
	}
	add := func(username, name string, role auth.Role) (store.Actor, error) {
		id, err := s.st.CreateStaff(ctx, store.System, store.NewStaff{Username: username, Name: name, Role: role, Password: auth.RandomPassword(), OnDuty: true})
		return store.Actor{ID: id, Name: name}, err
	}
	var err error
	if s.reception, err = add("p.mori", "Priya Mori", auth.Reception); err != nil {
		return err
	}
	if s.nurse, err = add("a.rao", "Nurse Anil Rao", auth.Nurse); err != nil {
		return err
	}
	if s.labTech, err = add("t.ncube", "Thandi Ncube", auth.Lab); err != nil {
		return err
	}
	if s.pharmacist, err = add("k.wong", "Kai Wong", auth.Pharmacist); err != nil {
		return err
	}
	if s.clerk, err = add("e.novak", "Eva Novak", auth.Billing); err != nil {
		return err
	}
	nurses := []store.Actor{s.demo[auth.Nurse], s.nurse}
	for i, name := range []string{"Nurse Ada Lind", "Nurse Joseph Banda", "Nurse Mei Tan", "Nurse Carlos Vega"} {
		n, err := add(fmt.Sprintf("nurse%d", i+1), name, auth.Nurse)
		if err != nil {
			return err
		}
		nurses = append(nurses, n)
	}
	for i, name := range []string{"Dr Mehta", "Dr Okoye", "Dr Lindqvist", "Dr Alvarez"} {
		d, err := add(fmt.Sprintf("doctor%d", i+1), name, auth.Doctor)
		if err != nil {
			return err
		}
		s.doctors = append(s.doctors, d)
	}

	var beds [][]int64
	var admitted, patients []int64
	for _, w := range []struct {
		name, code string
		beds       int
	}{{"General Ward", "GEN", 14}, {"Intensive Care", "ICU", 6}, {"Maternity", "MAT", 8}, {"Surgical", "SUR", 8}} {
		ward, err := s.st.CreateWard(ctx, store.System, w.name, w.code)
		if err != nil {
			return err
		}
		s.wards = append(s.wards, ward)
		var ids []int64
		for range w.beds {
			bed, err := s.st.AddBed(ctx, store.System, ward)
			if err != nil {
				return err
			}
			ids = append(ids, bed)
		}
		beds = append(beds, ids)
	}
	if err := errors.Join(s.seedPrices(ctx), s.seedHistory(ctx, ago)); err != nil {
		return err
	}
	ago(8 * 24 * time.Hour)
	if err := s.seedShifts(ctx, append(append([]store.Actor{s.demo[auth.Doctor]}, s.doctors...), nurses...)); err != nil {
		return err
	}
	ago(6 * time.Hour)
	for w, ids := range beds {
		for _, bed := range ids[:len(ids)*2/3] {
			p, err := s.newPatient(ctx)
			if err != nil {
				return err
			}
			a, err := s.st.RequestAdmission(ctx, pick(s.doctors), p, s.wards[w], pick(reasons))
			if err != nil {
				return err
			}
			s.mine[a] = true
			if err := s.st.ReserveBed(ctx, s.nurse, a, bed); err != nil {
				return err
			}
			if err := s.st.ConfirmArrival(ctx, s.nurse, a); err != nil {
				return err
			}
			admitted, patients = append(admitted, a), append(patients, p)
		}
	}
	if err := errors.Join(s.seedStock(ctx), s.seedPrices(ctx), s.seedAppointments(ctx), s.seedCare(ctx, patients)); err != nil {
		return err
	}
	for past := 330 * time.Minute; past > 0; past -= 15 * time.Minute {
		ago(past)
		if err := s.seedStep(ctx, past, patients); err != nil {
			return err
		}
		for _, a := range admitted {
			if err := s.st.RecordVitals(ctx, simulated, a, "simulator", s.next(a)); err != nil {
				return err
			}
		}
	}
	for i, minutes := range []int{85, 52, 34, 21, 9, 4} {
		ago(time.Duration(minutes) * time.Minute)
		if err := s.emergencyArrival(ctx); err != nil {
			return err
		}
		if i < 4 {
			if err := s.triageOne(ctx); err != nil {
				return err
			}
		}
	}
	// Outpatient queues belong to one day, so do not reach back past midnight.
	now := time.Now()
	sinceMidnight := time.Duration(now.Hour())*time.Hour + time.Duration(now.Minute())*time.Minute
	for i := range 9 {
		ago(min(time.Duration(38-4*i)*time.Minute, sinceMidnight))
		if err := s.outpatientArrival(ctx); err != nil {
			return err
		}
	}
	return nil
}

// seedStep plays out clinical work as the clock moves from the past to now.
func (s *Simulator) seedStep(ctx context.Context, past time.Duration, patients []int64) error {
	now := time.Now().Add(-past)
	if err := s.attendPast(ctx, now); err != nil {
		return err
	}
	if err := s.giveDoses(ctx, now.Add(-10*time.Minute), -1); err != nil {
		return err
	}
	switch past {
	case 30 * time.Minute, 45 * time.Minute:
		return s.theatreStep(ctx)
	case 2 * time.Hour:
		if err := s.seedTheatres(ctx, patients); err != nil {
			return err
		}
		for i, p := range patients[:10] {
			doctor := pick(s.doctors)
			if i < 3 {
				doctor = s.demo[auth.Doctor]
			}
			if err := s.orderLab(ctx, doctor, p, 2); err != nil {
				return err
			}
		}
	case 105 * time.Minute:
		return s.labStep(ctx, "ordered", now, 15)
	case time.Hour:
		return s.labStep(ctx, "collected", now, 11)
	case 15 * time.Minute:
		if err := s.seedCritical(ctx, patients[11]); err != nil {
			return err
		}
		for _, p := range patients[14:19] {
			if err := s.prescribe(ctx, p); err != nil {
				return err
			}
		}
	}
	return nil
}
