package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

const reservationLength = 30 * time.Minute

var errBedTaken = fail(Conflict, "This bed was just taken")

type Ward struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

func (s *Store) Wards(ctx context.Context) ([]Ward, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Ward) error { return r.Scan(&v.ID, &v.Name, &v.Code) },
		`SELECT id,name,code FROM wards ORDER BY id`)
}

func (s *Store) CreateWard(ctx context.Context, by Actor, name, code string) (int64, error) {
	name, code = strings.TrimSpace(name), strings.ToUpper(strings.TrimSpace(code))
	if name == "" || code == "" || len(name) > 100 || len(code) > 6 {
		return 0, fail(Invalid, "A ward needs a name and a code of up to 6 letters")
	}
	var id int64
	err := s.write(ctx, by, func(c *change) error {
		if dup, err := c.exists(`SELECT 1 FROM wards WHERE name=? OR code=?`, name, code); err != nil {
			return err
		} else if dup {
			return fail(Conflict, "A ward with that name or code already exists")
		}
		var err error
		if id, err = c.insert(`INSERT INTO wards(name,code) VALUES(?,?)`, name, code); err != nil {
			return err
		}
		c.touch(TopicBeds)
		return c.audit("ward.create", "ward", id, name)
	})
	return id, err
}

func (s *Store) AddBed(ctx context.Context, by Actor, wardID int64) (int64, error) {
	var id int64
	err := s.write(ctx, by, func(c *change) error {
		var code string
		var count int
		if err := c.get(fail(NotFound, "Ward not found"), []any{&code, &count},
			`SELECT w.code,(SELECT COUNT(*) FROM beds WHERE ward_id=w.id) FROM wards w WHERE w.id=?`, wardID); err != nil {
			return err
		}
		label := fmt.Sprintf("%s-%02d", code, count+1)
		var err error
		if id, err = c.insert(`INSERT INTO beds(ward_id,code) VALUES(?,?)`, wardID, label); err != nil {
			return err
		}
		c.touch(TopicBeds)
		return c.audit("bed.create", "bed", id, label)
	})
	return id, err
}

// SetBedService takes a free bed out of use, or puts it back.
func (s *Store) SetBedService(ctx context.Context, by Actor, bedID int64, inService bool) error {
	from, to := "free", "out_of_service"
	if inService {
		from, to = to, from
	}
	return s.moveBed(ctx, by, bedID, from, to, "Only a free bed can be taken out of service")
}

func (s *Store) MarkClean(ctx context.Context, by Actor, bedID int64) error {
	return s.moveBed(ctx, by, bedID, "cleaning", "free", "This bed is not waiting to be cleaned")
}

func (s *Store) moveBed(ctx context.Context, by Actor, bedID int64, from, to, refusal string) error {
	return s.write(ctx, by, func(c *change) error {
		if err := c.setBed(bedID, from, to, fail(Conflict, "%s", refusal)); err != nil {
			return err
		}
		return c.audit("bed."+to, "bed", bedID, "")
	})
}

func (c *change) setBed(id int64, from, to string, otherwise error) error {
	c.touch(TopicBeds)
	return c.expect(otherwise, `UPDATE beds SET state=? WHERE id=? AND state=?`, to, id, from)
}

type BedView struct {
	ID     int64  `json:"id"`
	Code   string `json:"code"`
	WardID int64  `json:"wardId"`
	State  string `json:"state"`
	// The rest is filled in only for clinical staff.
	AdmissionID   int64  `json:"admissionId,omitempty"`
	PatientID     int64  `json:"patientId,omitempty"`
	Patient       string `json:"patient,omitempty"`
	ReservedUntil int64  `json:"reservedUntil,omitempty"`
}

func (s *Store) Beds(ctx context.Context, withPatients bool) ([]BedView, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *BedView) error {
		if err := r.Scan(&v.ID, &v.Code, &v.WardID, &v.State, &v.AdmissionID, &v.PatientID, &v.Patient, &v.ReservedUntil); err != nil {
			return err
		}
		if !withPatients {
			*v = BedView{ID: v.ID, Code: v.Code, WardID: v.WardID, State: v.State}
		}
		return nil
	}, `SELECT b.id,b.code,b.ward_id,b.state,COALESCE(a.id,0),COALESCE(p.id,0),COALESCE(p.name,''),COALESCE(a.reserved_until,0)
		FROM beds b LEFT JOIN admissions a ON a.bed_id=b.id AND a.state IN ('reserved','active') LEFT JOIN patients p ON p.id=a.patient_id
		ORDER BY b.ward_id,b.id`)
}

