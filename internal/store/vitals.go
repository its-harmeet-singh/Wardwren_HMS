package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"hms/internal/alert"
	"hms/internal/vitals"
)

type VitalsView struct {
	ID      int64  `json:"id"`
	TakenAt int64  `json:"takenAt"`
	Source  string `json:"source"`
	By      string `json:"by"`
	vitals.Reading
	Score    int            `json:"score"`
	Severity alert.Severity `json:"severity"`
}

const vitalsColumns = `v.id,v.taken_at,v.source,COALESCE(s.name,''),v.resp_rate,v.spo2,v.on_oxygen,v.systolic,v.diastolic,v.pulse,v.consciousness,v.temperature,v.score,v.max_single`

func (v *VitalsView) scan(r *sql.Rows, extra ...any) error {
	var single int
	err := r.Scan(append([]any{&v.ID, &v.TakenAt, &v.Source, &v.By, &v.RespRate, &v.SpO2, &v.OnOxygen, &v.Systolic, &v.Diastolic,
		&v.Pulse, &v.Consciousness, &v.Temperature, &v.Score, &single}, extra...)...)
	v.Severity = alert.SeverityOf(v.Score, single)
	return err
}

// RecordVitals stores and scores a reading, and raises, updates or closes the
// patient's alert. source is "nurse" or "simulator".
func (s *Store) RecordVitals(ctx context.Context, by Actor, admissionID int64, source string, r vitals.Reading) error {
	if err := vitals.Validate(r); err != nil {
		msg := err.Error()
		return fail(Invalid, "%s", strings.ToUpper(msg[:1])+msg[1:])
	}
	res := vitals.Score(r)
	return s.write(ctx, by, func(c *change) error {
		a, err := c.admission(admissionID)
		if err != nil {
			return err
		}
		if a.state != "active" {
			return fail(Conflict, "This patient is not on a ward")
		}
		if _, err := c.insert(`INSERT INTO vitals(admission_id,taken_at,source,recorded_by,resp_rate,spo2,on_oxygen,systolic,diastolic,pulse,consciousness,temperature,score,max_single)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, a.id, ms(c.now), source, nullID(by.ID), r.RespRate, r.SpO2, r.OnOxygen, r.Systolic, r.Diastolic,
			r.Pulse, r.Consciousness, r.Temperature, res.Total, res.MaxSingle); err != nil {
			return err
		}
		c.touch(TopicVitals)
		if source == "nurse" { // automatic readings already carry their own source and time
			if err := c.audit("vitals.record", "patient", a.patient, ""); err != nil {
				return err
			}
		}
		return c.updateAlert(a, alert.SeverityOf(res.Total, res.MaxSingle), res.Total)
	})
}

func (c *change) updateAlert(a admission, sev alert.Severity, score int) error {
	var cur *alert.State
	var id, raised int64
	var found alert.State
	err := c.QueryRowContext(c.ctx, `SELECT id,severity,status,score,raised_at,normal_streak FROM alerts WHERE admission_id=? AND status<>'closed'`, a.id).
		Scan(&id, &found.Severity, &found.Status, &found.Score, &raised, &found.NormalStreak)
	switch {
	case err == nil:
		found.RaisedAt = time.UnixMilli(raised)
		cur = &found
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}

	next := alert.Next(cur, sev, score, c.now)
	if next == nil {
		return nil
	}
	c.touch(TopicAlerts)
	if cur == nil {
		if _, err := c.insert(`INSERT INTO alerts(admission_id,severity,status,score,raised_at) VALUES(?,?,?,?,?)`,
			a.id, next.Severity, next.Status, next.Score, ms(next.RaisedAt)); err != nil {
			return err
		}
		return c.audit("alert.raise", "patient", a.patient, "")
	}
	var closed any
	if next.Status == alert.Closed {
		closed = ms(c.now)
	}
	if err := c.exec(`UPDATE alerts SET severity=?,status=?,score=?,raised_at=?,normal_streak=?,closed_at=? WHERE id=?`,
		next.Severity, next.Status, next.Score, ms(next.RaisedAt), next.NormalStreak, closed, id); err != nil {
		return err
	}
	switch {
	case next.Status == alert.Closed:
		return c.audit("alert.close", "patient", a.patient, "")
	case next.Severity > cur.Severity:
		return c.audit("alert.worsen", "patient", a.patient, "")
	}
	return nil
}

// VitalsHistory returns the latest 60 readings, oldest first.
func (s *Store) VitalsHistory(ctx context.Context, admissionID int64) ([]VitalsView, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *VitalsView) error { return v.scan(r) },
		`SELECT * FROM (SELECT `+vitalsColumns+` FROM vitals v LEFT JOIN staff s ON s.id=v.recorded_by WHERE v.admission_id=? ORDER BY v.id DESC LIMIT 60) ORDER BY 1`, admissionID)
}

func (s *Store) AdmissionPatient(ctx context.Context, admissionID int64) (id int64, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT patient_id FROM admissions WHERE id=?`, admissionID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fail(NotFound, "Admission not found")
	}
	return id, err
}

type MonitorView struct {
	AdmissionID int64  `json:"admissionId"`
	PatientID   int64  `json:"patientId"`
	Patient     string `json:"patient"`
	WardID      int64  `json:"wardId"`
	Bed         string `json:"bed"`
	VitalsView
}

// Monitor returns the latest reading for every patient on a ward.
func (s *Store) Monitor(ctx context.Context) ([]MonitorView, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *MonitorView) error {
		return v.scan(r, &v.AdmissionID, &v.PatientID, &v.Patient, &v.WardID, &v.Bed)
	}, `SELECT `+vitalsColumns+`,a.id,p.id,p.name,a.ward_id,b.code
		FROM admissions a JOIN patients p ON p.id=a.patient_id JOIN beds b ON b.id=a.bed_id
		JOIN vitals v ON v.id=(SELECT MAX(id) FROM vitals WHERE admission_id=a.id) LEFT JOIN staff s ON s.id=v.recorded_by
		WHERE a.state='active' ORDER BY b.ward_id,b.id`)
}

