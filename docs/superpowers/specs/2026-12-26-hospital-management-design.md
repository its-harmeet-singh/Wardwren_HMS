# Hospital Management System: design

Date: 2026-12-26
Status: approved 2026-12-26, with the frontend changed to React at the owner's request

Items marked **(call)** were chosen during the design, not requested by the owner.

## Intent

A portfolio project, in Go, that works like the system a real hospital runs:
it follows a patient from arrival to discharge, and shared screens update
live. It should look and read as professional work to someone reviewing the
owner's profile. There is no client and no real hospital.

## Goals

- A reviewer can start it with one command and see a busy, believable
  hospital within a minute.
- A change made by one user appears on other users' screens within one second.
- The code is organised, tested and documented well enough to discuss in an
  interview.

## Non-goals

- Real patient data, real medical devices, clinical certification.
- Several hospitals in one installation, or several servers.
- Real insurance or payment integrations, video calls, mobile apps.

## Anti-goals

It has failed, even if it runs, if:

- "live" screens need a refresh;
- two patients can end up in one bed;
- a role can reach data it should not by typing a URL;
- it is many shallow forms with no working patient journey.

## Approaches considered

| Approach | Trade-off |
|---|---|
| A. One Go program, SQLite, server-rendered pages | One command to run, one codebase. Limited to one server, and a plainer interface. |
| **Go API, SQLite, React (chosen by the owner)** | Richer interface and a familiar professional split, still one command to run because the built React app is embedded in the Go program. Two languages to maintain; limited to one server. |
| B. Go API, PostgreSQL, React | Closer to large commercial systems, but two codebases and Docker needed to run it. |
| C. A service per department | Scales furthest, but far more work and harder to debug. Too much for one hospital. |

Option A was recommended. The owner chose a Go backend, a React frontend and SQLite.

## Stages

Each stage ends with something that runs. Stages 2 and 3 get their own design
before they are built.

1. **Live core** (this document): logins, patients, outpatient queue, emergency
   triage, beds and admissions, vitals, alerts, dashboard, audit log.
2. **Clinical care:** appointments, consultations, diagnoses, prescriptions,
   lab orders and results, pharmacy stock, medication schedule, nursing notes.
3. **Operations:** operating theatre schedule, discharge summary, billing,
   insurance claim status, shift planning, reports.

## Stage 1 behaviour

### Roles

| Role | Can do |
|---|---|
| Admin | Manage staff, wards and beds; view dashboard and audit log. No clinical actions. |
| Reception | Register and edit patients, issue outpatient tokens, view bed availability |
| Nurse | Triage, assign beds, transfer, mark beds clean, record vitals, acknowledge alerts |
| Doctor | Call next patient, admit, discharge, view vitals, acknowledge alerts |

Permissions are checked on the server for every request and live connection.
Staff switch themselves on or off duty; full shift planning is stage 3.

### Patients

- Each patient gets a permanent ID such as `HMS-000123`.
- Record: name, date of birth, sex, phone, address, blood group, allergies,
  emergency contact.
- Search by ID, name or phone.
- Registration warns when name and date of birth match an existing patient, and
  lets the user continue. An unidentified emergency patient can be registered
  with a placeholder name and completed later.

### Outpatient queue

- Reception issues a numbered token for a department. Numbers restart daily.
- States: waiting, called, in consultation, done, or no-show.
- "Call next" gives each patient to exactly one doctor, even when two doctors
  press it together.
- A waiting-room screen shows token numbers only, never names.

### Emergency triage

- An arrival joins as "awaiting triage", above triaged patients of levels 3-5.
- A nurse assigns level 1 to 5. Target waits are 0, 10, 60, 120 and 240
  minutes **(call)**.
- Order: level, then arrival time. Patients past their target are highlighted.
- Leaving the queue: admitted, treated and discharged, or left without being
  seen.

### Beds and admissions

- Bed states: free, reserved, occupied, cleaning, out of service.
- A doctor requests admission to a ward; a nurse assigns the bed.
- A reservation lapses after 30 minutes if unused **(call)**.
- Transfer moves the patient in one step: the new bed becomes occupied and the
  old one goes to cleaning, or nothing changes.
- Discharge ends the admission and sends the bed to cleaning. A nurse marks it
  free.
- The database itself enforces one active admission per bed and one per patient.
  The loser of a race sees "This bed was just taken" and an updated board.

### Vitals

- Readings: breathing rate, oxygen saturation, whether on extra oxygen, systolic
  and diastolic pressure, pulse, consciousness, temperature.
- Entered by a nurse or produced by the simulator. The source is stored and
  shown.
- Every full set is scored with NEWS2, the early-warning score published by the
  UK Royal College of Physicians **(call)**, using oxygen scale 1 only.
- Implausible values, such as oxygen above 100%, are rejected.

| Measure | 3 | 2 | 1 | 0 | 1 | 2 | 3 |
|---|---|---|---|---|---|---|---|
| Breaths/min | ≤8 | | 9-11 | 12-20 | | 21-24 | ≥25 |
| Oxygen % | ≤91 | 92-93 | 94-95 | ≥96 | | | |
| Extra oxygen | | yes | | no | | | |
| Systolic | ≤90 | 91-100 | 101-110 | 111-219 | | | ≥220 |
| Pulse | ≤40 | | 41-50 | 51-90 | 91-110 | 111-130 | ≥131 |
| Consciousness | | | | alert | | | not alert |
| Temp °C | ≤35.0 | | 35.1-36.0 | 36.1-38.0 | 38.1-39.0 | ≥39.1 | |

