package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

const (
	maxOperation = 12 * time.Hour
	earliestCut  = time.Hour // how long before its booked time an operation may start
)

type Named struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (s *Store) Theatres(ctx context.Context) ([]Named, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Named) error { return r.Scan(&v.ID, &v.Name) }, `SELECT id,name FROM theatres ORDER BY id`)
}

type Procedure struct {
	Named
	Minutes int `json:"minutes"`
}

func (s *Store) Procedures(ctx context.Context) ([]Procedure, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Procedure) error { return r.Scan(&v.ID, &v.Name, &v.Minutes) }, `SELECT id,name,minutes FROM procedures ORDER BY name`)
}

type Operation struct {
	ID           int64  `json:"id"`
	PatientID    int64  `json:"patientId"`
	Patient      string `json:"patient"`
	MRN          string `json:"mrn"`
	Allergies    string `json:"allergies"`
	TheatreID    int64  `json:"theatreId"`
	Theatre      string `json:"theatre"`
	SurgeonID    int64  `json:"surgeonId"`
	Surgeon      string `json:"surgeon"`
	Procedure    string `json:"procedure"`
	StartsAt     int64  `json:"startsAt"`
	EndsAt       int64  `json:"endsAt"`
	State        string `json:"state"`
	StartedAt    int64  `json:"startedAt"`
	FinishedAt   int64  `json:"finishedAt"`
	CancelReason string `json:"cancelReason"`
}

func (s *Store) operations(ctx context.Context, where string, args ...any) ([]Operation, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Operation) error {
		err := r.Scan(&v.ID, &v.PatientID, &v.Patient, &v.Allergies, &v.TheatreID, &v.Theatre, &v.SurgeonID, &v.Surgeon, &v.Procedure,
			&v.StartsAt, &v.EndsAt, &v.State, &v.StartedAt, &v.FinishedAt, &v.CancelReason)
		v.MRN = MRN(v.PatientID)
		return err
	}, `SELECT o.id,o.patient_id,p.name,p.allergies,o.theatre_id,t.name,o.surgeon_id,s.name,r.name,o.starts_at,o.ends_at,o.state,
		COALESCE(o.started_at,0),COALESCE(o.finished_at,0),o.cancel_reason
		FROM operations o JOIN patients p ON p.id=o.patient_id JOIN theatres t ON t.id=o.theatre_id JOIN staff s ON s.id=o.surgeon_id JOIN procedures r ON r.id=o.procedure_id
		WHERE `+where, args...)
}

// Operations lists one day (YYYY-MM-DD, empty for today), plus anything still
// under way from an earlier day.
func (s *Store) Operations(ctx context.Context, day string) ([]Operation, error) {
	from, err := s.dayStart(day)
	if err != nil {
		return nil, err
	}
	return s.operations(ctx, `o.starts_at>=? AND o.starts_at<? OR o.state IN ('in_theatre','recovery') AND ? ORDER BY o.starts_at,o.theatre_id`,
		ms(from), ms(from.AddDate(0, 0, 1)), day == "" || day == s.today())
}

// dayStart is midnight at the start of a day; empty means today.
func (s *Store) dayStart(day string) (time.Time, error) {
	if day == "" {
		day = s.today()
	}
	t, err := time.ParseInLocation(time.DateOnly, day, s.now().Location())
	if err != nil {
		return t, fail(Invalid, "Choose a valid date")
	}
	return t, nil
}

type OperationInput struct {
	PatientID   int64 `json:"patientId"`
	TheatreID   int64 `json:"theatreId"`
	SurgeonID   int64 `json:"surgeonId"`
	ProcedureID int64 `json:"procedureId"`
	StartsAt    int64 `json:"startsAt"`
	Minutes     int   `json:"minutes"`
}

func (s *Store) ScheduleOperation(ctx context.Context, by Actor, in OperationInput) (int64, error) {
	now := s.now()
	start, length := time.UnixMilli(in.StartsAt), time.Duration(in.Minutes)*time.Minute
	if length < slotLength || length > maxOperation || length%slotLength != 0 || !start.Equal(start.Truncate(slotLength)) {
		return 0, fail(Invalid, "Operations start and end on a quarter of an hour, and last up to 12 hours")
	}
	if start.Before(now.Add(-slotLength)) || start.After(now.Add(bookAhead)) {
		return 0, fail(Invalid, "Choose a time in the next six months")
	}
	end := ms(start.Add(length))
	var id int64
	err := s.write(ctx, by, func(c *change) error {
		if err := c.needPatient(in.PatientID); err != nil {
			return err
		}
		if found, err := c.exists(`SELECT 1 FROM theatres t, procedures r, staff s WHERE t.id=? AND r.id=? AND s.id=? AND s.role='doctor' AND s.active=1`,
			in.TheatreID, in.ProcedureID, in.SurgeonID); err != nil {
			return err
		} else if !found {
			return fail(Invalid, "Choose a theatre, a procedure and a surgeon")
		}
		for _, clash := range []struct {
			column, msg string
			id          int64
		}{
			{"theatre_id", "The theatre is already booked at that time", in.TheatreID},
			{"surgeon_id", "The surgeon is already operating at that time", in.SurgeonID},
			{"patient_id", "This patient already has an operation at that time", in.PatientID},
		} {
			if taken, err := c.exists(`SELECT 1 FROM operations WHERE `+clash.column+`=? AND state IN ('scheduled','in_theatre') AND starts_at<? AND ends_at>?`, clash.id, end, in.StartsAt); err != nil {
				return err
			} else if taken {
				return fail(Conflict, "%s", clash.msg)
			}
		}
		if busy, err := c.exists(`SELECT 1 FROM appointments WHERE doctor_id=? AND state IN ('booked','arrived') AND starts_at<? AND starts_at>?`,
			in.SurgeonID, end, in.StartsAt-slotLength.Milliseconds()); err != nil {
			return err
		} else if busy {
			return fail(Conflict, "The surgeon has clinic appointments at that time")
		}
		var err error
		if id, err = c.insert(`INSERT INTO operations(patient_id,theatre_id,surgeon_id,procedure_id,starts_at,ends_at,created_at) VALUES(?,?,?,?,?,?,?)`,
			in.PatientID, in.TheatreID, in.SurgeonID, in.ProcedureID, in.StartsAt, end, ms(c.now)); err != nil {
			return err
		}
		c.touch(TopicTheatre, TopicChart)
		return c.audit("operation.schedule", "patient", in.PatientID, "")
	})
	return id, err
}

