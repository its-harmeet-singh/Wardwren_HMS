package simulator

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"math/rand/v2"
	"sync/atomic"
	"time"

	"hms/internal/auth"
	"hms/internal/store"
	"hms/internal/vitals"
)

var simulated = store.Actor{Name: "Simulator"}

const (
	readingsPerStep = 2  // patients measured each second
	worsenSteps     = 6  // readings to go from well to very ill
	illSteps        = 24 // readings before recovery starts
)

// Clock is the store's clock in demo mode. While the hospital is being filled it
// runs in the past, so that patients have been there for a believable time.
type Clock struct{ behind atomic.Int64 }

func (c *Clock) Now() time.Time { return time.Now().Add(-time.Duration(c.behind.Load())) }

type Simulator struct {
	st                  *store.Store
	reception, nurse    store.Actor
	labTech, pharmacist store.Actor
	clerk               store.Actor
	demo                map[auth.Role]store.Actor // the visitor's accounts
	medicines           []int64
	doctors             []store.Actor
	wards               []int64
	turn                int
	step                int
	base                map[int64]vitals.Reading // each patient's usual readings
	sick                map[int64]int            // readings since a patient began to deteriorate
	mine                map[int64]bool           // admissions the simulator started
}

// New fills an empty database. ago sets how far in the past the store's clock
// is; it ends at zero.
func New(ctx context.Context, st *store.Store, ago func(time.Duration)) (*Simulator, error) {
	s := &Simulator{st: st, base: map[int64]vitals.Reading{}, sick: map[int64]int{}, mine: map[int64]bool{}, demo: map[auth.Role]store.Actor{}}
	defer ago(0)
	return s, s.seed(ctx, ago)
}

// Run keeps the hospital busy until ctx ends.
func (s *Simulator) Run(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if err := s.Step(ctx); err != nil && ctx.Err() == nil {
				// Real users act on the same patients, so losing a race is normal.
				var known *store.Error
				if !errors.As(err, &known) {
					slog.Error("simulator", "err", err)
				}
			}
		}
	}
}

// Step is one second of hospital activity.
func (s *Simulator) Step(ctx context.Context) error {
	s.step++
	if err := s.measure(ctx); err != nil {
		return err
	}
	switch s.step % 40 {
	case 5:
		return s.outpatientArrival(ctx)
	case 10, 30:
		return s.seeOutpatients(ctx)
	case 15:
		return s.emergencyArrival(ctx)
	case 25:
		return s.triageOne(ctx)
	case 35:
		return s.moveBeds(ctx)
	}
	return s.clinicalStep(ctx)
}

func (s *Simulator) measure(ctx context.Context) error {
	all, err := s.st.Admissions(ctx)
	if err != nil {
		return err
	}
	var active []int64
	present := map[int64]bool{}
	for _, a := range all {
		if a.State == "active" {
			active = append(active, a.ID)
			present[a.ID] = true
		}
	}
	for id := range s.base {
		if !present[id] { // discharged
			delete(s.base, id)
			delete(s.sick, id)
		}
	}
	if len(active) == 0 {
		return nil
	}
	if s.step%90 == 8 && len(s.sick) < 2 {
		s.sick[pick(active)] = 0
	}
	// A deteriorating patient is measured more often, as on a real ward.
	due := []int64{}
	if s.step%4 == 0 {
		for id := range s.sick {
			due = append(due, id)
		}
	}
	for range readingsPerStep {
		s.turn++
		due = append(due, active[s.turn%len(active)])
	}
	for _, id := range due {
		if err := s.st.RecordVitals(ctx, simulated, id, "simulator", s.next(id)); err != nil {
			return err
		}
	}
	return nil
}

// next returns a patient's next reading: usual values with small variation,
// shifted while the patient is deteriorating.
func (s *Simulator) next(id int64) vitals.Reading {
	b, known := s.base[id]
	if !known {
		b = vitals.Reading{RespRate: 14 + rand.IntN(4), SpO2: 97 + rand.IntN(2), Systolic: 116 + rand.IntN(20), Diastolic: 70 + rand.IntN(12),
			Pulse: 64 + rand.IntN(18), Consciousness: vitals.Alert, Temperature: 36.5 + rand.Float64()*0.8}
		s.base[id] = b
	}
	r := b
	vary := func(n int) int { return rand.IntN(2*n+1) - n }
	r.RespRate += vary(1)
	r.SpO2 = min(100, r.SpO2+vary(1))
	r.Systolic += vary(4)
	r.Diastolic += vary(3)
	r.Pulse += vary(4)
	r.Temperature = math.Round((r.Temperature+rand.Float64()*0.2-0.1)*10) / 10

	n, sick := s.sick[id]
	if !sick {
		return r
	}
	s.sick[id]++
	severity := math.Min(1, float64(n)/worsenSteps)
	if n > illSteps {
		severity = 1 - float64(n-illSteps)/worsenSteps
	}
	if severity <= 0 && n > illSteps {
		delete(s.sick, id)
		return r
	}
	shift := func(by float64) int { return int(math.Round(by * severity)) }
	r.RespRate += shift(10)
	r.SpO2 -= shift(7)
	r.Systolic -= shift(24)
	r.Diastolic -= shift(12)
	r.Pulse += shift(42)
	r.Temperature = math.Round((r.Temperature+1.6*severity)*10) / 10
	r.OnOxygen = severity > 0.7
	return r
}

