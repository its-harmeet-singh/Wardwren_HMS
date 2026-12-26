-- staff is rebuilt to allow the billing role, as in the previous migration.
CREATE TABLE staff_new (
  id            INTEGER PRIMARY KEY,
  username      TEXT NOT NULL UNIQUE COLLATE NOCASE,
  name          TEXT NOT NULL,
  role          TEXT NOT NULL CHECK (role IN ('admin','reception','nurse','doctor','lab','pharmacist','billing')),
  ward_id       INTEGER REFERENCES wards(id),
  password_hash TEXT NOT NULL,
  must_change   INTEGER NOT NULL DEFAULT 0,
  on_duty       INTEGER NOT NULL DEFAULT 0,
  active        INTEGER NOT NULL DEFAULT 1,
  created_at    INTEGER NOT NULL
);
INSERT INTO staff_new SELECT id,username,name,role,ward_id,password_hash,must_change,on_duty,active,created_at FROM staff;
DROP TABLE staff;
ALTER TABLE staff_new RENAME TO staff;

-- Money is in cents. The prices below are examples; an admin sets the real ones.
ALTER TABLE wards     ADD COLUMN daily_rate INTEGER NOT NULL DEFAULT 0;
ALTER TABLE medicines ADD COLUMN price      INTEGER NOT NULL DEFAULT 0;
ALTER TABLE lab_tests ADD COLUMN price      INTEGER NOT NULL DEFAULT 0;
UPDATE lab_tests SET price = CASE WHEN name LIKE 'Troponin%' THEN 4500 WHEN name='Lactate' THEN 2500 ELSE 1800 END;
CREATE TABLE fees (id INTEGER PRIMARY KEY, code TEXT NOT NULL UNIQUE, name TEXT NOT NULL, price INTEGER NOT NULL);
INSERT INTO fees(code,name,price) VALUES ('consultation','Outpatient consultation',8000), ('emergency','Emergency care',25000);
CREATE TABLE procedures (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE, minutes INTEGER NOT NULL, price INTEGER NOT NULL);
INSERT INTO procedures(name,minutes,price) VALUES
  ('Appendix removal',60,320000), ('Hip replacement',120,1150000), ('Hernia repair',60,280000), ('Caesarean section',60,450000),
  ('Gallbladder removal',90,390000), ('Cataract surgery',30,160000), ('Fracture fixation',90,520000), ('Coronary angiogram',45,240000);

CREATE TABLE theatres (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE);
INSERT INTO theatres(name) VALUES ('Theatre 1'), ('Theatre 2'), ('Theatre 3');
CREATE TABLE operations (
  id            INTEGER PRIMARY KEY,
  patient_id    INTEGER NOT NULL REFERENCES patients(id),
  theatre_id    INTEGER NOT NULL REFERENCES theatres(id),
  surgeon_id    INTEGER NOT NULL REFERENCES staff(id),
  procedure_id  INTEGER NOT NULL REFERENCES procedures(id),
  starts_at     INTEGER NOT NULL,
  ends_at       INTEGER NOT NULL CHECK (ends_at > starts_at),
  state         TEXT NOT NULL DEFAULT 'scheduled' CHECK (state IN ('scheduled','in_theatre','recovery','done','cancelled')),
  started_at    INTEGER,
  finished_at   INTEGER,
  cancel_reason TEXT NOT NULL DEFAULT '',
  created_at    INTEGER NOT NULL
);
CREATE INDEX operations_time ON operations(starts_at);
CREATE INDEX operations_patient ON operations(patient_id);
CREATE UNIQUE INDEX operations_theatre_in_use ON operations(theatre_id) WHERE state = 'in_theatre';
CREATE UNIQUE INDEX operations_patient_in_use ON operations(patient_id) WHERE state IN ('in_theatre','recovery');
CREATE TRIGGER operations_no_overlap BEFORE INSERT ON operations WHEN EXISTS (
  SELECT 1 FROM operations WHERE state IN ('scheduled','in_theatre') AND starts_at < NEW.ends_at AND ends_at > NEW.starts_at
    AND (theatre_id = NEW.theatre_id OR surgeon_id = NEW.surgeon_id OR patient_id = NEW.patient_id)
) BEGIN SELECT RAISE(ABORT, 'operations overlap'); END;

