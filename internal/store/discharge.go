package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"hms/internal/billing"
)

type SummaryInput struct {
	Diagnosis    string `json:"diagnosis"`
	Treatment    string `json:"treatment"`
	Instructions string `json:"instructions"`
	FollowUpOn   string `json:"followUpOn"` // YYYY-MM-DD, or empty
}

// Discharge ends a stay. It cannot happen without a summary.
func (s *Store) Discharge(ctx context.Context, by Actor, admissionID int64, in SummaryInput) error {
	for _, f := range []*string{&in.Diagnosis, &in.Treatment, &in.Instructions} {
		*f = strings.TrimSpace(*f)
		if *f == "" || len(*f) > 10_000 {
			return fail(Invalid, "A discharge summary needs a diagnosis, the treatment given and instructions")
		}
	}
	if in.FollowUpOn != "" {
		if _, err := time.Parse(time.DateOnly, in.FollowUpOn); err != nil || in.FollowUpOn < s.today() {
			return fail(Invalid, "The follow-up date must be in the future")
		}
	}
	return s.onAdmission(ctx, by, admissionID, "discharge", func(c *change, a admission) error {
		if a.state != "active" {
			return fail(Conflict, "This patient is not on a ward")
		}
		if busy, err := c.exists(`SELECT 1 FROM operations WHERE patient_id=? AND state IN ('in_theatre','recovery')`, a.patient); err != nil {
			return err
		} else if busy {
			return fail(Conflict, "This patient is in theatre or recovery")
		}
		medicines, err := list(ctx, c, func(r *sql.Rows, v *string) error { return r.Scan(v) },
			`SELECT m.name||' '||m.strength||' '||m.form||', '||r.units_per_dose||' × '||r.times_per_day||' a day'||CASE r.instructions WHEN '' THEN '' ELSE '. '||r.instructions END
			 FROM prescriptions r JOIN medicines m ON m.id=r.medicine_id WHERE r.admission_id=? AND r.state='dispensed' ORDER BY m.name`, a.id)
		if err != nil {
			return err
		}
		if err := c.exec(`INSERT INTO discharge_summaries(admission_id,diagnosis,treatment,instructions,follow_up_on,medicines,written_by,written_at) VALUES(?,?,?,?,?,?,?,?)`,
			a.id, in.Diagnosis, in.Treatment, in.Instructions, in.FollowUpOn, strings.Join(medicines, "\n"), nullID(by.ID), ms(c.now)); err != nil {
			return err
		}
		if err := c.chargeWard(a, true); err != nil {
			return err
		}
		if err := c.setBed(a.bed, "occupied", "cleaning", fail(Conflict, "The current bed has changed")); err != nil {
			return err
		}
		if err := c.exec(`UPDATE alerts SET status='closed', closed_at=? WHERE admission_id=? AND status<>'closed'`, ms(c.now), a.id); err != nil {
			return err
		}
		if err := c.stopMedicines(`admission_id=?`, a.id); err != nil {
			return err
		}
		c.touch(TopicVitals, TopicAlerts)
		return c.exec(`UPDATE admissions SET state='discharged', discharged_at=? WHERE id=?`, ms(c.now), a.id)
	})
}

// chargeWard charges the nights spent on the ward the patient is leaving. A
// whole stay costs at least one night.
func (c *change) chargeWard(a admission, last bool) error {
	var since, rate int64
	var ward string
	if err := c.get(nil, []any{&since, &ward, &rate}, `SELECT a.ward_since,w.name,w.daily_rate FROM admissions a JOIN wards w ON w.id=a.ward_id WHERE a.id=?`, a.id); err != nil {
		return err
	}
	nights := billing.Nights(time.UnixMilli(since).In(c.now.Location()), c.now)
	if nights == 0 && last {
		if charged, err := c.exists(`SELECT 1 FROM charges WHERE category='ward' AND source_id=?`, a.id); err != nil {
			return err
		} else if !charged {
			nights = 1
		}
	}
	if nights == 0 {
		return nil
	}
	return c.charge(a.patient, "ward", ward+", per night", nights, rate, a.id)
}

