package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

const (
	slotLength  = 15 * time.Minute
	clinicOpens = 9  // hour of the first slot
	clinicShuts = 17 // no slot starts at or after this hour
	bookAhead   = 180 * 24 * time.Hour
)

type Doctor struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (s *Store) Doctors(ctx context.Context) ([]Doctor, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Doctor) error { return r.Scan(&v.ID, &v.Name) },
		`SELECT id,name FROM staff WHERE role='doctor' AND active=1 ORDER BY name`)
}

type Appointment struct {
	ID         int64  `json:"id"`
	PatientID  int64  `json:"patientId"`
	Patient    string `json:"patient"`
	MRN        string `json:"mrn"`
	DoctorID   int64  `json:"doctorId"`
	Doctor     string `json:"doctor"`
	Department string `json:"department"`
	StartsAt   int64  `json:"startsAt"`
	Reason     string `json:"reason"`
	State      string `json:"state"`
}

// Appointments lists one day, given as YYYY-MM-DD; empty means today.
func (s *Store) Appointments(ctx context.Context, day string) ([]Appointment, error) {
	if day == "" {
		day = s.today()
	}
	from, err := time.ParseInLocation(time.DateOnly, day, s.now().Location())
	if err != nil {
		return nil, fail(Invalid, "Choose a valid date")
	}
	return list(ctx, s.db, func(r *sql.Rows, v *Appointment) error {
		err := r.Scan(&v.ID, &v.PatientID, &v.Patient, &v.DoctorID, &v.Doctor, &v.Department, &v.StartsAt, &v.Reason, &v.State)
		v.MRN = MRN(v.PatientID)
		return err
	}, `SELECT a.id,a.patient_id,p.name,a.doctor_id,s.name,d.name,a.starts_at,a.reason,a.state
		FROM appointments a JOIN patients p ON p.id=a.patient_id JOIN staff s ON s.id=a.doctor_id JOIN departments d ON d.id=a.department_id
		WHERE a.starts_at>=? AND a.starts_at<? AND a.state<>'cancelled' ORDER BY a.starts_at,s.name`, ms(from), ms(from.AddDate(0, 0, 1)))
}

type Booking struct {
	PatientID    int64  `json:"patientId"`
	DoctorID     int64  `json:"doctorId"`
	DepartmentID int64  `json:"departmentId"`
	StartsAt     int64  `json:"startsAt"`
	Reason       string `json:"reason"`
}

func (s *Store) Book(ctx context.Context, by Actor, b Booking) (int64, error) {
	b.Reason = strings.TrimSpace(b.Reason)
	if b.Reason == "" || len(b.Reason) > 500 {
		return 0, fail(Invalid, "Give a reason for the appointment")
	}
	now := s.now()
	at := time.UnixMilli(b.StartsAt).In(now.Location())
	if at.Hour() < clinicOpens || at.Hour() >= clinicShuts || !at.Equal(at.Truncate(slotLength)) {
		return 0, fail(Invalid, "Appointments are every 15 minutes from 09:00 to 16:45")
	}
	if !at.After(now) || at.After(now.Add(bookAhead)) {
		return 0, fail(Invalid, "Choose a time in the next six months")
	}
	var id int64
	err := s.write(ctx, by, func(c *change) error {
		if err := c.needPatient(b.PatientID); err != nil {
			return err
		}
		if found, err := c.exists(`SELECT 1 FROM staff s, departments d WHERE s.id=? AND s.role='doctor' AND s.active=1 AND d.id=?`, b.DoctorID, b.DepartmentID); err != nil {
			return err
		} else if !found {
			return fail(Invalid, "Choose a doctor and a department")
		}
		if taken, err := c.exists(`SELECT 1 FROM appointments WHERE doctor_id=? AND starts_at=? AND state NOT IN ('cancelled','missed')`, b.DoctorID, b.StartsAt); err != nil {
			return err
		} else if taken {
			return fail(Conflict, "That time was just taken")
		}
		if busy, err := c.exists(`SELECT 1 FROM appointments WHERE patient_id=? AND starts_at=? AND state NOT IN ('cancelled','missed')`, b.PatientID, b.StartsAt); err != nil {
			return err
		} else if busy {
			return fail(Conflict, "This patient has another appointment at that time")
		}
		if operating, err := c.exists(`SELECT 1 FROM operations WHERE surgeon_id=? AND state IN ('scheduled','in_theatre') AND starts_at<? AND ends_at>?`,
			b.DoctorID, b.StartsAt+slotLength.Milliseconds(), b.StartsAt); err != nil {
			return err
		} else if operating {
			return fail(Conflict, "The doctor is operating at that time")
		}
		var err error
		if id, err = c.insert(`INSERT INTO appointments(patient_id,doctor_id,department_id,starts_at,reason,created_at) VALUES(?,?,?,?,?,?)`,
			b.PatientID, b.DoctorID, b.DepartmentID, b.StartsAt, b.Reason, ms(c.now)); err != nil {
			return err
		}
		c.touch(TopicVisits)
		return c.audit("appointment.book", "patient", b.PatientID, "")
	})
	return id, err
}

// CheckIn puts a booked patient into today's outpatient queue.
func (s *Store) CheckIn(ctx context.Context, by Actor, id int64) (Token, error) {
	var t Token
	err := s.write(ctx, by, func(c *change) error {
		var patient, department, doctor, at int64
		if err := c.get(fail(Conflict, "This appointment is not waiting for check-in"), []any{&patient, &department, &doctor, &at},
			`UPDATE appointments SET state='arrived' WHERE id=? AND state='booked' RETURNING patient_id,department_id,doctor_id,starts_at`, id); err != nil {
			return err
		}
		if time.UnixMilli(at).In(c.now.Location()).Format(time.DateOnly) != c.now.Format(time.DateOnly) {
			return fail(Conflict, "This appointment is on another day")
		}
		var err error
		t, err = c.issueToken(patient, department, id, doctor)
		c.touch(TopicVisits)
		return err
	})
	return t, err
}

// CloseBooking ends a booking that will not go ahead: "cancelled" or "missed".
func (s *Store) CloseBooking(ctx context.Context, by Actor, id int64, state string) error {
	if state != "cancelled" && state != "missed" {
		return fail(Invalid, "Unknown outcome")
	}
	return s.write(ctx, by, func(c *change) error {
		var patient, at int64
		if err := c.get(fail(Conflict, "This appointment has already moved on"), []any{&patient, &at},
			`UPDATE appointments SET state=? WHERE id=? AND state='booked' RETURNING patient_id,starts_at`, state, id); err != nil {
			return err
		}
		if state == "missed" && at > ms(c.now) {
			return fail(Conflict, "This appointment has not started yet")
		}
		c.touch(TopicVisits)
		return c.audit("appointment."+state, "patient", patient, "")
	})
}
