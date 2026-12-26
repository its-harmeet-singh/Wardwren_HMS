package simulator

import (
	"context"
	"math/rand/v2"
	"time"

	"hms/internal/auth"
	"hms/internal/roster"
	"hms/internal/store"
)

const historyDays = 10

var (
	insurers     = []string{"Northfield Health", "Civic Mutual", "Harbour Cover"}
	checked      = store.Checklist{Identity: true, Site: true, Consent: true}
	wardPrices   = map[string]int64{"General Ward": 42_000, "Intensive Care": 180_000, "Maternity": 55_000, "Surgical": 60_000}
	instructions = []string{"Rest for a week. Return if the pain or fever comes back.", "Keep the wound dry for five days. No heavy lifting for four weeks.", "Drink plenty of fluids. See your own doctor in two weeks."}
)

func summary() store.SummaryInput {
	c := pick(consultations)
	return store.SummaryInput{Diagnosis: c.Diagnosis, Treatment: c.Plan, Instructions: pick(instructions), FollowUpOn: time.Now().AddDate(0, 0, 14).Format(time.DateOnly)}
}

func (s *Simulator) seedPrices(ctx context.Context) error {
	prices, err := s.st.Prices(ctx)
	if err != nil {
		return err
	}
	for _, p := range prices {
		switch {
		case p.Kind == "ward":
			for name, amount := range wardPrices {
				if p.Name == name+", per night" {
					p.Amount = amount
				}
			}
		case p.Kind == "medicine" && p.Amount == 0:
			p.Amount = 20 + 15*(p.ID%9)
		default:
			continue
		}
		if err := s.st.SetPrice(ctx, s.demo[auth.Admin], p); err != nil {
			return err
		}
	}
	return nil
}

func (s *Simulator) insure(ctx context.Context, patient int64) error {
	if rand.IntN(5) < 2 {
		return nil
	}
	return s.st.SetInsurance(ctx, s.reception, patient, store.Insurance{Insurer: pick(insurers), PolicyNumber: "P" + time.UnixMilli(patient*7919).Format("150405"), CoverPercent: pick([]int64{70, 80, 90, 100})})
}

// seedShifts plans three weeks. Everyone keeps one kind of shift, five days in
// seven, which leaves a few gaps for the visitor to find.
func (s *Simulator) seedShifts(ctx context.Context, staff []store.Actor) error {
	start := time.Now().AddDate(0, 0, -7)
	for i, p := range staff {
		period := []roster.Period{roster.Early, roster.Late, roster.Night}[i%3]
		for d := range 21 {
			if (d+i*2)%7 >= 5 {
				continue
			}
			if err := s.st.SetShift(ctx, s.demo[auth.Admin], store.Shift{StaffID: p.ID, Day: start.AddDate(0, 0, d).Format(time.DateOnly), Period: period}); err != nil {
				return err
			}
		}
	}
	return nil
}

