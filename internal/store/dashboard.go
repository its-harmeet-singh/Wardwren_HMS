package store

import (
	"context"
	"database/sql"
	"time"

	"hms/internal/alert"
	"hms/internal/auth"
	"hms/internal/medication"
)

type WardLoad struct {
	Name     string `json:"name"`
	Occupied int    `json:"occupied"`
	Total    int    `json:"total"` // beds in service
}

// DashboardAlert identifies a bed, not a patient.
type DashboardAlert struct {
	ID             int64          `json:"id"`
	Bed            string         `json:"bed"`
	Severity       alert.Severity `json:"severity"`
	Score          int            `json:"score"`
	RaisedAt       int64          `json:"raisedAt"`
	AcknowledgedBy string         `json:"acknowledgedBy"`
	Level          int            `json:"level"`
}

// TheatreUse says what a theatre is doing without naming the patient.
type TheatreUse struct {
	Name  string `json:"name"`
	Until int64  `json:"until"` // planned end of the current operation, 0 if free
	Next  int64  `json:"next"`  // start of the next one today, 0 if none
}

type Dashboard struct {
	Theatres        []TheatreUse      `json:"theatres"`
	Wards           []WardLoad        `json:"wards"`
	Waiting         int               `json:"waiting"`
	OldestWaiting   int64             `json:"oldestWaiting"`   // issue time, 0 if none
	EmergencyLevels [6]int            `json:"emergencyLevels"` // index 0 is awaiting triage
	OldestEmergency int64             `json:"oldestEmergency"`
	EmergencyDue    []int64           `json:"emergencyDue"` // when each target wait runs out
	Alerts          []DashboardAlert  `json:"alerts"`
	OnDuty          map[auth.Role]int `json:"onDuty"`
	AdmittedToday   int               `json:"admittedToday"`
	DischargedToday int               `json:"dischargedToday"`
	Appointments    int               `json:"appointments"` // still expected today
	LabPending      int               `json:"labPending"`
	ToDispense      int               `json:"toDispense"`
	LowStock        int               `json:"lowStock"`
	OverdueDoses    int               `json:"overdueDoses"`
}

func (s *Store) Dashboard(ctx context.Context) (Dashboard, error) {
	d := Dashboard{EmergencyDue: []int64{}, Alerts: []DashboardAlert{}, OnDuty: map[auth.Role]int{}}
	var err error
	if d.Wards, err = list(ctx, s.db, func(r *sql.Rows, v *WardLoad) error { return r.Scan(&v.Name, &v.Occupied, &v.Total) },
		`SELECT w.name, COALESCE(SUM(b.state='occupied'),0), COALESCE(SUM(b.state<>'out_of_service'),0)
		 FROM wards w LEFT JOIN beds b ON b.ward_id=w.id GROUP BY w.id ORDER BY w.id`); err != nil {
		return d, err
	}
	if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(MIN(issued_at),0) FROM tokens WHERE day=? AND state='waiting'`, s.today()).
		Scan(&d.Waiting, &d.OldestWaiting); err != nil {
		return d, err
	}
	emergency, err := s.Emergency(ctx)
	if err != nil {
		return d, err
	}
	for _, e := range emergency {
		d.EmergencyLevels[e.Level]++
		if e.DueAt != 0 {
			d.EmergencyDue = append(d.EmergencyDue, e.DueAt)
		}
		if d.OldestEmergency == 0 || e.ArrivedAt < d.OldestEmergency {
			d.OldestEmergency = e.ArrivedAt
		}
	}
	alerts, err := s.Alerts(ctx)
	if err != nil {
		return d, err
	}
	for _, a := range alerts {
		d.Alerts = append(d.Alerts, DashboardAlert{a.ID, a.Bed, a.Severity, a.Score, a.RaisedAt, a.AcknowledgedBy, a.Level})
	}
	type count struct {
		role auth.Role
		n    int
	}
	duty, err := list(ctx, s.db, func(r *sql.Rows, v *count) error { return r.Scan(&v.role, &v.n) },
		`SELECT role,COUNT(*) FROM staff WHERE on_duty=1 AND active=1 GROUP BY role`)
	if err != nil {
		return d, err
	}
	for _, c := range duty {
		d.OnDuty[c.role] = c.n
	}
	y, m, day := s.now().Date()
	midnight := ms(time.Date(y, m, day, 0, 0, 0, 0, s.now().Location()))
	err = s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(admitted_at>=?1),0),COALESCE(SUM(discharged_at>=?1),0) FROM admissions`, midnight).
		Scan(&d.AdmittedToday, &d.DischargedToday)
	if err != nil {
		return d, err
	}
	now := s.now()
	tomorrow := ms(time.Date(y, m, day+1, 0, 0, 0, 0, now.Location()))
	if d.Theatres, err = list(ctx, s.db, func(r *sql.Rows, v *TheatreUse) error { return r.Scan(&v.Name, &v.Until, &v.Next) },
		`SELECT t.name,COALESCE((SELECT ends_at FROM operations WHERE theatre_id=t.id AND state='in_theatre'),0),
		COALESCE((SELECT MIN(starts_at) FROM operations WHERE theatre_id=t.id AND state='scheduled' AND starts_at<?),0) FROM theatres t ORDER BY t.id`, tomorrow); err != nil {
		return d, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM appointments WHERE state='booked' AND starts_at>=?1 AND starts_at<?2),
		(SELECT COUNT(*) FROM lab_orders WHERE state IN ('ordered','collected')),
		(SELECT COUNT(*) FROM prescriptions WHERE state='ordered'),
		(SELECT COUNT(*) FROM medicines m WHERE m.reorder_level>(SELECT COALESCE(SUM(quantity),0) FROM batches WHERE medicine_id=m.id AND expires_on>=?3)),
		(SELECT COUNT(*) FROM doses WHERE state='due' AND due_at<?4)`,
		midnight, tomorrow, s.today(), ms(now.Add(-medication.Window))).
		Scan(&d.Appointments, &d.LabPending, &d.ToDispense, &d.LowStock, &d.OverdueDoses)
	return d, err
}
