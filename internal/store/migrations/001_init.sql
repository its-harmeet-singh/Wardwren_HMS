-- Times are Unix milliseconds.
CREATE TABLE wards (
  id   INTEGER PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  code TEXT NOT NULL UNIQUE
);

CREATE TABLE staff (
  id            INTEGER PRIMARY KEY,
  username      TEXT NOT NULL UNIQUE COLLATE NOCASE,
  name          TEXT NOT NULL,
  role          TEXT NOT NULL CHECK (role IN ('admin','reception','nurse','doctor')),
  ward_id       INTEGER REFERENCES wards(id),
  password_hash TEXT NOT NULL,
  must_change   INTEGER NOT NULL DEFAULT 0,
  on_duty       INTEGER NOT NULL DEFAULT 0,
  active        INTEGER NOT NULL DEFAULT 1,
  created_at    INTEGER NOT NULL
);

CREATE TABLE sessions (
  token_hash TEXT PRIMARY KEY,
  staff_id   INTEGER NOT NULL REFERENCES staff(id),
  expires_at INTEGER NOT NULL
);

CREATE TABLE patients (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  name              TEXT NOT NULL,
  dob               TEXT NOT NULL DEFAULT '',
  sex               TEXT NOT NULL CHECK (sex IN ('female','male','other','unknown')),
  phone             TEXT NOT NULL DEFAULT '',
  address           TEXT NOT NULL DEFAULT '',
  blood_group       TEXT NOT NULL DEFAULT '',
  allergies         TEXT NOT NULL DEFAULT '',
  emergency_contact TEXT NOT NULL DEFAULT '',
  provisional       INTEGER NOT NULL DEFAULT 0,
  created_at        INTEGER NOT NULL
);
CREATE INDEX patients_name ON patients(name COLLATE NOCASE);

CREATE TABLE departments (
  id   INTEGER PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  code TEXT NOT NULL UNIQUE
);
INSERT INTO departments(name, code) VALUES
  ('General Medicine','G'), ('Paediatrics','P'), ('Orthopaedics','O'), ('Cardiology','C');

CREATE TABLE tokens (
  id            INTEGER PRIMARY KEY,
  department_id INTEGER NOT NULL REFERENCES departments(id),
  patient_id    INTEGER NOT NULL REFERENCES patients(id),
  number        INTEGER NOT NULL,
  day           TEXT NOT NULL,
  state         TEXT NOT NULL DEFAULT 'waiting'
                CHECK (state IN ('waiting','called','in_consultation','done','no_show')),
  doctor_id     INTEGER REFERENCES staff(id),
  issued_at     INTEGER NOT NULL,
  called_at     INTEGER,
  closed_at     INTEGER,
  UNIQUE (department_id, day, number)
);
CREATE UNIQUE INDEX tokens_one_live ON tokens(patient_id, department_id, day)
  WHERE state IN ('waiting','called','in_consultation');

CREATE TABLE emergency (
  id         INTEGER PRIMARY KEY,
  patient_id INTEGER NOT NULL REFERENCES patients(id),
  complaint  TEXT NOT NULL,
  level      INTEGER CHECK (level BETWEEN 1 AND 5),
  state      TEXT NOT NULL DEFAULT 'waiting' CHECK (state IN ('waiting','admitted','treated','left')),
  arrived_at INTEGER NOT NULL,
  triaged_at INTEGER,
  closed_at  INTEGER
);
CREATE UNIQUE INDEX emergency_one_live ON emergency(patient_id) WHERE state = 'waiting';

CREATE TABLE beds (
  id      INTEGER PRIMARY KEY,
  ward_id INTEGER NOT NULL REFERENCES wards(id),
  code    TEXT NOT NULL UNIQUE,
  state   TEXT NOT NULL DEFAULT 'free'
          CHECK (state IN ('free','reserved','occupied','cleaning','out_of_service'))
);

CREATE TABLE admissions (
  id             INTEGER PRIMARY KEY,
  patient_id     INTEGER NOT NULL REFERENCES patients(id),
  ward_id        INTEGER NOT NULL REFERENCES wards(id),
  bed_id         INTEGER REFERENCES beds(id),
  state          TEXT NOT NULL CHECK (state IN ('requested','reserved','active','discharged','cancelled')),
  reason         TEXT NOT NULL,
  requested_by   INTEGER REFERENCES staff(id),
  requested_at   INTEGER NOT NULL,
  reserved_until INTEGER,
  admitted_at    INTEGER,
  discharged_at  INTEGER,
  CHECK (state NOT IN ('reserved','active') OR bed_id IS NOT NULL)
);
-- The database itself guarantees one patient per bed and one admission per patient.
CREATE UNIQUE INDEX admissions_one_per_bed ON admissions(bed_id) WHERE state IN ('reserved','active');
CREATE UNIQUE INDEX admissions_one_per_patient ON admissions(patient_id) WHERE state IN ('requested','reserved','active');

CREATE TABLE vitals (
  id            INTEGER PRIMARY KEY,
  admission_id  INTEGER NOT NULL REFERENCES admissions(id),
  taken_at      INTEGER NOT NULL,
  source        TEXT NOT NULL CHECK (source IN ('nurse','simulator')),
  recorded_by   INTEGER REFERENCES staff(id),
  resp_rate     INTEGER NOT NULL,
  spo2          INTEGER NOT NULL,
  on_oxygen     INTEGER NOT NULL,
  systolic      INTEGER NOT NULL,
  diastolic     INTEGER NOT NULL,
  pulse         INTEGER NOT NULL,
  consciousness TEXT NOT NULL,
  temperature   REAL NOT NULL,
  score         INTEGER NOT NULL,
  max_single    INTEGER NOT NULL
);
CREATE INDEX vitals_admission ON vitals(admission_id, id);

CREATE TABLE alerts (
  id              INTEGER PRIMARY KEY,
  admission_id    INTEGER NOT NULL REFERENCES admissions(id),
  severity        INTEGER NOT NULL,
  status          TEXT NOT NULL CHECK (status IN ('open','acknowledged','closed')),
  score           INTEGER NOT NULL,
  raised_at       INTEGER NOT NULL,
  normal_streak   INTEGER NOT NULL DEFAULT 0,
  acknowledged_by INTEGER REFERENCES staff(id),
  acknowledged_at INTEGER,
  closed_at       INTEGER
);
CREATE UNIQUE INDEX alerts_one_live ON alerts(admission_id) WHERE status <> 'closed';

CREATE TABLE audit (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  at         INTEGER NOT NULL,
  actor_id   INTEGER REFERENCES staff(id),
  actor_name TEXT NOT NULL,
  action     TEXT NOT NULL,
  entity     TEXT NOT NULL,
  entity_id  INTEGER,
  detail     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX audit_recent_views ON audit(action, entity_id, actor_id, at);
CREATE TRIGGER audit_no_update BEFORE UPDATE ON audit BEGIN SELECT RAISE(ABORT, 'audit entries cannot be changed'); END;
CREATE TRIGGER audit_no_delete BEFORE DELETE ON audit BEGIN SELECT RAISE(ABORT, 'audit entries cannot be deleted'); END;
