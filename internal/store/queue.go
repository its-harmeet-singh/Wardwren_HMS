package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"hms/internal/queue"
)

type Department struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

func (s *Store) Departments(ctx context.Context) ([]Department, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Department) error { return r.Scan(&v.ID, &v.Name, &v.Code) },
		`SELECT id,name,code FROM departments ORDER BY id`)
}

type Token struct {
	ID           int64  `json:"id"`
	Number       int    `json:"number"`
	Label        string `json:"label"`
	DepartmentID int64  `json:"departmentId"`
	State        string `json:"state"`
	PatientID    int64  `json:"patientId"`
	Patient      string `json:"patient"`
	MRN          string `json:"mrn"`
	DoctorID     int64  `json:"doctorId"`
	Doctor       string `json:"doctor"`
	BookedWith   string `json:"bookedWith"` // set for appointments: only this doctor can call the patient
	IssuedAt     int64  `json:"issuedAt"`
}

func tokenLabel(code string, number int) string { return fmt.Sprintf("%s-%03d", code, number) }

func (s *Store) today() string { return s.now().Format(time.DateOnly) }

func (s *Store) IssueToken(ctx context.Context, by Actor, patientID, departmentID int64) (Token, error) {
	var t Token
	err := s.write(ctx, by, func(c *change) (err error) {
		t, err = c.issueToken(patientID, departmentID, 0, 0)
		return err
	})
	return t, err
}

// issueToken adds a patient to today's queue. For an appointment, doctorID is
// the only doctor who can call them.
func (c *change) issueToken(patientID, departmentID, appointmentID, doctorID int64) (Token, error) {
	var t Token
	err := func() error {
		day := c.now.Format(time.DateOnly)
		var code string
		if err := c.get(fail(Invalid, "Choose a department"), []any{&code}, `SELECT code FROM departments WHERE id=?`, departmentID); err != nil {
			return err
		}
		if err := c.needPatient(patientID); err != nil {
			return err
		}
		if dup, err := c.exists(`SELECT 1 FROM tokens WHERE patient_id=? AND department_id=? AND day=? AND state IN ('waiting','called','in_consultation')`, patientID, departmentID, day); err != nil {
			return err
		} else if dup {
			return fail(Conflict, "This patient is already in that queue")
		}
		if err := c.QueryRowContext(c.ctx, `SELECT COALESCE(MAX(number),0)+1 FROM tokens WHERE department_id=? AND day=?`, departmentID, day).Scan(&t.Number); err != nil {
			return err
		}
		id, err := c.insert(`INSERT INTO tokens(department_id,patient_id,number,day,issued_at,appointment_id,for_doctor_id) VALUES(?,?,?,?,?,?,?)`,
			departmentID, patientID, t.Number, day, ms(c.now), nullID(appointmentID), nullID(doctorID))
		if err != nil {
			return err
		}
		t.ID, t.Label, t.State, t.DepartmentID, t.PatientID, t.IssuedAt = id, tokenLabel(code, t.Number), "waiting", departmentID, patientID, ms(c.now)
		c.touch(TopicQueue)
		return c.audit("token.issue", "patient", patientID, t.Label)
	}()
	return t, err
}

func (c *change) needPatient(id int64) error {
	if found, err := c.exists(`SELECT 1 FROM patients WHERE id=?`, id); err != nil {
		return err
	} else if !found {
		return fail(NotFound, "Patient not found")
	}
	return nil
}

// Tokens lists today's queue: people being seen first, then those waiting.
func (s *Store) Tokens(ctx context.Context) ([]Token, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Token) error {
		var code string
		err := r.Scan(&v.ID, &v.Number, &code, &v.DepartmentID, &v.State, &v.PatientID, &v.Patient, &v.DoctorID, &v.Doctor, &v.IssuedAt, &v.BookedWith)
		v.Label, v.MRN = tokenLabel(code, v.Number), MRN(v.PatientID)
		return err
	}, `SELECT t.id,t.number,d.code,t.department_id,t.state,t.patient_id,p.name,COALESCE(t.doctor_id,0),COALESCE(s.name,''),t.issued_at,COALESCE(f.name,'')
		FROM tokens t JOIN departments d ON d.id=t.department_id JOIN patients p ON p.id=t.patient_id LEFT JOIN staff s ON s.id=t.doctor_id
		LEFT JOIN staff f ON f.id=t.for_doctor_id
		WHERE t.day=? AND t.state IN ('waiting','called','in_consultation') ORDER BY t.state='waiting', t.number`, s.today())
}