type AdmissionView struct {
	ID            int64  `json:"id"`
	State         string `json:"state"`
	PatientID     int64  `json:"patientId"`
	Patient       string `json:"patient"`
	MRN           string `json:"mrn"`
	Allergies     string `json:"allergies"`
	WardID        int64  `json:"wardId"`
	Ward          string `json:"ward"`
	Bed           string `json:"bed"`
	Reason        string `json:"reason"`
	RequestedAt   int64  `json:"requestedAt"`
	ReservedUntil int64  `json:"reservedUntil"`
	AdmittedAt    int64  `json:"admittedAt"`
}

// Admissions lists everyone waiting for a bed or in one.
func (s *Store) Admissions(ctx context.Context) ([]AdmissionView, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *AdmissionView) error {
		err := r.Scan(&v.ID, &v.State, &v.PatientID, &v.Patient, &v.Allergies, &v.WardID, &v.Ward, &v.Bed, &v.Reason, &v.RequestedAt, &v.ReservedUntil, &v.AdmittedAt)
		v.MRN = MRN(v.PatientID)
		return err
	}, `SELECT a.id,a.state,a.patient_id,p.name,p.allergies,a.ward_id,w.name,COALESCE(b.code,''),a.reason,a.requested_at,COALESCE(a.reserved_until,0),COALESCE(a.admitted_at,0)
		FROM admissions a JOIN patients p ON p.id=a.patient_id JOIN wards w ON w.id=a.ward_id LEFT JOIN beds b ON b.id=a.bed_id
		WHERE a.state IN ('requested','reserved','active') ORDER BY a.id`)
}

func (s *Store) RequestAdmission(ctx context.Context, by Actor, patientID, wardID int64, reason string) (int64, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || len(reason) > 500 {
		return 0, fail(Invalid, "Give a reason for admission")
	}
	var id int64
	err := s.write(ctx, by, func(c *change) error {
		if err := c.needPatient(patientID); err != nil {
			return err
		}
		if wardID == 0 {
			return fail(Invalid, "Choose a ward")
		}
		if err := c.checkWard(wardID); err != nil {
			return err
		}
		if dup, err := c.exists(`SELECT 1 FROM admissions WHERE patient_id=? AND state IN ('requested','reserved','active')`, patientID); err != nil {
			return err
		} else if dup {
			return fail(Conflict, "This patient is already admitted or waiting for a bed")
		}
		var err error
		if id, err = c.insert(`INSERT INTO admissions(patient_id,ward_id,state,reason,requested_by,requested_at) VALUES(?,?,'requested',?,?,?)`,
			patientID, wardID, reason, nullID(by.ID), ms(c.now)); err != nil {
			return err
		}
		c.touch(TopicBeds, TopicEmergency)
		return c.audit("admission.request", "patient", patientID, "")
	})
	return id, err
}

type admission struct {
	id, patient, bed, reservedUntil int64
	state                           string
}

func (c *change) admission(id int64) (admission, error) {
	a := admission{id: id}
	err := c.get(fail(NotFound, "Admission not found"), []any{&a.patient, &a.bed, &a.reservedUntil, &a.state},
		`SELECT patient_id,COALESCE(bed_id,0),COALESCE(reserved_until,0),state FROM admissions WHERE id=?`, id)
	return a, err
}

func (s *Store) onAdmission(ctx context.Context, by Actor, id int64, action string, fn func(*change, admission) error) error {
	return s.write(ctx, by, func(c *change) error {
		a, err := c.admission(id)
		if err != nil {
			return err
		}
		if err := fn(c, a); err != nil {
			return err
		}
		c.touch(TopicBeds)
		return c.audit("admission."+action, "patient", a.patient, "")
	})
}

