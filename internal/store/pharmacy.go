package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"hms/internal/medication"
)

type MedicineInput struct {
	Name         string `json:"name"`
	Strength     string `json:"strength"`
	Form         string `json:"form"`
	Allergens    string `json:"allergens"` // comma-separated groups, such as "penicillin"
	ReorderLevel int    `json:"reorderLevel"`
}

type Batch struct {
	ID        int64  `json:"id"`
	Number    string `json:"number"`
	ExpiresOn string `json:"expiresOn"`
	Quantity  int    `json:"quantity"`
	Expired   bool   `json:"expired"`
}

type Medicine struct {
	ID int64 `json:"id"`
	MedicineInput
	Stock   int     `json:"stock"` // usable units
	Batches []Batch `json:"batches"`
}

func (s *Store) Medicines(ctx context.Context) ([]Medicine, error) {
	all, err := list(ctx, s.db, func(r *sql.Rows, v *Medicine) error {
		v.Batches = []Batch{}
		return r.Scan(&v.ID, &v.Name, &v.Strength, &v.Form, &v.Allergens, &v.ReorderLevel)
	}, `SELECT id,name,strength,form,allergens,reorder_level FROM medicines ORDER BY name,strength`)
	if err != nil {
		return nil, err
	}
	type row struct {
		medicine int64
		Batch
	}
	batches, err := list(ctx, s.db, func(r *sql.Rows, v *row) error {
		return r.Scan(&v.medicine, &v.ID, &v.Number, &v.ExpiresOn, &v.Quantity, &v.Expired)
	}, `SELECT medicine_id,id,number,expires_on,quantity,expires_on<? FROM batches WHERE quantity>0 ORDER BY expires_on,id`, s.today())
	if err != nil {
		return nil, err
	}
	at := map[int64]int{}
	for i, m := range all {
		at[m.ID] = i
	}
	for _, b := range batches {
		m := &all[at[b.medicine]]
		m.Batches = append(m.Batches, b.Batch)
		if !b.Expired {
			m.Stock += b.Quantity
		}
	}
	return all, nil
}

func (s *Store) AddMedicine(ctx context.Context, by Actor, in MedicineInput) (int64, error) {
	for _, f := range []*string{&in.Name, &in.Strength, &in.Form, &in.Allergens} {
		*f = strings.TrimSpace(*f)
		if len(*f) > 200 {
			return 0, fail(Invalid, "One of the fields is too long")
		}
	}
	if in.Name == "" || in.Strength == "" || in.Form == "" || in.ReorderLevel < 0 || in.ReorderLevel > 1_000_000 {
		return 0, fail(Invalid, "Name, strength, form and a reorder level are required")
	}
	var id int64
	err := s.write(ctx, by, func(c *change) error {
		if dup, err := c.exists(`SELECT 1 FROM medicines WHERE name=? AND strength=? AND form=?`, in.Name, in.Strength, in.Form); err != nil {
			return err
		} else if dup {
			return fail(Conflict, "That medicine is already listed")
		}
		var err error
		if id, err = c.insert(`INSERT INTO medicines(name,strength,form,allergens,reorder_level) VALUES(?,?,?,?,?)`, in.Name, in.Strength, in.Form, in.Allergens, in.ReorderLevel); err != nil {
			return err
		}
		c.touch(TopicPharmacy)
		return c.audit("medicine.create", "medicine", id, in.Name+" "+in.Strength)
	})
	return id, err
}

type BatchInput struct {
	Number    string `json:"number"`
	ExpiresOn string `json:"expiresOn"`
	Quantity  int    `json:"quantity"`
}

func (s *Store) ReceiveBatch(ctx context.Context, by Actor, medicineID int64, in BatchInput) (int64, error) {
	in.Number = strings.TrimSpace(in.Number)
	if in.Number == "" || len(in.Number) > 50 || in.Quantity < 1 || in.Quantity > 1_000_000 {
		return 0, fail(Invalid, "A batch number and a quantity are required")
	}
	if _, err := time.Parse(time.DateOnly, in.ExpiresOn); err != nil || in.ExpiresOn < s.today() {
		return 0, fail(Invalid, "The expiry date must be in the future")
	}
	var id int64
	err := s.write(ctx, by, func(c *change) error {
		if found, err := c.exists(`SELECT 1 FROM medicines WHERE id=?`, medicineID); err != nil {
			return err
		} else if !found {
			return fail(NotFound, "Medicine not found")
		}
		if dup, err := c.exists(`SELECT 1 FROM batches WHERE medicine_id=? AND number=?`, medicineID, in.Number); err != nil {
			return err
		} else if dup {
			return fail(Conflict, "That batch has already been received")
		}
		var err error
		if id, err = c.insert(`INSERT INTO batches(medicine_id,number,expires_on,quantity) VALUES(?,?,?,?)`, medicineID, in.Number, in.ExpiresOn, in.Quantity); err != nil {
			return err
		}
		c.touch(TopicPharmacy)
		return c.audit("stock.receive", "medicine", medicineID, in.Number)
	})
	return id, err
}