CREATE TABLE discharge_summaries (
  admission_id INTEGER PRIMARY KEY REFERENCES admissions(id),
  diagnosis    TEXT NOT NULL,
  treatment    TEXT NOT NULL,
  instructions TEXT NOT NULL,
  follow_up_on TEXT NOT NULL DEFAULT '',
  medicines    TEXT NOT NULL DEFAULT '', -- one per line, as they were at discharge
  written_by   INTEGER REFERENCES staff(id),
  written_at   INTEGER NOT NULL
);
CREATE TRIGGER summaries_no_update BEFORE UPDATE ON discharge_summaries BEGIN SELECT RAISE(ABORT, 'summaries cannot be changed'); END;
CREATE TRIGGER summaries_no_delete BEFORE DELETE ON discharge_summaries BEGIN SELECT RAISE(ABORT, 'summaries cannot be deleted'); END;

-- When the patient reached the current ward: each ward charges its own nights.
ALTER TABLE admissions ADD COLUMN ward_since INTEGER;
UPDATE admissions SET ward_since = admitted_at;

CREATE TABLE insurance (
  patient_id    INTEGER PRIMARY KEY REFERENCES patients(id),
  insurer       TEXT NOT NULL,
  policy_number TEXT NOT NULL,
  cover_percent INTEGER NOT NULL CHECK (cover_percent BETWEEN 1 AND 100)
);
CREATE TABLE invoices (
  id         INTEGER PRIMARY KEY,
  patient_id INTEGER NOT NULL REFERENCES patients(id),
  total      INTEGER NOT NULL CHECK (total >= 0),
  issued_at  INTEGER NOT NULL,
  issued_by  INTEGER REFERENCES staff(id)
);
CREATE INDEX invoices_time ON invoices(issued_at);
CREATE TABLE charges (
  id          INTEGER PRIMARY KEY,
  patient_id  INTEGER NOT NULL REFERENCES patients(id),
  category    TEXT NOT NULL CHECK (category IN ('consultation','emergency','ward','medicine','lab','operation')),
  description TEXT NOT NULL,
  quantity    INTEGER NOT NULL CHECK (quantity > 0),
  unit_price  INTEGER NOT NULL CHECK (unit_price >= 0),
  charged_at  INTEGER NOT NULL,
  source_id   INTEGER NOT NULL, -- the visit, admission, prescription, order or operation
  invoice_id  INTEGER REFERENCES invoices(id),
  void_reason TEXT NOT NULL DEFAULT ''
);
CREATE INDEX charges_open ON charges(patient_id) WHERE invoice_id IS NULL AND void_reason = '';
CREATE INDEX charges_invoice ON charges(invoice_id);
-- Care is charged once. A stay has one charge per ward visited.
CREATE UNIQUE INDEX charges_once ON charges(category, source_id) WHERE category <> 'ward';
CREATE TABLE claims (
  id            INTEGER PRIMARY KEY,
  invoice_id    INTEGER NOT NULL REFERENCES invoices(id),
  insurer       TEXT NOT NULL,
  policy_number TEXT NOT NULL,
  amount        INTEGER NOT NULL CHECK (amount > 0),
  approved      INTEGER NOT NULL DEFAULT 0 CHECK (approved <= amount),
  state         TEXT NOT NULL DEFAULT 'submitted' CHECK (state IN ('submitted','approved','rejected','paid')),
  reason        TEXT NOT NULL DEFAULT '',
  submitted_at  INTEGER NOT NULL,
  decided_at    INTEGER
);
CREATE UNIQUE INDEX claims_one_per_invoice ON claims(invoice_id) WHERE state <> 'rejected';
CREATE TABLE payments (
  id         INTEGER PRIMARY KEY,
  invoice_id INTEGER NOT NULL REFERENCES invoices(id),
  amount     INTEGER NOT NULL CHECK (amount > 0),
  method     TEXT NOT NULL CHECK (method IN ('cash','card','transfer','insurer')),
  paid_at    INTEGER NOT NULL,
  taken_by   INTEGER REFERENCES staff(id)
);
CREATE INDEX payments_invoice ON payments(invoice_id);
CREATE TRIGGER payments_within_total BEFORE INSERT ON payments WHEN
  NEW.amount + (SELECT COALESCE(SUM(amount),0) FROM payments WHERE invoice_id = NEW.invoice_id) > (SELECT total FROM invoices WHERE id = NEW.invoice_id)
BEGIN SELECT RAISE(ABORT, 'payment exceeds the invoice'); END;

CREATE TABLE shifts (
  staff_id INTEGER NOT NULL REFERENCES staff(id),
  day      TEXT NOT NULL,
  period   TEXT NOT NULL CHECK (period IN ('early','late','night')),
  PRIMARY KEY (staff_id, day)
);
CREATE INDEX shifts_day ON shifts(day);