This table must be checked against the published source during the build.

### Alerts

- Score 5-6, or any single measure scoring 3: urgent. Score 7 or more: critical.
- One open alert per patient. Worse readings raise its severity instead of
  adding duplicates.
- Sent to on-duty nurses of that ward. Unacknowledged after 2 minutes, it also
  goes to on-duty doctors; after 5 minutes, it is flagged on the dashboard
  **(call)**.
- Acknowledging records who and when. The alert closes when two readings in a
  row are back below the threshold. If an acknowledged alert rises from urgent to
  critical, it must be acknowledged again.
- Escalation timing is worked out from stored times, so a restart loses nothing.

### Dashboard

Occupancy by ward, patients waiting and longest wait, emergency patients by
level, open alerts by severity, staff on duty, today's admissions and
discharges.

```
+--------------------------------------------------------------+
| Occupancy 78%  | Waiting 14  | Alerts 3 (1 critical) | Live o |
+---------------------------+----------------------------------+
| WARDS                     | EMERGENCY                        |
| General   18/24 ########- | L1  1   L2  3   L3  6   L4  4    |
| ICU        9/10 ######### | Longest wait 42 min (L3)         |
| Maternity  7/12 #####---- | Past target: 2                   |
+---------------------------+----------------------------------+
| ALERTS                                                       |
| CRITICAL  ICU-04   score 9   unacknowledged 3 min            |
| URGENT    GEN-11   score 5   acknowledged by Nurse Rao       |
+--------------------------------------------------------------+
```

### Audit log

Records sign-ins, failed sign-ins, every change, and every opening of a patient
record: who, what, which record, when. The application offers no way to edit or
delete entries.

## How it works

- **Backend:** Go standard library web server exposing a JSON API under `/api`.
  Few dependencies, each easy to justify.
- **Frontend:** React with TypeScript, built by Vite **(call)**. The build is
  embedded in the Go program. In development, Vite runs separately and forwards
  `/api` to Go.
- **SQLite** through `modernc.org/sqlite`, which needs no C compiler. Migrations
  are numbered SQL files built into the program.
- **Live updates by server-sent events:** the browser holds one connection open.
  After a change is saved, the server announces which screen changed and the
  React app re-fetches that data through the normal permission checks. No patient
  data travels in the announcement.
- **Reconnecting:** the browser retries automatically and reloads its live panels.
  A visible indicator shows "Live" or "Reconnecting", so stale data is never
  mistaken for current data.
- **Slow browsers** are disconnected and resync; they cannot hold up others.
- **Interface:** hand-written CSS. Clean clinical look, usable by keyboard, and never colour alone to show
  severity.

```
cmd/hms            starts the program
internal/auth      logins, sessions, permissions
internal/patient   records and search
internal/queue     outpatient tokens and emergency triage
internal/bed       wards, beds, admissions
internal/vitals    readings and scoring
internal/alert     raising, acknowledging, escalating
internal/live      announcing changes to browsers
internal/audit     audit log
internal/simulator demo activity
internal/store     database access and migrations
internal/api       JSON handlers and permission checks
web/               React app
```

Hospital rules do not depend on web or database code, so they can be tested
alone and the database could be replaced later.

### Security

- Passwords hashed with Argon2id. Session tokens are random and stored hashed.
- Cookies are HttpOnly and SameSite; Secure when served over HTTPS.
- Cross-site request protection, sign-in rate limiting, parameterised SQL,
  React's automatic escaping, strict content security policy.
- Listens on this computer only by default.

### Demo mode

`go run ./cmd/hms --demo` creates made-up wards, staff and patients, starts the
simulator, and shows the demo logins on the sign-in page. It uses a separate
database file. Without `--demo` there are no default accounts: the first run
creates an admin and prints a one-time password.

The simulator uses the same code paths as real users. It occasionally makes a
patient deteriorate so alerts can be seen working.

## Constraints

- Developed on Windows 11 with Go 1.27.5; no C compiler installed.
- Go's race detector needs a C compiler, so it runs in CI, not locally.
- Windows Smart App Control sometimes blocks freshly built programs. Rerunning
  has worked so far. The setting is not to be changed as part of this project.

## Testing

Tests are written before the code they cover.

- NEWS2: every boundary in the table.
- Many simultaneous attempts on one bed: exactly one succeeds. Same for "call
  next".
- Permissions: every route against every role.
- Alerts: raising, worsening, acknowledging, escalating and closing, using a
  controllable clock.
- Live updates: one session's change reaches another within one second.
- Frontend: component tests for the live connection, bed board and alerts.
- CI on GitHub Actions: formatting, vet, staticcheck, Go tests with race
  detection, TypeScript checks, frontend tests and build.

## Done when

- All tests pass and the full journey works in a browser: register, triage,
  admit, deteriorate, alert, acknowledge, transfer, discharge.
- Two browsers with different roles show each other's changes live.
- The README has screenshots, an architecture diagram, how to run it, and a
  clear statement that it is a demonstration and not for clinical use.

## Settled during the build

- Automatic readings are not repeated in the audit log: each already stores its
  source and time, and they would bury the entries about people.
- Because live screens reload often, one person viewing one record is logged at
  most once every 10 minutes.
- Demo data is recreated on every start, so it stays small and predictable.
- New staff and the first admin must replace their temporary password.
- A Dockerfile was added because Windows Smart App Control can block programs
  that have just been compiled.

## Left to the builder

Exact schema, API paths, page layout details, visual styling, demo data and simulator
tuning.