type PrescriptionInput struct {
	MedicineID     int64  `json:"medicineId"`
	UnitsPerDose   int    `json:"unitsPerDose"`
	TimesPerDay    int    `json:"timesPerDay"`
	Days           int    `json:"days"`
	Instructions   string `json:"instructions"`
	OverrideReason string `json:"overrideReason"` // needed when an allergy matches
}

type Prescription struct {
	ID        int64  `json:"id"`
	PatientID int64  `json:"patientId"`
	Patient   string `json:"patient"`
	MRN       string `json:"mrn"`
	Allergies string `json:"allergies"`
	Inpatient bool   `json:"inpatient"`
	Bed       string `json:"bed"`
	Medicine  string `json:"medicine"`
	Doctor    string `json:"doctor"`
	State     string `json:"state"`
	OrderedAt int64  `json:"orderedAt"`
	Quantity  int    `json:"quantity"`
	PrescriptionInput
	DosesGiven int `json:"dosesGiven"`
	DosesTotal int `json:"dosesTotal"`
}

func (s *Store) prescriptions(ctx context.Context, where string, args ...any) ([]Prescription, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Prescription) error {
		err := r.Scan(&v.ID, &v.PatientID, &v.Patient, &v.Allergies, &v.Inpatient, &v.Bed, &v.Medicine, &v.Doctor, &v.State, &v.OrderedAt,
			&v.MedicineID, &v.UnitsPerDose, &v.TimesPerDay, &v.Days, &v.Instructions, &v.OverrideReason, &v.DosesGiven, &v.DosesTotal)
		v.MRN, v.Quantity = MRN(v.PatientID), v.UnitsPerDose*v.TimesPerDay*v.Days
		return err
	}, `SELECT r.id,r.patient_id,p.name,p.allergies,r.admission_id IS NOT NULL,COALESCE(b.code,''),m.name||' '||m.strength||' '||m.form,s.name,r.state,r.ordered_at,
		r.medicine_id,r.units_per_dose,r.times_per_day,r.days,r.instructions,r.override_reason,
		(SELECT COUNT(*) FROM doses WHERE prescription_id=r.id AND state='given'),(SELECT COUNT(*) FROM doses WHERE prescription_id=r.id)
		FROM prescriptions r JOIN patients p ON p.id=r.patient_id JOIN medicines m ON m.id=r.medicine_id JOIN staff s ON s.id=r.doctor_id
		LEFT JOIN admissions a ON a.id=r.admission_id AND a.state='active' LEFT JOIN beds b ON b.id=a.bed_id WHERE `+where, args...)
}

// ToDispense is the pharmacy's work list, oldest first.
func (s *Store) ToDispense(ctx context.Context) ([]Prescription, error) {
	return s.prescriptions(ctx, `r.state='ordered' ORDER BY r.id`)
}