// Stay is one finished or current admission in a patient's history.
type Stay struct {
	AdmissionID  int64  `json:"admissionId"`
	Ward         string `json:"ward"`
	Reason       string `json:"reason"`
	AdmittedAt   int64  `json:"admittedAt"`
	DischargedAt int64  `json:"dischargedAt"` // 0 while on the ward
	Diagnosis    string `json:"diagnosis"`    // empty if there is no summary
}

func (s *Store) stays(ctx context.Context, patientID int64) ([]Stay, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Stay) error {
		return r.Scan(&v.AdmissionID, &v.Ward, &v.Reason, &v.AdmittedAt, &v.DischargedAt, &v.Diagnosis)
	}, `SELECT a.id,w.name,a.reason,a.admitted_at,COALESCE(a.discharged_at,0),COALESCE(d.diagnosis,'')
		FROM admissions a JOIN wards w ON w.id=a.ward_id LEFT JOIN discharge_summaries d ON d.admission_id=a.id
		WHERE a.patient_id=? AND a.state IN ('active','discharged') ORDER BY a.id DESC`, patientID)
}

// Summary is the discharge document.
type Summary struct {
	SummaryInput
	PatientID    int64    `json:"patientId"`
	Patient      string   `json:"patient"`
	MRN          string   `json:"mrn"`
	DOB          string   `json:"dob"`
	Sex          string   `json:"sex"`
	Allergies    string   `json:"allergies"`
	Ward         string   `json:"ward"`
	Reason       string   `json:"reason"`
	AdmittedAt   int64    `json:"admittedAt"`
	DischargedAt int64    `json:"dischargedAt"`
	Doctor       string   `json:"doctor"`
	Medicines    []string `json:"medicines"`
	Operations   []string `json:"operations"`
}

func (s *Store) DischargeSummary(ctx context.Context, admissionID int64) (Summary, error) {
	found, err := list(ctx, s.db, func(r *sql.Rows, v *Summary) error {
		var medicines string
		err := r.Scan(&v.PatientID, &v.Patient, &v.DOB, &v.Sex, &v.Allergies, &v.Ward, &v.Reason, &v.AdmittedAt, &v.DischargedAt, &v.Doctor,
			&v.Diagnosis, &v.Treatment, &v.Instructions, &v.FollowUpOn, &medicines)
		v.MRN, v.Medicines = MRN(v.PatientID), []string{}
		if medicines != "" {
			v.Medicines = strings.Split(medicines, "\n")
		}
		return err
	}, `SELECT p.id,p.name,p.dob,p.sex,p.allergies,w.name,a.reason,a.admitted_at,a.discharged_at,COALESCE(s.name,''),d.diagnosis,d.treatment,d.instructions,d.follow_up_on,d.medicines
		FROM discharge_summaries d JOIN admissions a ON a.id=d.admission_id JOIN patients p ON p.id=a.patient_id JOIN wards w ON w.id=a.ward_id LEFT JOIN staff s ON s.id=d.written_by
		WHERE d.admission_id=?`, admissionID)
	if err != nil {
		return Summary{}, err
	}
	if len(found) == 0 {
		return Summary{}, fail(NotFound, "There is no discharge summary for this stay")
	}
	v := found[0]
	v.Operations, err = list(ctx, s.db, func(r *sql.Rows, name *string) error { return r.Scan(name) },
		`SELECT r.name FROM operations o JOIN procedures r ON r.id=o.procedure_id WHERE o.patient_id=? AND o.finished_at BETWEEN ? AND ? ORDER BY o.finished_at`,
		v.PatientID, v.AdmittedAt, v.DischargedAt)
	return v, err
}