// Checklist is confirmed by the team before the operation starts.
type Checklist struct {
	Identity bool `json:"identity"`
	Site     bool `json:"site"`
	Consent  bool `json:"consent"`
}

func (s *Store) StartOperation(ctx context.Context, by Actor, id int64, checks Checklist) error {
	if !checks.Identity || !checks.Site || !checks.Consent {
		return fail(Invalid, "Confirm all three safety checks first")
	}
	return s.moveOperation(ctx, by, id, "start", func(c *change, o Operation) error {
		if o.State != "scheduled" {
			return fail(Conflict, "This operation has already started or was cancelled")
		}
		if o.StartsAt > ms(c.now.Add(earliestCut)) {
			return fail(Conflict, "This operation is not due yet")
		}
		if busy, err := c.exists(`SELECT 1 FROM operations WHERE theatre_id=? AND state='in_theatre'`, o.TheatreID); err != nil {
			return err
		} else if busy {
			return fail(Conflict, "The previous operation in this theatre has not finished")
		}
		if busy, err := c.exists(`SELECT 1 FROM operations WHERE patient_id=? AND state IN ('in_theatre','recovery')`, o.PatientID); err != nil {
			return err
		} else if busy {
			return fail(Conflict, "This patient is still in theatre or recovery")
		}
		return c.exec(`UPDATE operations SET state='in_theatre', started_at=? WHERE id=?`, ms(c.now), id)
	})
}

// FinishOperation moves the patient to recovery, frees the theatre and charges
// for the operation.
func (s *Store) FinishOperation(ctx context.Context, by Actor, id int64) error {
	return s.moveOperation(ctx, by, id, "finish", func(c *change, o Operation) error {
		if o.State != "in_theatre" {
			return fail(Conflict, "This operation is not under way")
		}
		if err := c.exec(`UPDATE operations SET state='recovery', finished_at=? WHERE id=?`, ms(c.now), id); err != nil {
			return err
		}
		var name string
		var price int64
		if err := c.get(nil, []any{&name, &price}, `SELECT r.name,r.price FROM operations o JOIN procedures r ON r.id=o.procedure_id WHERE o.id=?`, id); err != nil {
			return err
		}
		return c.charge(o.PatientID, "operation", name, 1, price, id)
	})
}

func (s *Store) LeaveRecovery(ctx context.Context, by Actor, id int64) error {
	return s.moveOperation(ctx, by, id, "recovered", func(c *change, o Operation) error {
		if o.State != "recovery" {
			return fail(Conflict, "This patient is not in recovery")
		}
		return c.exec(`UPDATE operations SET state='done' WHERE id=?`, id)
	})
}

func (s *Store) CancelOperation(ctx context.Context, by Actor, id int64, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" || len(reason) > 500 {
		return fail(Invalid, "Give a reason for cancelling")
	}
	return s.moveOperation(ctx, by, id, "cancel", func(c *change, o Operation) error {
		if o.State != "scheduled" {
			return fail(Conflict, "Only an operation that has not started can be cancelled")
		}
		return c.exec(`UPDATE operations SET state='cancelled', cancel_reason=? WHERE id=?`, reason, id)
	})
}

func (s *Store) moveOperation(ctx context.Context, by Actor, id int64, action string, fn func(*change, Operation) error) error {
	return s.write(ctx, by, func(c *change) error {
		o := Operation{ID: id}
		if err := c.get(fail(NotFound, "Operation not found"), []any{&o.PatientID, &o.TheatreID, &o.StartsAt, &o.State},
			`SELECT patient_id,theatre_id,starts_at,state FROM operations WHERE id=?`, id); err != nil {
			return err
		}
		if err := fn(c, o); err != nil {
			return err
		}
		c.touch(TopicTheatre, TopicChart)
		return c.audit("operation."+action, "patient", o.PatientID, "")
	})
}