// CallNext gives the longest-waiting patient to this doctor.
func (s *Store) CallNext(ctx context.Context, by Actor, departmentID int64) (int64, error) {
	var id int64
	err := s.write(ctx, by, func(c *change) error {
		day := c.now.Format(time.DateOnly)
		if busy, err := c.exists(`SELECT 1 FROM tokens WHERE doctor_id=? AND day=? AND state IN ('called','in_consultation')`, by.ID, day); err != nil {
			return err
		} else if busy {
			return fail(Conflict, "Finish with your current patient first")
		}
		var patient int64
		if err := c.get(fail(Conflict, "Nobody is waiting for you"), []any{&id, &patient}, `UPDATE tokens SET state='called', doctor_id=?, called_at=?
			WHERE id=(SELECT id FROM tokens WHERE department_id=? AND day=? AND state='waiting' AND COALESCE(for_doctor_id,?)=? ORDER BY number LIMIT 1) RETURNING id, patient_id`,
			by.ID, ms(c.now), departmentID, day, by.ID, by.ID); err != nil {
			return err
		}
		c.touch(TopicQueue)
		return c.audit("token.call", "patient", patient, "")
	})
	return id, err
}

// MoveToken takes a called patient into consultation, or finishes the visit.
func (s *Store) MoveToken(ctx context.Context, by Actor, id int64, to string) error {
	from := map[string]string{"in_consultation": "called", "no_show": "called", "done": "in_consultation"}[to]
	if from == "" {
		return fail(Invalid, "Unknown queue step")
	}
	return s.write(ctx, by, func(c *change) error {
		var closed any
		if to != "in_consultation" {
			closed = ms(c.now)
		}
		var patient, appointment int64
		if err := c.get(fail(Conflict, "That patient is not with you, or the queue has moved on"), []any{&patient, &appointment},
			`UPDATE tokens SET state=?, closed_at=? WHERE id=? AND doctor_id=? AND state=? RETURNING patient_id, COALESCE(appointment_id,0)`, to, closed, id, by.ID, from); err != nil {
			return err
		}
		if outcome := map[string]string{"done": "completed", "no_show": "missed"}[to]; outcome != "" && appointment != 0 {
			if err := c.exec(`UPDATE appointments SET state=? WHERE id=?`, outcome, appointment); err != nil {
				return err
			}
			c.touch(TopicVisits)
		}
		if to == "done" {
			if err := c.chargeFee(patient, "consultation", id); err != nil {
				return err
			}
		}
		c.touch(TopicQueue)
		return c.audit("token."+to, "patient", patient, "")
	})
}

// DisplayRow is what the public waiting-room screen shows: never a name.
type DisplayRow struct {
	Department string   `json:"department"`
	Serving    []string `json:"serving"`
	Waiting    int      `json:"waiting"`
}

func (s *Store) Display(ctx context.Context) ([]DisplayRow, error) {
	deps, err := s.Departments(ctx)
	if err != nil {
		return nil, err
	}
	tokens, err := s.Tokens(ctx)
	if err != nil {
		return nil, err
	}
	out := []DisplayRow{}
	for _, d := range deps {
		row := DisplayRow{Department: d.Name, Serving: []string{}}
		for _, t := range tokens {
			if t.DepartmentID != d.ID {
				continue
			}
			if t.State == "waiting" {
				row.Waiting++
			} else {
				row.Serving = append(row.Serving, t.Label)
			}
		}
		out = append(out, row)
	}
	return out, nil
}

type EmergencyView struct {
	ID        int64  `json:"id"`
	PatientID int64  `json:"patientId"`
	Patient   string `json:"patient"`
	MRN       string `json:"mrn"`
	Allergies string `json:"allergies"`
	Complaint string `json:"complaint"`
	Level     int    `json:"level"` // 0 is awaiting triage
	ArrivedAt int64  `json:"arrivedAt"`
	// DueAt is when the target wait runs out, or 0 before triage.
	DueAt     int64  `json:"dueAt"`
	Admission string `json:"admission"` // state of any admission in progress
}

