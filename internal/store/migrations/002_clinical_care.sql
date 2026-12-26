-- SQLite cannot change a CHECK constraint, so staff is rebuilt to allow the new
-- roles. Foreign keys are off during migrations and checked before commit.
CREATE TABLE staff_new (
  id            INTEGER PRIMARY KEY,
  username      TEXT NOT NULL UNIQUE COLLATE NOCASE,
  name          TEXT NOT NULL,
  role          TEXT NOT NULL CHECK (role IN ('admin','reception','nurse','doctor','lab','pharmacist')),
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

CREATE TABLE appointments (
  id            INTEGER PRIMARY KEY,
  patient_id    INTEGER NOT NULL REFERENCES patients(id),
  doctor_id     INTEGER NOT NULL REFERENCES staff(id),
  department_id INTEGER NOT NULL REFERENCES departments(id),
  starts_at     INTEGER NOT NULL,
  reason        TEXT NOT NULL,
  state         TEXT NOT NULL DEFAULT 'booked' CHECK (state IN ('booked','arrived','completed','missed','cancelled')),
  created_at    INTEGER NOT NULL
);
CREATE UNIQUE INDEX appointments_doctor_slot ON appointments(doctor_id, starts_at) WHERE state NOT IN ('cancelled','missed');
CREATE UNIQUE INDEX appointments_patient_slot ON appointments(patient_id, starts_at) WHERE state NOT IN ('cancelled','missed');
CREATE INDEX appointments_day ON appointments(starts_at);

ALTER TABLE tokens ADD COLUMN appointment_id INTEGER REFERENCES appointments(id);
ALTER TABLE tokens ADD COLUMN for_doctor_id INTEGER REFERENCES staff(id);

CREATE TABLE notes (
  id           INTEGER PRIMARY KEY,
  patient_id   INTEGER NOT NULL REFERENCES patients(id),
  author_id    INTEGER NOT NULL REFERENCES staff(id),
  kind         TEXT NOT NULL CHECK (kind IN ('consultation','nursing')),
  complaint    TEXT NOT NULL DEFAULT '',
  findings     TEXT NOT NULL,
  diagnosis    TEXT NOT NULL DEFAULT '',
  plan         TEXT NOT NULL DEFAULT '',
  written_at   INTEGER NOT NULL
);
CREATE INDEX notes_patient ON notes(patient_id, id);
CREATE TRIGGER notes_no_update BEFORE UPDATE ON notes BEGIN SELECT RAISE(ABORT, 'notes cannot be changed'); END;
CREATE TRIGGER notes_no_delete BEFORE DELETE ON notes BEGIN SELECT RAISE(ABORT, 'notes cannot be deleted'); END;

CREATE TABLE medicines (
  id            INTEGER PRIMARY KEY,
  name          TEXT NOT NULL,
  strength      TEXT NOT NULL,
  form          TEXT NOT NULL,
  allergens     TEXT NOT NULL DEFAULT '',
  reorder_level INTEGER NOT NULL CHECK (reorder_level >= 0),
  UNIQUE (name, strength, form)
);
CREATE TABLE batches (
  id          INTEGER PRIMARY KEY,
  medicine_id INTEGER NOT NULL REFERENCES medicines(id),
  number      TEXT NOT NULL,
  expires_on  TEXT NOT NULL,
  quantity    INTEGER NOT NULL CHECK (quantity >= 0),
  UNIQUE (medicine_id, number)
);

CREATE TABLE prescriptions (
  id              INTEGER PRIMARY KEY,
  patient_id      INTEGER NOT NULL REFERENCES patients(id),
  admission_id    INTEGER REFERENCES admissions(id),
  medicine_id     INTEGER NOT NULL REFERENCES medicines(id),
  doctor_id       INTEGER NOT NULL REFERENCES staff(id),
  units_per_dose  INTEGER NOT NULL,
  times_per_day   INTEGER NOT NULL,
  days            INTEGER NOT NULL,
  instructions    TEXT NOT NULL DEFAULT '',
  override_reason TEXT NOT NULL DEFAULT '',
  state           TEXT NOT NULL DEFAULT 'ordered' CHECK (state IN ('ordered','dispensed','finished','stopped')),
  ordered_at      INTEGER NOT NULL,
  dispensed_at    INTEGER,
  dispensed_by    INTEGER REFERENCES staff(id)
);
CREATE INDEX prescriptions_patient ON prescriptions(patient_id, id);
CREATE INDEX prescriptions_state ON prescriptions(state);

CREATE TABLE doses (
  id              INTEGER PRIMARY KEY,
  prescription_id INTEGER NOT NULL REFERENCES prescriptions(id),
  due_at          INTEGER NOT NULL,
  state           TEXT NOT NULL DEFAULT 'due' CHECK (state IN ('due','given','withheld','cancelled')),
  recorded_at     INTEGER,
  recorded_by     INTEGER REFERENCES staff(id),
  reason          TEXT NOT NULL DEFAULT ''
);
CREATE INDEX doses_prescription ON doses(prescription_id, state);
CREATE INDEX doses_due ON doses(state, due_at);

CREATE TABLE lab_tests (
  id            INTEGER PRIMARY KEY,
  name          TEXT NOT NULL UNIQUE,
  sample        TEXT NOT NULL,
  unit          TEXT NOT NULL,
  low           REAL NOT NULL,
  high          REAL NOT NULL,
  critical_low  REAL,
  critical_high REAL
);
-- Example adult ranges. A real laboratory must set its own.
INSERT INTO lab_tests(name,sample,unit,low,high,critical_low,critical_high) VALUES
  ('Haemoglobin','Blood','g/dL',12,17.5,7,20),
  ('White cell count','Blood','x10⁹/L',4,11,1.5,30),
  ('Platelets','Blood','x10⁹/L',150,400,50,1000),
  ('Sodium','Blood','mmol/L',135,145,120,160),
  ('Potassium','Blood','mmol/L',3.5,5.3,2.5,6.5),
  ('Creatinine','Blood','µmol/L',45,110,NULL,350),
  ('Glucose','Blood','mmol/L',4,7.8,2.5,25),
  ('C-reactive protein','Blood','mg/L',0,5,NULL,300),
  ('Troponin T (high sensitivity)','Blood','ng/L',0,14,NULL,52),
  ('Lactate','Blood','mmol/L',0.5,2,NULL,4);

CREATE TABLE lab_orders (
  id           INTEGER PRIMARY KEY,
  patient_id   INTEGER NOT NULL REFERENCES patients(id),
  test_id      INTEGER NOT NULL REFERENCES lab_tests(id),
  doctor_id    INTEGER NOT NULL REFERENCES staff(id),
  urgent       INTEGER NOT NULL,
  state        TEXT NOT NULL DEFAULT 'ordered' CHECK (state IN ('ordered','collected','resulted','cancelled')),
  ordered_at   INTEGER NOT NULL,
  collected_at INTEGER,
  collected_by INTEGER REFERENCES staff(id),
  resulted_at  INTEGER,
  resulted_by  INTEGER REFERENCES staff(id),
  value        REAL,
  flag         TEXT NOT NULL DEFAULT '',
  comment      TEXT NOT NULL DEFAULT '',
  seen_at      INTEGER,
  CHECK (state <> 'resulted' OR value IS NOT NULL)
);
CREATE INDEX lab_orders_patient ON lab_orders(patient_id, id);
CREATE INDEX lab_orders_state ON lab_orders(state);
CREATE UNIQUE INDEX lab_orders_one_open ON lab_orders(patient_id, test_id) WHERE state IN ('ordered','collected');
