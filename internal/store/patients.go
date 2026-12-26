package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	mrnPrefix = "HMS-"
	// Live screens reload often, so one person viewing one record is logged at
	// most once in this period.
	viewPeriod = 10 * time.Minute
)

func MRN(id int64) string { return fmt.Sprintf("%s%06d", mrnPrefix, id) }

type PatientInput struct {
	Name             string `json:"name"`
	DOB              string `json:"dob"`
	Sex              string `json:"sex"`
	Phone            string `json:"phone"`
	Address          string `json:"address"`
	BloodGroup       string `json:"bloodGroup"`
	Allergies        string `json:"allergies"`
	EmergencyContact string `json:"emergencyContact"`
	Provisional      bool   `json:"provisional"` // identity not yet known
}

type Patient struct {
	ID  int64  `json:"id"`
	MRN string `json:"mrn"`
	PatientInput
	CreatedAt int64 `json:"createdAt"`
	// Where the patient is now, if admitted.
	AdmissionID    int64  `json:"admissionId"`
	AdmissionState string `json:"admissionState"`
	Ward           string `json:"ward"`
	Bed            string `json:"bed"`
}

const patientQuery = `SELECT p.id,p.name,p.dob,p.sex,p.phone,p.address,p.blood_group,p.allergies,p.emergency_contact,p.provisional,p.created_at,
	COALESCE(a.id,0),COALESCE(a.state,''),COALESCE(w.name,''),COALESCE(b.code,'')
	FROM patients p
	LEFT JOIN admissions a ON a.patient_id=p.id AND a.state IN ('requested','reserved','active')
	LEFT JOIN wards w ON w.id=a.ward_id LEFT JOIN beds b ON b.id=a.bed_id `

func (p *Patient) fields() []any {
	return []any{&p.ID, &p.Name, &p.DOB, &p.Sex, &p.Phone, &p.Address, &p.BloodGroup, &p.Allergies, &p.EmergencyContact,
		&p.Provisional, &p.CreatedAt, &p.AdmissionID, &p.AdmissionState, &p.Ward, &p.Bed}
}

func (in *PatientInput) check(today string) error {
	for _, f := range []*string{&in.Name, &in.DOB, &in.Phone, &in.Address, &in.BloodGroup, &in.Allergies, &in.EmergencyContact} {
		*f = strings.TrimSpace(*f)
		if len(*f) > 500 {
			return fail(Invalid, "One of the fields is too long")
		}
	}
	if in.Name == "" {
		return fail(Invalid, "Name is required")
	}
	if !slices.Contains([]string{"female", "male", "other", "unknown"}, in.Sex) {
		return fail(Invalid, "Choose the patient's sex")
	}
	if !slices.Contains([]string{"", "A+", "A-", "B+", "B-", "AB+", "AB-", "O+", "O-"}, in.BloodGroup) {
		return fail(Invalid, "Choose a valid blood group")
	}
	if in.DOB != "" {
		if _, err := time.Parse(time.DateOnly, in.DOB); err != nil || in.DOB > today || in.DOB < "1900-01-01" {
			return fail(Invalid, "Date of birth is not valid")
		}
	}
	return nil
}

func (s *Store) CreatePatient(ctx context.Context, by Actor, in PatientInput) (int64, error) {
	if err := in.check(s.now().Format(time.DateOnly)); err != nil {
		return 0, err
	}
	var id int64
	err := s.write(ctx, by, func(c *change) (err error) {
		id, err = c.insert(`INSERT INTO patients(name,dob,sex,phone,address,blood_group,allergies,emergency_contact,provisional,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			in.Name, in.DOB, in.Sex, in.Phone, in.Address, in.BloodGroup, in.Allergies, in.EmergencyContact, in.Provisional, ms(c.now))
		if err != nil {
			return err
		}
		c.touch(TopicPatients)
		return c.audit("patient.create", "patient", id, "")
	})
	return id, err
}

func (s *Store) UpdatePatient(ctx context.Context, by Actor, id int64, in PatientInput) error {
	if err := in.check(s.now().Format(time.DateOnly)); err != nil {
		return err
	}
	return s.write(ctx, by, func(c *change) error {
		if err := c.expect(fail(NotFound, "Patient not found"),
			`UPDATE patients SET name=?,dob=?,sex=?,phone=?,address=?,blood_group=?,allergies=?,emergency_contact=?,provisional=? WHERE id=?`,
			in.Name, in.DOB, in.Sex, in.Phone, in.Address, in.BloodGroup, in.Allergies, in.EmergencyContact, in.Provisional, id); err != nil {
			return err
		}
		c.touch(TopicPatients, TopicQueue, TopicEmergency, TopicBeds)
		return c.audit("patient.update", "patient", id, "")
	})
}

func (s *Store) Patient(ctx context.Context, id int64) (Patient, error) {
	var p Patient
	err := s.db.QueryRowContext(ctx, patientQuery+`WHERE p.id=?`, id).Scan(p.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return p, fail(NotFound, "Patient not found")
	}
	p.MRN = MRN(p.ID)
	return p, err
}

// SearchPatients matches hospital ID, name or phone. An empty query returns
// the most recently registered patients.
func (s *Store) SearchPatients(ctx context.Context, q string) ([]Patient, error) {
	q = strings.TrimSpace(q)
	id, _ := strconv.ParseInt(strings.TrimPrefix(strings.ToUpper(q), mrnPrefix), 10, 64)
	like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
	return list(ctx, s.db, scanPatient, patientQuery+`WHERE p.id=? OR p.name LIKE ? ESCAPE '\' OR p.phone LIKE ? ESCAPE '\'
		ORDER BY p.id DESC LIMIT 50`, id, like, like)
}

// SimilarPatients finds likely duplicates of someone about to be registered.
func (s *Store) SimilarPatients(ctx context.Context, name, dob string) ([]Patient, error) {
	if dob == "" {
		return []Patient{}, nil
	}
	return list(ctx, s.db, scanPatient, patientQuery+`WHERE p.name=? COLLATE NOCASE AND p.dob=? LIMIT 5`, strings.TrimSpace(name), dob)
}

func scanPatient(r *sql.Rows, p *Patient) error {
	err := r.Scan(p.fields()...)
	p.MRN = MRN(p.ID)
	return err
}

// LogPatientView records that a patient's record was opened.
func (s *Store) LogPatientView(ctx context.Context, by Actor, id int64) error {
	const recent = `SELECT 1 FROM audit WHERE action='patient.view' AND entity_id=? AND actor_id=? AND at>?`
	since := ms(s.now().Add(-viewPeriod))
	var seen bool // check without a write lock first: screens reload often
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(`+recent+`)`, id, by.ID, since).Scan(&seen); err != nil || seen {
		return err
	}
	return s.write(ctx, by, func(c *change) error {
		if seen, err := c.exists(recent, id, by.ID, since); err != nil || seen {
			return err
		}
		return c.audit("patient.view", "patient", id, "")
	})
}
