package store

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"

	"hms/internal/lab"
)

type LabTest struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Sample string `json:"sample"`
	Unit   string `json:"unit"`
	lab.Range
}

func (t *LabTest) fields() []any {
	return []any{&t.ID, &t.Name, &t.Sample, &t.Unit, &t.Low, &t.High, &t.CriticalLow, &t.CriticalHigh}
}

const labTestColumns = `t.id,t.name,t.sample,t.unit,t.low,t.high,t.critical_low,t.critical_high`

func (s *Store) LabTests(ctx context.Context) ([]LabTest, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *LabTest) error { return r.Scan(v.fields()...) }, `SELECT `+labTestColumns+` FROM lab_tests t ORDER BY t.name`)
}

type LabOrder struct {
	ID          int64    `json:"id"`
	Label       string   `json:"label"` // written on the sample
	PatientID   int64    `json:"patientId"`
	Patient     string   `json:"patient"`
	MRN         string   `json:"mrn"`
	Bed         string   `json:"bed"`
	Test        LabTest  `json:"test"`
	Doctor      string   `json:"doctor"`
	Urgent      bool     `json:"urgent"`
	State       string   `json:"state"`
	OrderedAt   int64    `json:"orderedAt"`
	CollectedAt int64    `json:"collectedAt"`
	ResultedAt  int64    `json:"resultedAt"`
	Value       *float64 `json:"value"`
	Flag        lab.Flag `json:"flag"`
	Comment     string   `json:"comment"`
	Seen        bool     `json:"seen"`
}

func (s *Store) labOrders(ctx context.Context, where string, args ...any) ([]LabOrder, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *LabOrder) error {
		err := r.Scan(append([]any{&v.ID, &v.PatientID, &v.Patient, &v.Bed, &v.Doctor, &v.Urgent, &v.State, &v.OrderedAt, &v.CollectedAt, &v.ResultedAt,
			&v.Value, &v.Flag, &v.Comment, &v.Seen}, v.Test.fields()...)...)
		v.MRN, v.Label = MRN(v.PatientID), fmt.Sprintf("LAB-%06d", v.ID)
		return err
	}, `SELECT o.id,o.patient_id,p.name,COALESCE(b.code,''),s.name,o.urgent,o.state,o.ordered_at,COALESCE(o.collected_at,0),COALESCE(o.resulted_at,0),
		o.value,o.flag,o.comment,o.seen_at IS NOT NULL,`+labTestColumns+`
		FROM lab_orders o JOIN patients p ON p.id=o.patient_id JOIN lab_tests t ON t.id=o.test_id JOIN staff s ON s.id=o.doctor_id
		LEFT JOIN admissions a ON a.patient_id=o.patient_id AND a.state='active' LEFT JOIN beds b ON b.id=a.bed_id WHERE `+where, args...)
}

// LabWork lists open orders, urgent first, then the last day's results.
func (s *Store) LabWork(ctx context.Context) ([]LabOrder, error) {
	return s.labOrders(ctx, `o.state IN ('ordered','collected') OR o.state='resulted' AND o.resulted_at>?
		ORDER BY o.state='resulted', CASE WHEN o.state='resulted' THEN -o.resulted_at ELSE 0 END, o.urgent DESC, o.id LIMIT 300`, ms(s.now().Add(-24*time.Hour)))
}

// UnseenResults are results this doctor ordered and has not yet reviewed.
func (s *Store) UnseenResults(ctx context.Context, doctor Actor) ([]LabOrder, error) {
	return s.labOrders(ctx, `o.doctor_id=? AND o.state='resulted' AND o.seen_at IS NULL ORDER BY o.flag='critical' DESC, o.flag='normal', o.resulted_at`, doctor.ID)
}