func (s *Store) EmergencyArrive(ctx context.Context, by Actor, patientID int64, complaint string) (int64, error) {
	complaint = strings.TrimSpace(complaint)
	if complaint == "" || len(complaint) > 500 {
		return 0, fail(Invalid, "Describe the main problem")
	}
	var id int64
	err := s.write(ctx, by, func(c *change) error {
		if err := c.needPatient(patientID); err != nil {
			return err
		}
		if here, err := c.exists(`SELECT 1 FROM emergency WHERE patient_id=? AND state='waiting'
			UNION SELECT 1 FROM admissions WHERE patient_id=? AND state='active'`, patientID, patientID); err != nil {
			return err
		} else if here {
			return fail(Conflict, "This patient is already in emergency or on a ward")
		}
		var err error
		if id, err = c.insert(`INSERT INTO emergency(patient_id,complaint,arrived_at) VALUES(?,?,?)`, patientID, complaint, ms(c.now)); err != nil {
			return err
		}
		c.touch(TopicEmergency)
		return c.audit("emergency.arrive", "patient", patientID, "")
	})
	return id, err
}

func (s *Store) Triage(ctx context.Context, by Actor, id int64, level int) error {
	if _, valid := queue.TargetWait(level); !valid {
		return fail(Invalid, "Triage level must be 1 to 5")
	}
	return s.write(ctx, by, func(c *change) error {
		var patient int64
		if err := c.get(fail(Conflict, "This patient has left the queue"), []any{&patient},
			`UPDATE emergency SET level=?, triaged_at=? WHERE id=? AND state='waiting' RETURNING patient_id`, level, ms(c.now), id); err != nil {
			return err
		}
		c.touch(TopicEmergency)
		return c.audit("emergency.triage", "patient", patient, fmt.Sprintf("level %d", level))
	})
}

func (s *Store) CloseEmergency(ctx context.Context, by Actor, id int64, outcome string) error {
	if outcome != "treated" && outcome != "left" {
		return fail(Invalid, "Unknown outcome")
	}
	return s.write(ctx, by, func(c *change) error {
		var patient int64
		if err := c.get(fail(Conflict, "This patient has left the queue"), []any{&patient},
			`UPDATE emergency SET state=?, closed_at=? WHERE id=? AND state='waiting' RETURNING patient_id`, outcome, ms(c.now), id); err != nil {
			return err
		}
		if pending, err := c.exists(`SELECT 1 FROM admissions WHERE patient_id=? AND state IN ('requested','reserved')`, patient); err != nil {
			return err
		} else if pending {
			return fail(Conflict, "Cancel this patient's admission request first")
		}
		if outcome == "treated" {
			if err := c.chargeFee(patient, "emergency", id); err != nil {
				return err
			}
		}
		c.touch(TopicEmergency)
		return c.audit("emergency."+outcome, "patient", patient, "")
	})
}

func (s *Store) Emergency(ctx context.Context) ([]EmergencyView, error) {
	out, err := list(ctx, s.db, func(r *sql.Rows, v *EmergencyView) error {
		err := r.Scan(&v.ID, &v.PatientID, &v.Patient, &v.Allergies, &v.Complaint, &v.Level, &v.ArrivedAt, &v.Admission)
		v.MRN = MRN(v.PatientID)
		if wait, triaged := queue.TargetWait(v.Level); triaged {
			v.DueAt = v.ArrivedAt + wait.Milliseconds()
		}
		return err
	}, `SELECT e.id,e.patient_id,p.name,p.allergies,e.complaint,COALESCE(e.level,0),e.arrived_at,COALESCE(a.state,'')
		FROM emergency e JOIN patients p ON p.id=e.patient_id
		LEFT JOIN admissions a ON a.patient_id=e.patient_id AND a.state IN ('requested','reserved')
		WHERE e.state='waiting'`)
	entry := func(v EmergencyView) queue.Entry {
		return queue.Entry{ID: v.ID, Level: v.Level, Arrived: time.UnixMilli(v.ArrivedAt)}
	}
	slices.SortFunc(out, func(a, b EmergencyView) int { return queue.Compare(entry(a), entry(b)) })
	return out, err
}