func (s *Simulator) emergencyArrival(ctx context.Context) error {
	waiting, err := s.st.Emergency(ctx)
	if err != nil {
		return err
	}
	if len(waiting) >= 12 { // someone has been treated
		last := waiting[len(waiting)-1]
		if last.Admission == "" {
			if err := s.st.CloseEmergency(ctx, pick(s.doctors), last.ID, "treated"); err != nil {
				return err
			}
		}
	}
	p, err := s.newPatient(ctx)
	if err != nil {
		return err
	}
	_, err = s.st.EmergencyArrive(ctx, s.reception, p, pick(complaints))
	return err
}

func (s *Simulator) triageOne(ctx context.Context) error {
	waiting, err := s.st.Emergency(ctx)
	if err != nil {
		return err
	}
	for _, e := range waiting {
		if e.Level == 0 {
			return s.st.Triage(ctx, s.nurse, e.ID, pick([]int{2, 3, 3, 3, 4, 4, 5}))
		}
	}
	return nil
}

func (s *Simulator) outpatientArrival(ctx context.Context) error {
	deps, err := s.st.Departments(ctx)
	if err != nil {
		return err
	}
	p, err := s.newPatient(ctx)
	if err != nil {
		return err
	}
	_, err = s.st.IssueToken(ctx, s.reception, p, pick(deps).ID)
	return err
}

// seeOutpatients moves one doctor's current visit along, or calls the next
// patient. Each doctor covers one department.
func (s *Simulator) seeOutpatients(ctx context.Context) error {
	deps, err := s.st.Departments(ctx)
	if err != nil {
		return err
	}
	tokens, err := s.st.Tokens(ctx)
	if err != nil {
		return err
	}
	i := rand.IntN(min(len(s.doctors), len(deps)))
	for _, t := range tokens {
		if t.DoctorID == s.doctors[i].ID {
			next := map[string]string{"called": "in_consultation", "in_consultation": "done"}[t.State]
			return s.st.MoveToken(ctx, s.doctors[i], t.ID, next)
		}
	}
	_, err = s.st.CallNext(ctx, s.doctors[i], deps[i].ID)
	return err
}

// moveBeds does one piece of ward work: clean a bed, settle a patient into a
// reserved one, or start or end an admission.
func (s *Simulator) moveBeds(ctx context.Context) error {
	beds, err := s.st.Beds(ctx, true)
	if err != nil {
		return err
	}
	free := map[int64][]int64{}
	occupied := 0
	for _, b := range beds {
		switch b.State {
		case "cleaning":
			return s.st.MarkClean(ctx, s.nurse, b.ID)
		case "free":
			free[b.WardID] = append(free[b.WardID], b.ID)
		case "occupied":
			occupied++
		}
	}
	admissions, err := s.st.Admissions(ctx)
	if err != nil {
		return err
	}
	for _, a := range admissions {
		// Only the simulator's own patients: leave a visitor's work to them.
		if a.State == "reserved" && s.mine[a.ID] {
			return s.st.ConfirmArrival(ctx, s.nurse, a.ID)
		}
		if a.State == "requested" && s.mine[a.ID] && len(free[a.WardID]) > 0 {
			return s.st.ReserveBed(ctx, s.nurse, a.ID, free[a.WardID][0])
		}
	}
	if occupied*4 > len(beds)*3 { // over three quarters full
		for _, a := range admissions {
			if _, sick := s.sick[a.ID]; a.State == "active" && s.mine[a.ID] && !sick {
				return s.st.Discharge(ctx, pick(s.doctors), a.ID, summary())
			}
		}
	}
	waiting, err := s.st.Emergency(ctx)
	if err != nil {
		return err
	}
	for _, e := range waiting {
		if e.Admission == "" && e.Level > 0 && e.Level <= 3 {
			id, err := s.st.RequestAdmission(ctx, pick(s.doctors), e.PatientID, pick(s.wards), e.Complaint)
			if err == nil {
				s.mine[id] = true
			}
			return err
		}
	}
	return nil
}

// SetBehind moves the clock into the past.
func (c *Clock) SetBehind(d time.Duration) { c.behind.Store(int64(d)) }
