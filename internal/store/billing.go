package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"hms/internal/billing"
)

const maxAmount = 100_000_000 // cents

// charge adds an item to a patient's account, in the transaction that delivers
// the care. The database refuses to charge the same care twice.
func (c *change) charge(patientID int64, category, description string, quantity, unitPrice, sourceID int64) error {
	c.touch(TopicBilling)
	return c.exec(`INSERT INTO charges(patient_id,category,description,quantity,unit_price,charged_at,source_id) VALUES(?,?,?,?,?,?,?)`,
		patientID, category, description, quantity, unitPrice, ms(c.now), sourceID)
}

// chargeFee charges a fixed fee. Its code is also the charge's category.
func (c *change) chargeFee(patientID int64, code string, sourceID int64) error {
	var name string
	var price int64
	if err := c.get(nil, []any{&name, &price}, `SELECT name,price FROM fees WHERE code=?`, code); err != nil {
		return err
	}
	return c.charge(patientID, code, name, 1, price, sourceID)
}

type Price struct {
	Kind   string `json:"kind"`
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
}

func (s *Store) Prices(ctx context.Context) ([]Price, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Price) error { return r.Scan(&v.Kind, &v.ID, &v.Name, &v.Amount) },
		`SELECT 'fee',id,name,price FROM fees UNION ALL SELECT 'ward',id,name||', per night',daily_rate FROM wards
		 UNION ALL SELECT 'procedure',id,name,price FROM procedures UNION ALL SELECT 'lab',id,name,price FROM lab_tests
		 UNION ALL SELECT 'medicine',id,name||' '||strength||', per '||form,price FROM medicines`)
}

// SetPrice changes future charges only.
func (s *Store) SetPrice(ctx context.Context, by Actor, p Price) error {
	column, known := map[string]string{"fee": "fees SET price", "ward": "wards SET daily_rate", "procedure": "procedures SET price", "lab": "lab_tests SET price", "medicine": "medicines SET price"}[p.Kind]
	if !known || p.Amount < 0 || p.Amount > maxAmount {
		return fail(Invalid, "Enter a valid price")
	}
	return s.write(ctx, by, func(c *change) error {
		if err := c.expect(fail(NotFound, "Item not found"), `UPDATE `+column+`=? WHERE id=?`, p.Amount, p.ID); err != nil {
			return err
		}
		c.touch(TopicBilling)
		return c.audit("price.set", p.Kind, p.ID, fmt.Sprintf("%d.%02d", p.Amount/100, p.Amount%100))
	})
}

type Insurance struct {
	Insurer      string `json:"insurer"` // empty if the patient is not insured
	PolicyNumber string `json:"policyNumber"`
	CoverPercent int64  `json:"coverPercent"`
}

func (s *Store) Insurance(ctx context.Context, patientID int64) (Insurance, error) {
	if _, err := s.Patient(ctx, patientID); err != nil {
		return Insurance{}, err
	}
	found, err := list(ctx, s.db, func(r *sql.Rows, v *Insurance) error { return r.Scan(&v.Insurer, &v.PolicyNumber, &v.CoverPercent) },
		`SELECT insurer,policy_number,cover_percent FROM insurance WHERE patient_id=?`, patientID)
	if err != nil || len(found) == 0 {
		return Insurance{}, err
	}
	return found[0], nil
}

// SetInsurance records a patient's policy. An empty insurer removes it.
func (s *Store) SetInsurance(ctx context.Context, by Actor, patientID int64, in Insurance) error {
	in.Insurer, in.PolicyNumber = strings.TrimSpace(in.Insurer), strings.TrimSpace(in.PolicyNumber)
	if in.Insurer != "" && (in.PolicyNumber == "" || len(in.Insurer) > 200 || len(in.PolicyNumber) > 100 || in.CoverPercent < 1 || in.CoverPercent > 100) {
		return fail(Invalid, "Give a policy number and a cover of 1 to 100 percent")
	}
	return s.write(ctx, by, func(c *change) error {
		if err := c.needPatient(patientID); err != nil {
			return err
		}
		if err := c.exec(`DELETE FROM insurance WHERE patient_id=?`, patientID); err != nil {
			return err
		}
		if in.Insurer != "" {
			if err := c.exec(`INSERT INTO insurance(patient_id,insurer,policy_number,cover_percent) VALUES(?,?,?,?)`, patientID, in.Insurer, in.PolicyNumber, in.CoverPercent); err != nil {
				return err
			}
		}
		c.touch(TopicBilling)
		return c.audit("insurance.set", "patient", patientID, "")
	})
}