// seedHistory plays the days before today, so that reports have something to
// show. Every patient has gone home by yesterday.
func (s *Simulator) seedHistory(ctx context.Context, ago func(time.Duration)) error {
	beds, err := s.st.Beds(ctx, true)
	if err != nil {
		return err
	}
	now := time.Now()
	var at time.Time
	clock := func(back, hour, minute int) {
		at = time.Date(now.Year(), now.Month(), now.Day()-back, hour, minute, 0, 0, time.Local)
		ago(time.Since(at))
	}
	type stay struct{ admission, patient, bed int64 }
	leaving := map[int][]stay{}
	for back := historyDays; back >= 1; back-- {
		var home []int64
		for i := range 2 + rand.IntN(4) { // outpatients
			clock(back, 9+i, 10)
			p, err := s.newPatient(ctx)
			if err != nil {
				return err
			}
			t, err := s.st.IssueToken(ctx, s.reception, p, 1)
			if err != nil {
				return err
			}
			clock(back, 9+i, 25+rand.IntN(20))
			id, err := s.st.CallNext(ctx, s.doctors[0], t.DepartmentID)
			if err != nil {
				return err
			}
			states := []string{"in_consultation", "done"}
			if rand.IntN(8) == 0 {
				states = []string{"no_show"}
			} else {
				home = append(home, p)
			}
			for _, state := range states {
				if err := s.st.MoveToken(ctx, s.doctors[0], id, state); err != nil {
					return err
				}
			}
		}
		for _, l := range leaving[back] {
			clock(back, 11, 0)
			if err := s.st.Discharge(ctx, pick(s.doctors), l.admission, summary()); err != nil {
				return err
			}
			if err := s.st.MarkClean(ctx, s.nurse, l.bed); err != nil {
				return err
			}
			home = append(home, l.patient)
		}
		for i := range 2 + rand.IntN(4) { // emergency
			hour := 8 + 3*i
			clock(back, hour, 5)
			p, err := s.newPatient(ctx)
			if err != nil {
				return err
			}
			e, err := s.st.EmergencyArrive(ctx, s.reception, p, pick(complaints))
			if err != nil {
				return err
			}
			clock(back, hour, 5+rand.IntN(8))
			if err := s.st.Triage(ctx, s.nurse, e, pick([]int{2, 3, 3, 4, 4, 5})); err != nil {
				return err
			}
			clock(back, hour+rand.IntN(2), 15+rand.IntN(40))
			if back > 1 && i < 2 { // the first two each day are admitted
				bed := beds[(back*2+i)*3%len(beds)]
				a, err := s.st.RequestAdmission(ctx, pick(s.doctors), p, bed.WardID, pick(reasons))
				if err != nil {
					return err
				}
				if err := s.st.ReserveBed(ctx, s.nurse, a, bed.ID); err != nil {
					return err
				}
				if err := s.st.ConfirmArrival(ctx, s.nurse, a); err != nil {
					return err
				}
				out := max(1, back-1-rand.IntN(4))
				leaving[out] = append(leaving[out], stay{a, p, bed.ID})
				if i == 0 {
					if err := s.pastOperation(ctx, p, back, clock); err != nil {
						return err
					}
				}
				continue
			}
			if err := s.st.CloseEmergency(ctx, pick(s.doctors), e, "treated"); err != nil {
				return err
			}
			home = append(home, p)
		}
		clock(back, 23, 0)
		for _, p := range home {
			if err := s.settle(ctx, p); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Simulator) pastOperation(ctx context.Context, patient int64, back int, clock func(back, hour, minute int)) error {
	now := time.Now()
	clock(back, 15, 0)
	id, err := s.operate(ctx, s.doctors[1], patient, 1+rand.Int64N(3), time.Date(now.Year(), now.Month(), now.Day()-back, 15, 30, 0, 0, time.Local))
	if err != nil {
		return err
	}
	if rand.IntN(7) == 0 {
		return s.st.CancelOperation(ctx, s.doctors[1], id, "Patient not fit for surgery")
	}
	clock(back, 15, 35)
	if err := s.st.StartOperation(ctx, s.nurse, id, checked); err != nil {
		return err
	}
	clock(back, 16, 50)
	if err := s.st.FinishOperation(ctx, s.nurse, id); err != nil {
		return err
	}
	clock(back, 18, 0)
	return s.st.LeaveRecovery(ctx, s.nurse, id)
}

func (s *Simulator) operate(ctx context.Context, surgeon store.Actor, patient, theatre int64, start time.Time) (int64, error) {
	procedures, err := s.st.Procedures(ctx)
	if err != nil {
		return 0, err
	}
	p := pick(procedures)
	return s.st.ScheduleOperation(ctx, surgeon, store.OperationInput{PatientID: patient, TheatreID: theatre, SurgeonID: surgeon.ID, ProcedureID: p.ID,
		StartsAt: start.UnixMilli(), Minutes: (p.Minutes + 14) / 15 * 15})
}

// settle invoices a patient and usually collects the money.
func (s *Simulator) settle(ctx context.Context, patient int64) error {
	if err := s.insure(ctx, patient); err != nil {
		return err
	}
	id, err := s.st.IssueInvoice(ctx, s.clerk, patient)
	if err != nil {
		return err
	}
	if rand.IntN(6) == 0 {
		return nil // still unpaid
	}
	if err := refused(s.st.SubmitClaim(ctx, s.clerk, id)); err != nil {
		return err
	}
	d, err := s.st.InvoiceDetail(ctx, id)
	if err != nil {
		return err
	}
	if d.PatientDue > 0 {
		if err := s.st.TakePayment(ctx, s.clerk, id, d.PatientDue, pick([]string{"cash", "card", "card", "transfer"})); err != nil {
			return err
		}
	}
	if d.Claim == nil || rand.IntN(4) == 0 {
		return nil
	}
	if err := s.st.MoveClaim(ctx, s.clerk, d.Claim.ID, "approved", d.Claim.Amount, ""); err != nil {
		return err
	}
	return s.st.MoveClaim(ctx, s.clerk, d.Claim.ID, "paid", 0, "")
}

// book finds the next time that suits a theatre and a surgeon.
func (s *Simulator) book(ctx context.Context, surgeon store.Actor, patient, theatre int64, from time.Time) error {
	from = from.Truncate(15 * time.Minute)
	for i := range 24 {
		_, err := s.operate(ctx, surgeon, patient, theatre, from.Add(time.Duration(i)*15*time.Minute))
		if err == nil || refused(err) != nil {
			return err
		}
	}
	return nil
}

// seedTheatres plans today: one operation about to start in each theatre, one
// of them for the demo doctor, and more to follow.
func (s *Simulator) seedTheatres(ctx context.Context, patients []int64) error {
	now := time.Now()
	for i, o := range []struct {
		surgeon store.Actor
		theatre int64
		in      time.Duration
	}{
		{s.doctors[1], 1, -45 * time.Minute}, {s.doctors[2], 2, -30 * time.Minute}, {s.demo[auth.Doctor], 3, 30 * time.Minute},
		{s.doctors[3], 1, 2 * time.Hour}, {s.doctors[0], 2, 3 * time.Hour}, {s.doctors[1], 3, 26 * time.Hour},
	} {
		if err := s.book(ctx, o.surgeon, patients[i*3], o.theatre, now.Add(o.in)); err != nil {
			return err
		}
	}
	return nil
}

// theatreStep moves one operation along. The demo doctor's are left alone.
func (s *Simulator) theatreStep(ctx context.Context) error {
	ops, err := s.st.Operations(ctx, "")
	if err != nil {
		return err
	}
	now := time.Now()
	planned := 0
	for _, o := range ops {
		if o.State == "scheduled" {
			planned++
		}
		if o.SurgeonID == s.demo[auth.Doctor].ID {
			continue
		}
		switch {
		case o.State == "scheduled" && o.StartsAt <= now.UnixMilli():
			err = s.st.StartOperation(ctx, s.nurse, o.ID, checked)
		case o.State == "in_theatre" && o.EndsAt <= now.UnixMilli():
			err = s.st.FinishOperation(ctx, s.nurse, o.ID)
		case o.State == "recovery" && o.FinishedAt <= now.Add(-20*time.Minute).UnixMilli():
			err = s.st.LeaveRecovery(ctx, s.nurse, o.ID)
		default:
			continue
		}
		if err == nil || refused(err) != nil {
			return err
		}
	}
	if planned >= 3 {
		return nil
	}
	admissions, err := s.st.Admissions(ctx)
	if err != nil || len(admissions) == 0 {
		return err
	}
	if a := pick(admissions); a.State == "active" && s.mine[a.ID] {
		return s.book(ctx, pick(s.doctors), a.PatientID, 1+rand.Int64N(3), now.Add(time.Hour))
	}
	return nil
}

// billingStep does one piece of office work, leaving plenty for the visitor.
func (s *Simulator) billingStep(ctx context.Context) error {
	invoices, err := s.st.Invoices(ctx)
	if err != nil {
		return err
	}
	settled := time.Now().Add(-4 * patience).UnixMilli()
	unpaid := 0
	for _, v := range invoices {
		if v.Paid == v.Total {
			continue
		}
		unpaid++
		if unpaid <= 5 || rand.IntN(3) > 0 {
			continue
		}
		switch c := v.Claim; {
		case c != nil && c.State == "submitted" && c.SubmittedAt < settled:
			if rand.IntN(6) == 0 {
				return refused(s.st.MoveClaim(ctx, s.clerk, c.ID, "rejected", 0, "Treatment not covered by this policy"))
			}
			return refused(s.st.MoveClaim(ctx, s.clerk, c.ID, "approved", c.Amount, ""))
		case c != nil && c.State == "approved":
			return refused(s.st.MoveClaim(ctx, s.clerk, c.ID, "paid", 0, ""))
		case v.PatientDue > 0 && v.IssuedAt < settled:
			return refused(s.st.TakePayment(ctx, s.clerk, v.ID, v.PatientDue, "card"))
		}
	}
	accounts, err := s.st.Accounts(ctx)
	if err != nil {
		return err
	}
	if len(accounts) > 8 && !accounts[0].Admitted {
		if err := refused(s.insure(ctx, accounts[0].PatientID)); err != nil {
			return err
		}
		id, err := s.st.IssueInvoice(ctx, s.clerk, accounts[0].PatientID)
		if err != nil {
			return refused(err)
		}
		return refused(s.st.SubmitClaim(ctx, s.clerk, id))
	}
	return nil
}