type AlertView struct {
	ID             int64          `json:"id"`
	AdmissionID    int64          `json:"admissionId"`
	PatientID      int64          `json:"patientId"`
	Patient        string         `json:"patient"`
	WardID         int64          `json:"wardId"`
	Ward           string         `json:"ward"`
	Bed            string         `json:"bed"`
	Severity       alert.Severity `json:"severity"`
	Status         alert.Status   `json:"status"`
	Score          int            `json:"score"`
	RaisedAt       int64          `json:"raisedAt"`
	AcknowledgedBy string         `json:"acknowledgedBy"`
	AcknowledgedAt int64          `json:"acknowledgedAt"`
	Level          int            `json:"level"` // see alert.Level
}

// Alerts lists every alert that is not closed, most serious first.
func (s *Store) Alerts(ctx context.Context) ([]AlertView, error) {
	now := s.now()
	return list(ctx, s.db, func(r *sql.Rows, v *AlertView) error {
		err := r.Scan(&v.ID, &v.AdmissionID, &v.PatientID, &v.Patient, &v.WardID, &v.Ward, &v.Bed, &v.Severity, &v.Status, &v.Score, &v.RaisedAt, &v.AcknowledgedBy, &v.AcknowledgedAt)
		v.Level = alert.Level(alert.State{Status: v.Status, RaisedAt: time.UnixMilli(v.RaisedAt)}, now)
		return err
	}, `SELECT x.id,x.admission_id,p.id,p.name,a.ward_id,w.name,b.code,x.severity,x.status,x.score,x.raised_at,COALESCE(s.name,''),COALESCE(x.acknowledged_at,0)
		FROM alerts x JOIN admissions a ON a.id=x.admission_id JOIN patients p ON p.id=a.patient_id JOIN wards w ON w.id=a.ward_id
		JOIN beds b ON b.id=a.bed_id LEFT JOIN staff s ON s.id=x.acknowledged_by AND x.status='acknowledged'
		WHERE x.status<>'closed' ORDER BY x.status='acknowledged', x.severity DESC, x.raised_at`)
}

func (s *Store) Acknowledge(ctx context.Context, by Actor, alertID int64) error {
	return s.write(ctx, by, func(c *change) error {
		var admissionID int64
		if err := c.get(fail(Conflict, "Someone has already dealt with this alert"), []any{&admissionID},
			`UPDATE alerts SET status='acknowledged', acknowledged_by=?, acknowledged_at=? WHERE id=? AND status='open' RETURNING admission_id`,
			nullID(by.ID), ms(c.now), alertID); err != nil {
			return err
		}
		a, err := c.admission(admissionID)
		if err != nil {
			return err
		}
		c.touch(TopicAlerts)
		return c.audit("alert.acknowledge", "patient", a.patient, "")
	})
}

// Tick does the work that depends on time passing. Call it about once a
// second, from one goroutine.
func (s *Store) Tick(ctx context.Context) error {
	if err := s.expireReservations(ctx); err != nil {
		return err
	}
	alerts, err := s.Alerts(ctx)
	if err != nil {
		return err
	}
	levels, changed := map[int64]int{}, false
	for _, a := range alerts {
		levels[a.ID] = a.Level
		changed = changed || s.levels[a.ID] != a.Level
	}
	s.levels = levels
	if changed {
		s.announce(TopicAlerts)
	}
	return nil
}