// Account is a patient with charges that are not yet on an invoice.
type Account struct {
	PatientID int64  `json:"patientId"`
	Patient   string `json:"patient"`
	MRN       string `json:"mrn"`
	Admitted  bool   `json:"admitted"` // more charges will follow
	Items     int    `json:"items"`
	Total     int64  `json:"total"`
	Since     int64  `json:"since"`
}

func (s *Store) Accounts(ctx context.Context) ([]Account, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Account) error {
		err := r.Scan(&v.PatientID, &v.Patient, &v.Admitted, &v.Items, &v.Total, &v.Since)
		v.MRN = MRN(v.PatientID)
		return err
	}, `SELECT p.id,p.name,EXISTS(SELECT 1 FROM admissions WHERE patient_id=p.id AND state='active') AS admitted,COUNT(*),SUM(c.quantity*c.unit_price),MIN(c.charged_at)
		FROM charges c JOIN patients p ON p.id=c.patient_id WHERE c.invoice_id IS NULL AND c.void_reason='' GROUP BY p.id ORDER BY admitted,MIN(c.charged_at)`)
}

type Charge struct {
	ID          int64  `json:"id"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Quantity    int64  `json:"quantity"`
	UnitPrice   int64  `json:"unitPrice"`
	ChargedAt   int64  `json:"chargedAt"`
}

func (s *Store) charges(ctx context.Context, where string, arg int64) ([]Charge, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Charge) error {
		return r.Scan(&v.ID, &v.Category, &v.Description, &v.Quantity, &v.UnitPrice, &v.ChargedAt)
	}, `SELECT id,category,description,quantity,unit_price,charged_at FROM charges WHERE void_reason='' AND `+where+` ORDER BY id`, arg)
}

// OpenCharges lists what a patient has not yet been invoiced for.
func (s *Store) OpenCharges(ctx context.Context, patientID int64) ([]Charge, error) {
	return s.charges(ctx, `invoice_id IS NULL AND patient_id=?`, patientID)
}

func (s *Store) VoidCharge(ctx context.Context, by Actor, id int64, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" || len(reason) > 500 {
		return fail(Invalid, "Give a reason for removing this charge")
	}
	return s.write(ctx, by, func(c *change) error {
		var patient int64
		if err := c.get(fail(Conflict, "This charge has been invoiced or removed"), []any{&patient},
			`UPDATE charges SET void_reason=? WHERE id=? AND invoice_id IS NULL AND void_reason='' RETURNING patient_id`, reason, id); err != nil {
			return err
		}
		c.touch(TopicBilling)
		return c.audit("charge.remove", "patient", patient, reason)
	})
}

// IssueInvoice gathers all of a patient's open charges.
func (s *Store) IssueInvoice(ctx context.Context, by Actor, patientID int64) (int64, error) {
	var id int64
	err := s.write(ctx, by, func(c *change) error {
		if admitted, err := c.exists(`SELECT 1 FROM admissions WHERE patient_id=? AND state='active'`, patientID); err != nil {
			return err
		} else if admitted {
			return fail(Conflict, "This patient is still on a ward. Invoice them after discharge.")
		}
		var items int
		var total int64
		const open = `patient_id=? AND invoice_id IS NULL AND void_reason=''`
		if err := c.get(nil, []any{&items, &total}, `SELECT COUNT(*),COALESCE(SUM(quantity*unit_price),0) FROM charges WHERE `+open, patientID); err != nil {
			return err
		}
		if items == 0 {
			return fail(Conflict, "This patient has nothing to invoice")
		}
		var err error
		if id, err = c.insert(`INSERT INTO invoices(patient_id,total,issued_at,issued_by) VALUES(?,?,?,?)`, patientID, total, ms(c.now), nullID(by.ID)); err != nil {
			return err
		}
		if err := c.exec(`UPDATE charges SET invoice_id=? WHERE `+open, id, patientID); err != nil {
			return err
		}
		c.touch(TopicBilling)
		return c.audit("invoice.issue", "patient", patientID, invoiceNumber(id))
	})
	return id, err
}

func invoiceNumber(id int64) string { return fmt.Sprintf("INV-%06d", id) }

type Claim struct {
	ID           int64  `json:"id"`
	Insurer      string `json:"insurer"`
	PolicyNumber string `json:"policyNumber"`
	Amount       int64  `json:"amount"`
	Approved     int64  `json:"approved"`
	State        string `json:"state"`
	Reason       string `json:"reason"`
	SubmittedAt  int64  `json:"submittedAt"`
}

// held is the part of a balance that an insurer is expected to pay.
func (c Claim) held() int64 {
	switch c.State {
	case "submitted":
		return c.Amount
	case "approved":
		return c.Approved
	}
	return 0
}

type Invoice struct {
	ID         int64  `json:"id"`
	Number     string `json:"number"`
	PatientID  int64  `json:"patientId"`
	Patient    string `json:"patient"`
	MRN        string `json:"mrn"`
	IssuedAt   int64  `json:"issuedAt"`
	Total      int64  `json:"total"`
	Paid       int64  `json:"paid"`
	PatientDue int64  `json:"patientDue"` // what can be collected from the patient now
	Claim      *Claim `json:"claim"`      // the latest one
}

func (s *Store) invoices(ctx context.Context, where string, args ...any) ([]Invoice, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Invoice) error {
		var c Claim
		if err := r.Scan(&v.ID, &v.PatientID, &v.Patient, &v.IssuedAt, &v.Total, &v.Paid,
			&c.ID, &c.Insurer, &c.PolicyNumber, &c.Amount, &c.Approved, &c.State, &c.Reason, &c.SubmittedAt); err != nil {
			return err
		}
		if c.ID != 0 {
			v.Claim = &c
		}
		v.Number, v.MRN, v.PatientDue = invoiceNumber(v.ID), MRN(v.PatientID), v.Total-v.Paid-c.held()
		return nil
	}, `SELECT i.id,i.patient_id,p.name,i.issued_at,i.total,(SELECT COALESCE(SUM(amount),0) FROM payments WHERE invoice_id=i.id) AS paid,
		COALESCE(c.id,0),COALESCE(c.insurer,''),COALESCE(c.policy_number,''),COALESCE(c.amount,0),COALESCE(c.approved,0),COALESCE(c.state,''),COALESCE(c.reason,''),COALESCE(c.submitted_at,0)
		FROM invoices i JOIN patients p ON p.id=i.patient_id LEFT JOIN claims c ON c.id=(SELECT MAX(id) FROM claims WHERE invoice_id=i.id) WHERE `+where, args...)
}

// Invoices lists every unpaid invoice, then the most recently paid ones.
func (s *Store) Invoices(ctx context.Context) ([]Invoice, error) {
	return s.invoices(ctx, `1 ORDER BY paid>=i.total, CASE WHEN paid<i.total THEN i.id ELSE -i.id END LIMIT 300`)
}

type Payment struct {
	Amount int64  `json:"amount"`
	Method string `json:"method"`
	PaidAt int64  `json:"paidAt"`
	By     string `json:"by"`
}

type InvoiceDetail struct {
	Invoice
	Charges   []Charge  `json:"charges"`
	Payments  []Payment `json:"payments"`
	Insurance Insurance `json:"insurance"`
}

func (s *Store) InvoiceDetail(ctx context.Context, id int64) (InvoiceDetail, error) {
	var d InvoiceDetail
	found, err := s.invoices(ctx, `i.id=?`, id)
	if err != nil {
		return d, err
	}
	if len(found) == 0 {
		return d, fail(NotFound, "Invoice not found")
	}
	d.Invoice = found[0]
	if d.Charges, err = s.charges(ctx, `invoice_id=?`, id); err != nil {
		return d, err
	}
	if d.Insurance, err = s.Insurance(ctx, d.PatientID); err != nil {
		return d, err
	}
	d.Payments, err = list(ctx, s.db, func(r *sql.Rows, v *Payment) error { return r.Scan(&v.Amount, &v.Method, &v.PaidAt, &v.By) },
		`SELECT y.amount,y.method,y.paid_at,COALESCE(s.name,'') FROM payments y LEFT JOIN staff s ON s.id=y.taken_by WHERE y.invoice_id=? ORDER BY y.id`, id)
	return d, err
}

// owed reads an invoice's balance and the part an open claim is expected to pay.
func (c *change) owed(id int64) (patient, balance, held int64, err error) {
	err = c.get(fail(NotFound, "Invoice not found"), []any{&patient, &balance, &held},
		`SELECT patient_id, total-(SELECT COALESCE(SUM(amount),0) FROM payments WHERE invoice_id=i.id),
			(SELECT COALESCE(SUM(CASE state WHEN 'submitted' THEN amount WHEN 'approved' THEN approved ELSE 0 END),0) FROM claims WHERE invoice_id=i.id)
		 FROM invoices i WHERE id=?`, id)
	return
}

// TakePayment records money from the patient. The part an insurer is expected
// to pay cannot be collected from the patient too.
func (s *Store) TakePayment(ctx context.Context, by Actor, invoiceID, amount int64, method string) error {
	if method != "cash" && method != "card" && method != "transfer" || amount <= 0 || amount > maxAmount {
		return fail(Invalid, "Enter an amount and how it was paid")
	}
	return s.write(ctx, by, func(c *change) error {
		patient, balance, held, err := c.owed(invoiceID)
		if err != nil {
			return err
		}
		if amount > balance-held {
			return fail(Conflict, "Only %d.%02d can be collected from the patient", (balance-held)/100, (balance-held)%100)
		}
		return c.pay(patient, invoiceID, amount, method)
	})
}

func (c *change) pay(patient, invoiceID, amount int64, method string) error {
	if err := c.exec(`INSERT INTO payments(invoice_id,amount,method,paid_at,taken_by) VALUES(?,?,?,?,?)`, invoiceID, amount, method, ms(c.now), nullID(c.actor.ID)); err != nil {
		return err
	}
	c.touch(TopicBilling)
	return c.audit("payment."+method, "patient", patient, invoiceNumber(invoiceID))
}

// SubmitClaim asks the patient's insurer for its share of an invoice.
func (s *Store) SubmitClaim(ctx context.Context, by Actor, invoiceID int64) error {
	return s.write(ctx, by, func(c *change) error {
		patient, balance, _, err := c.owed(invoiceID)
		if err != nil {
			return err
		}
		var in Insurance
		if err := c.get(fail(Conflict, "This patient has no insurance on record"), []any{&in.Insurer, &in.PolicyNumber, &in.CoverPercent},
			`SELECT insurer,policy_number,cover_percent FROM insurance WHERE patient_id=?`, patient); err != nil {
			return err
		}
		if open, err := c.exists(`SELECT 1 FROM claims WHERE invoice_id=? AND state<>'rejected'`, invoiceID); err != nil {
			return err
		} else if open {
			return fail(Conflict, "A claim has already been made for this invoice")
		}
		var total int64
		if err := c.get(nil, []any{&total}, `SELECT total FROM invoices WHERE id=?`, invoiceID); err != nil {
			return err
		}
		amount := min(balance, billing.Cover(total, in.CoverPercent))
		if amount == 0 {
			return fail(Conflict, "There is nothing left to claim")
		}
		if err := c.exec(`INSERT INTO claims(invoice_id,insurer,policy_number,amount,submitted_at) VALUES(?,?,?,?,?)`, invoiceID, in.Insurer, in.PolicyNumber, amount, ms(c.now)); err != nil {
			return err
		}
		c.touch(TopicBilling)
		return c.audit("claim.submit", "patient", patient, invoiceNumber(invoiceID))
	})
}

// MoveClaim records the insurer's answer: "approved" with an amount, "rejected"
// with a reason, or "paid" once the money for an approved claim arrives.
func (s *Store) MoveClaim(ctx context.Context, by Actor, id int64, to string, approved int64, reason string) error {
	reason = strings.TrimSpace(reason)
	from := map[string]string{"approved": "submitted", "rejected": "submitted", "paid": "approved"}[to]
	switch {
	case from == "" || len(reason) > 500:
		return fail(Invalid, "Unknown claim step")
	case to == "rejected" && reason == "":
		return fail(Invalid, "Give the insurer's reason")
	}
	return s.write(ctx, by, func(c *change) error {
		var invoice, patient, claimed, agreed int64
		if err := c.get(fail(Conflict, "This claim has already moved on"), []any{&invoice, &patient, &claimed, &agreed},
			`SELECT c.invoice_id,i.patient_id,c.amount,c.approved FROM claims c JOIN invoices i ON i.id=c.invoice_id WHERE c.id=? AND c.state=?`, id, from); err != nil {
			return err
		}
		if to == "approved" {
			if approved <= 0 || approved > claimed {
				return fail(Invalid, "The approved amount must be more than zero and no more than was claimed")
			}
			agreed = approved
		}
		if err := c.exec(`UPDATE claims SET state=?,approved=?,reason=?,decided_at=? WHERE id=?`, to, agreed, reason, ms(c.now), id); err != nil {
			return err
		}
		c.touch(TopicBilling)
		if to == "paid" {
			return c.pay(patient, invoice, agreed, "insurer")
		}
		return c.audit("claim."+to, "patient", patient, invoiceNumber(invoice))
	})
}