func (s *Store) Prescribe(ctx context.Context, by Actor, patientID int64, in PrescriptionInput) (int64, error) {
	in.Instructions, in.OverrideReason = strings.TrimSpace(in.Instructions), strings.TrimSpace(in.OverrideReason)
	if in.UnitsPerDose < 1 || in.UnitsPerDose > 20 || in.TimesPerDay < 1 || in.TimesPerDay > medication.MaxPerDay || in.Days < 1 || in.Days > medication.MaxDays {
		return 0, fail(Invalid, "Give 1 to 20 units, 1 to %d times a day, for 1 to %d days", medication.MaxPerDay, medication.MaxDays)
	}
	if len(in.Instructions) > 500 || len(in.OverrideReason) > 500 {
		return 0, fail(Invalid, "One of the fields is too long")
	}
	var id int64
	err := s.write(ctx, by, func(c *change) error {
		var recorded, name, allergens string
		if err := c.get(fail(NotFound, "Patient not found"), []any{&recorded}, `SELECT allergies FROM patients WHERE id=?`, patientID); err != nil {
			return err
		}
		if err := c.get(fail(Invalid, "Choose a medicine"), []any{&name, &allergens}, `SELECT name,allergens FROM medicines WHERE id=?`, in.MedicineID); err != nil {
			return err
		}
		match, allergic := medication.AllergyMatch(recorded, name, allergens)
		if allergic && in.OverrideReason == "" {
			return &Error{Kind: Conflict, Code: "allergy", Msg: "Allergy warning: this patient's record mentions " + match + ". " + name + " may be unsafe."}
		}
		if !allergic {
			in.OverrideReason = ""
		}
		if dup, err := c.exists(`SELECT 1 FROM prescriptions WHERE patient_id=? AND medicine_id=? AND
			(state='ordered' OR state='dispensed' AND ordered_at+days*86400000>?)`, patientID, in.MedicineID, ms(c.now)); err != nil {
			return err
		} else if dup {
			return fail(Conflict, "This patient is already taking %s", name)
		}
		var err error
		if id, err = c.insert(`INSERT INTO prescriptions(patient_id,admission_id,medicine_id,doctor_id,units_per_dose,times_per_day,days,instructions,override_reason,ordered_at)
			VALUES(?1,(SELECT id FROM admissions WHERE patient_id=?1 AND state='active'),?2,?3,?4,?5,?6,?7,?8,?9)`,
			patientID, in.MedicineID, by.ID, in.UnitsPerDose, in.TimesPerDay, in.Days, in.Instructions, in.OverrideReason, ms(c.now)); err != nil {
			return err
		}
		c.touch(TopicPharmacy, TopicChart)
		action := "prescription.write"
		if allergic {
			action = "prescription.allergy_override"
		}
		return c.audit(action, "patient", patientID, "")
	})
	return id, err
}

// Dispense takes stock from the batches that expire first. For an inpatient it
// also schedules the doses.
func (s *Store) Dispense(ctx context.Context, by Actor, id int64) error {
	return s.write(ctx, by, func(c *change) error {
		var patient, admission, medicine int64
		var units, times, days int
		if err := c.get(fail(Conflict, "This prescription is no longer waiting"), []any{&patient, &admission, &medicine, &units, &times, &days},
			`UPDATE prescriptions SET state='dispensed', dispensed_at=?, dispensed_by=? WHERE id=? AND state='ordered'
			 RETURNING patient_id,COALESCE(admission_id,0),medicine_id,units_per_dose,times_per_day,days`, ms(c.now), by.ID, id); err != nil {
			return err
		}
		batches, err := list(ctx, c, func(r *sql.Rows, b *Batch) error { return r.Scan(&b.ID, &b.Quantity) },
			`SELECT id,quantity FROM batches WHERE medicine_id=? AND quantity>0 AND expires_on>=? ORDER BY expires_on,id`, medicine, c.now.Format(time.DateOnly))
		if err != nil {
			return err
		}
		needed := units * times * days
		left := needed
		for _, b := range batches {
			take := min(left, b.Quantity)
			if take == 0 {
				break
			}
			if err := c.exec(`UPDATE batches SET quantity=quantity-? WHERE id=?`, take, b.ID); err != nil {
				return err
			}
			left -= take
		}
		if left > 0 {
			return fail(Conflict, "Not enough stock: %d needed, %d available", needed, needed-left)
		}
		var name string
		var price int64
		if err := c.get(nil, []any{&name, &price}, `SELECT name||' '||strength,price FROM medicines WHERE id=?`, medicine); err != nil {
			return err
		}
		if err := c.charge(patient, "medicine", name, int64(needed), price, id); err != nil {
			return err
		}
		if admission != 0 {
			for _, at := range medication.Schedule(c.now, times, days) {
				if err := c.exec(`INSERT INTO doses(prescription_id,due_at) VALUES(?,?)`, id, ms(at)); err != nil {
					return err
				}
			}
			c.touch(TopicDoses)
		}
		c.touch(TopicPharmacy, TopicChart)
		return c.audit("prescription.dispense", "patient", patient, "")
	})
}

func (s *Store) StopPrescription(ctx context.Context, by Actor, id int64) error {
	return s.write(ctx, by, func(c *change) error {
		var patient int64
		if err := c.get(fail(Conflict, "This prescription has already ended"), []any{&patient},
			`SELECT patient_id FROM prescriptions WHERE id=? AND state IN ('ordered','dispensed')`, id); err != nil {
			return err
		}
		if err := c.stopMedicines(`id=?`, id); err != nil {
			return err
		}
		return c.audit("prescription.stop", "patient", patient, "")
	})
}