// ReserveBed holds a free bed for a patient. The bed decides the ward.
func (s *Store) ReserveBed(ctx context.Context, by Actor, admissionID, bedID int64) error {
	return s.onAdmission(ctx, by, admissionID, "reserve", func(c *change, a admission) error {
		if a.state != "requested" {
			return fail(Conflict, "This patient is not waiting for a bed")
		}
		if err := c.setBed(bedID, "free", "reserved", errBedTaken); err != nil {
			return err
		}
		return c.exec(`UPDATE admissions SET state='reserved', bed_id=?1, reserved_until=?2, ward_id=(SELECT ward_id FROM beds WHERE id=?1) WHERE id=?3`,
			bedID, ms(c.now.Add(reservationLength)), a.id)
	})
}

func (s *Store) ConfirmArrival(ctx context.Context, by Actor, admissionID int64) error {
	return s.onAdmission(ctx, by, admissionID, "arrive", func(c *change, a admission) error {
		if a.state != "reserved" || a.reservedUntil <= ms(c.now) {
			return fail(Conflict, "The reservation has expired. Assign a bed again.")
		}
		if err := c.setBed(a.bed, "reserved", "occupied", errBedTaken); err != nil {
			return err
		}
		if err := c.exec(`UPDATE admissions SET state='active', reserved_until=NULL, admitted_at=? WHERE id=?`, ms(c.now), a.id); err != nil {
			return err
		}
		c.touch(TopicEmergency, TopicVitals)
		return c.exec(`UPDATE emergency SET state='admitted', closed_at=? WHERE patient_id=? AND state='waiting'`, ms(c.now), a.patient)
	})
}

func (s *Store) Transfer(ctx context.Context, by Actor, admissionID, bedID int64) error {
	return s.onAdmission(ctx, by, admissionID, "transfer", func(c *change, a admission) error {
		if a.state != "active" {
			return fail(Conflict, "This patient is not on a ward")
		}
		if err := c.setBed(bedID, "free", "occupied", errBedTaken); err != nil {
			return err
		}
		if err := c.setBed(a.bed, "occupied", "cleaning", fail(Conflict, "The current bed has changed")); err != nil {
			return err
		}
		c.touch(TopicVitals, TopicAlerts)
		return c.exec(`UPDATE admissions SET bed_id=?1, ward_id=(SELECT ward_id FROM beds WHERE id=?1) WHERE id=?2`, bedID, a.id)
	})
}

func (s *Store) Discharge(ctx context.Context, by Actor, admissionID int64) error {
	return s.onAdmission(ctx, by, admissionID, "discharge", func(c *change, a admission) error {
		if a.state != "active" {
			return fail(Conflict, "This patient is not on a ward")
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

// CancelAdmission withdraws a request and frees any reserved bed.
func (s *Store) CancelAdmission(ctx context.Context, by Actor, admissionID int64) error {
	return s.onAdmission(ctx, by, admissionID, "cancel", func(c *change, a admission) error {
		switch a.state {
		case "reserved":
			if err := c.setBed(a.bed, "reserved", "free", errBedTaken); err != nil {
				return err
			}
		case "requested":
		default:
			return fail(Conflict, "Only a pending admission can be cancelled")
		}
		c.touch(TopicEmergency)
		return c.exec(`UPDATE admissions SET state='cancelled', reserved_until=NULL WHERE id=?`, a.id)
	})
}

// expireReservations returns unused beds to the ward and patients to the
// waiting list.
func (s *Store) expireReservations(ctx context.Context) error {
	const due = `SELECT 1 FROM admissions WHERE state='reserved' AND reserved_until<=?`
	var found bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(`+due+`)`, ms(s.now())).Scan(&found); err != nil || !found {
		return err
	}
	return s.write(ctx, System, func(c *change) error {
		expired, err := list(ctx, c, func(r *sql.Rows, a *admission) error { return r.Scan(&a.id, &a.patient, &a.bed) },
			`SELECT id,patient_id,bed_id FROM admissions WHERE state='reserved' AND reserved_until<=?`, ms(c.now))
		if err != nil {
			return err
		}
		for _, a := range expired {
			if err := c.setBed(a.bed, "reserved", "free", errBedTaken); err != nil {
				return err
			}
			if err := c.exec(`UPDATE admissions SET state='requested', bed_id=NULL, reserved_until=NULL WHERE id=?`, a.id); err != nil {
				return err
			}
			if err := c.audit("admission.reservation_expired", "patient", a.patient, ""); err != nil {
				return err
			}
		}
		c.touch(TopicEmergency)
		return nil
	})
}
