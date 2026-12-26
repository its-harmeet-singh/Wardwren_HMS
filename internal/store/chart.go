package store

import (
	"context"
	"database/sql"
	"strings"
)

type NoteInput struct {
	Complaint string `json:"complaint"`
	Findings  string `json:"findings"`
	Diagnosis string `json:"diagnosis"`
	Plan      string `json:"plan"`
}

type Note struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Author    string `json:"author"`
	WrittenAt int64  `json:"writtenAt"`
	NoteInput
}

// Chart is a patient's clinical record.
type Chart struct {
	Notes         []Note         `json:"notes"`
	Prescriptions []Prescription `json:"prescriptions"`
	Lab           []LabOrder     `json:"lab"`
	Stays         []Stay         `json:"stays"`
	Operations    []Operation    `json:"operations"`
}

func (s *Store) Chart(ctx context.Context, patientID int64) (Chart, error) {
	var c Chart
	var err error
	if c.Notes, err = list(ctx, s.db, func(r *sql.Rows, v *Note) error {
		return r.Scan(&v.ID, &v.Kind, &v.Author, &v.WrittenAt, &v.Complaint, &v.Findings, &v.Diagnosis, &v.Plan)
	}, `SELECT n.id,n.kind,s.name,n.written_at,n.complaint,n.findings,n.diagnosis,n.plan
		FROM notes n JOIN staff s ON s.id=n.author_id WHERE n.patient_id=? ORDER BY n.id DESC LIMIT 200`, patientID); err != nil {
		return c, err
	}
	if c.Prescriptions, err = s.prescriptions(ctx, `r.patient_id=? ORDER BY r.id DESC LIMIT 200`, patientID); err != nil {
		return c, err
	}
	if c.Lab, err = s.labOrders(ctx, `o.patient_id=? AND o.state<>'cancelled' ORDER BY o.id DESC LIMIT 200`, patientID); err != nil {
		return c, err
	}
	if c.Stays, err = s.stays(ctx, patientID); err != nil {
		return c, err
	}
	c.Operations, err = s.operations(ctx, `o.patient_id=? ORDER BY o.starts_at DESC`, patientID)
	return c, err
}

// AddNote saves a note for good. kind is "consultation" or "nursing".
func (s *Store) AddNote(ctx context.Context, by Actor, patientID int64, kind string, in NoteInput) (int64, error) {
	for _, f := range []*string{&in.Complaint, &in.Findings, &in.Diagnosis, &in.Plan} {
		*f = strings.TrimSpace(*f)
		if len(*f) > 10_000 {
			return 0, fail(Invalid, "The note is too long")
		}
	}
	if kind == "nursing" {
		in = NoteInput{Findings: in.Findings}
	}
	if in.Findings == "" || kind == "consultation" && (in.Complaint == "" || in.Diagnosis == "") {
		return 0, fail(Invalid, "Fill in every required part of the note")
	}
	var id int64
	err := s.write(ctx, by, func(c *change) error {
		if err := c.needPatient(patientID); err != nil {
			return err
		}
		var err error
		if id, err = c.insert(`INSERT INTO notes(patient_id,author_id,kind,complaint,findings,diagnosis,plan,written_at) VALUES(?,?,?,?,?,?,?,?)`,
			patientID, by.ID, kind, in.Complaint, in.Findings, in.Diagnosis, in.Plan, ms(c.now)); err != nil {
			return err
		}
		c.touch(TopicChart)
		return c.audit("note."+kind, "patient", patientID, "")
	})
	return id, err
}