// stopMedicines ends matching prescriptions and cancels their remaining doses.
func (c *change) stopMedicines(where string, arg int64) error {
	c.touch(TopicPharmacy, TopicChart, TopicDoses)
	if err := c.exec(`UPDATE doses SET state='cancelled' WHERE state='due' AND prescription_id IN (SELECT id FROM prescriptions WHERE `+where+`)`, arg); err != nil {
		return err
	}
	return c.exec(`UPDATE prescriptions SET state='stopped' WHERE state IN ('ordered','dispensed') AND `+where, arg)
}

type Dose struct {
	ID           int64  `json:"id"`
	PatientID    int64  `json:"patientId"`
	Patient      string `json:"patient"`
	Allergies    string `json:"allergies"`
	WardID       int64  `json:"wardId"`
	Bed          string `json:"bed"`
	Medicine     string `json:"medicine"`
	UnitsPerDose int    `json:"unitsPerDose"`
	Instructions string `json:"instructions"`
	Override     string `json:"overrideReason"`
	DueAt        int64  `json:"dueAt"`
	State        string `json:"state"`
	RecordedAt   int64  `json:"recordedAt"`
	RecordedBy   string `json:"recordedBy"`
	Reason       string `json:"reason"`
}

// Doses lists every unrecorded dose due in the next 12 hours or earlier, and
// those recorded in the last 12.
func (s *Store) Doses(ctx context.Context) ([]Dose, error) {
	now := s.now()
	return list(ctx, s.db, func(r *sql.Rows, v *Dose) error {
		return r.Scan(&v.ID, &v.PatientID, &v.Patient, &v.Allergies, &v.WardID, &v.Bed, &v.Medicine, &v.UnitsPerDose, &v.Instructions, &v.Override,
			&v.DueAt, &v.State, &v.RecordedAt, &v.RecordedBy, &v.Reason)
	}, `SELECT d.id,p.id,p.name,p.allergies,a.ward_id,b.code,m.name||' '||m.strength||' '||m.form,r.units_per_dose,r.instructions,r.override_reason,
		d.due_at,d.state,COALESCE(d.recorded_at,0),COALESCE(s.name,''),d.reason
		FROM doses d JOIN prescriptions r ON r.id=d.prescription_id JOIN medicines m ON m.id=r.medicine_id JOIN patients p ON p.id=r.patient_id
		JOIN admissions a ON a.id=r.admission_id AND a.state='active' JOIN beds b ON b.id=a.bed_id LEFT JOIN staff s ON s.id=d.recorded_by
		WHERE d.state='due' AND d.due_at<? OR d.state IN ('given','withheld') AND d.recorded_at>? ORDER BY d.due_at,b.id`,
		ms(now.Add(12*time.Hour)), ms(now.Add(-12*time.Hour)))
}

// RecordDose marks a dose "given" or "withheld". It can happen only once.
func (s *Store) RecordDose(ctx context.Context, by Actor, id int64, outcome, reason string) error {
	reason = strings.TrimSpace(reason)
	if outcome != "given" && outcome != "withheld" || len(reason) > 500 {
		return fail(Invalid, "Unknown outcome")
	}
	if outcome == "withheld" && reason == "" {
		return fail(Invalid, "Give a reason for withholding this dose")
	}
	return s.write(ctx, by, func(c *change) error {
		var due, prescription, patient int64
		if err := c.get(fail(Conflict, "This dose has already been recorded or cancelled"), []any{&due, &prescription, &patient},
			`SELECT d.due_at,r.id,r.patient_id FROM doses d JOIN prescriptions r ON r.id=d.prescription_id WHERE d.id=? AND d.state='due'`, id); err != nil {
			return err
		}
		if outcome == "given" && ms(c.now.Add(medication.Window)) < due {
			return fail(Conflict, "It is too early to give this dose")
		}
		if err := c.exec(`UPDATE doses SET state=?,recorded_at=?,recorded_by=?,reason=? WHERE id=?`, outcome, ms(c.now), by.ID, reason, id); err != nil {
			return err
		}
		if err := c.exec(`UPDATE prescriptions SET state='finished' WHERE id=?1 AND NOT EXISTS(SELECT 1 FROM doses WHERE prescription_id=?1 AND state='due')`, prescription); err != nil {
			return err
		}
		c.touch(TopicDoses, TopicChart)
		return c.audit("dose."+outcome, "patient", patient, "")
	})
}