func (s *Store) OrderTests(ctx context.Context, by Actor, patientID int64, tests []int64, urgent bool) error {
	if len(tests) == 0 || len(tests) > 30 {
		return fail(Invalid, "Choose at least one test")
	}
	return s.write(ctx, by, func(c *change) error {
		if err := c.needPatient(patientID); err != nil {
			return err
		}
		for _, test := range tests {
			var name string
			if err := c.get(fail(Invalid, "Choose a valid test"), []any{&name}, `SELECT name FROM lab_tests WHERE id=?`, test); err != nil {
				return err
			}
			if dup, err := c.exists(`SELECT 1 FROM lab_orders WHERE patient_id=? AND test_id=? AND state IN ('ordered','collected')`, patientID, test); err != nil {
				return err
			} else if dup {
				return fail(Conflict, "%s has already been ordered", name)
			}
			if err := c.exec(`INSERT INTO lab_orders(patient_id,test_id,doctor_id,urgent,ordered_at) VALUES(?,?,?,?,?)`, patientID, test, by.ID, urgent, ms(c.now)); err != nil {
				return err
			}
		}
		c.touch(TopicLab, TopicChart)
		return c.audit("lab.order", "patient", patientID, fmt.Sprintf("%d tests", len(tests)))
	})
}

// moveLab changes one order if it is still in the expected state.
func (s *Store) moveLab(ctx context.Context, by Actor, action, refusal, query string, args func(*change) []any) error {
	return s.write(ctx, by, func(c *change) error {
		var patient int64
		if err := c.get(fail(Conflict, "%s", refusal), []any{&patient}, query+` RETURNING patient_id`, args(c)...); err != nil {
			return err
		}
		c.touch(TopicLab, TopicChart)
		return c.audit("lab."+action, "patient", patient, "")
	})
}

func (s *Store) CollectSample(ctx context.Context, by Actor, id int64) error {
	return s.moveLab(ctx, by, "collect", "This sample has already been collected or cancelled",
		`UPDATE lab_orders SET state='collected',collected_at=?,collected_by=? WHERE id=? AND state='ordered'`,
		func(c *change) []any { return []any{ms(c.now), by.ID, id} })
}

func (s *Store) CancelTest(ctx context.Context, by Actor, id int64) error {
	return s.moveLab(ctx, by, "cancel", "Only a test that has not been collected can be cancelled",
		`UPDATE lab_orders SET state='cancelled' WHERE id=? AND state='ordered'`, func(*change) []any { return []any{id} })
}

func (s *Store) ReviewResult(ctx context.Context, by Actor, id int64) error {
	return s.moveLab(ctx, by, "review", "This result is not waiting for you",
		`UPDATE lab_orders SET seen_at=? WHERE id=? AND doctor_id=? AND state='resulted' AND seen_at IS NULL`,
		func(c *change) []any { return []any{ms(c.now), id, by.ID} })
}

// EnterResult records and flags a result. It cannot be changed afterwards.
func (s *Store) EnterResult(ctx context.Context, by Actor, id int64, value *float64, comment string) error {
	comment = strings.TrimSpace(comment)
	if value == nil || math.IsNaN(*value) || *value < 0 || *value > 1e6 || len(comment) > 500 {
		return fail(Invalid, "Enter a valid result")
	}
	return s.write(ctx, by, func(c *change) error {
		var patient, price int64
		var name string
		var r lab.Range
		if err := c.get(fail(Conflict, "Collect the sample first, or this result is already in"), []any{&patient, &name, &price, &r.Low, &r.High, &r.CriticalLow, &r.CriticalHigh},
			`SELECT o.patient_id,t.name,t.price,t.low,t.high,t.critical_low,t.critical_high FROM lab_orders o JOIN lab_tests t ON t.id=o.test_id WHERE o.id=? AND o.state='collected'`, id); err != nil {
			return err
		}
		if err := c.exec(`UPDATE lab_orders SET state='resulted',resulted_at=?,resulted_by=?,value=?,flag=?,comment=? WHERE id=?`,
			ms(c.now), by.ID, *value, r.Flag(*value), comment, id); err != nil {
			return err
		}
		if err := c.charge(patient, "lab", name, 1, price, id); err != nil {
			return err
		}
		c.touch(TopicLab, TopicChart)
		return c.audit("lab.result", "patient", patient, "")
	})
}
