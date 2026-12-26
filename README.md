# Hospital Management System

[![Go](https://img.shields.io/badge/Go-1.27-00ADD8)](go.mod) [![React](https://img.shields.io/badge/React-19-149ECA)](web/package.json)

A live hospital system with a Go backend, a React frontend and SQLite. It follows
a patient from arrival to discharge, and every screen updates by itself within a
second of someone making a change.

> **Demonstration project. Not for clinical use.** All patients are made up.

![Dashboard](docs/images/dashboard.png)

| Bed board | Emergency queue |
|---|---|
| ![Beds](docs/images/beds.png) | ![Emergency](docs/images/emergency.png) |
| **Patient vitals** | **Waiting-room screen** |
| ![Vitals](docs/images/vitals.png) | ![Waiting room](docs/images/waiting-room.png) |

## Run it

```bash
go run ./cmd/hms --demo
```

Or with Docker:

```bash
docker build -t hms .
docker run --rm -p 127.0.0.1:8080:8080 hms
```

Open <http://127.0.0.1:8080> and pick a demo account. Sign in as two roles in
different browsers, or one in a private window, to watch changes arrive live.

Demo mode starts a simulated hospital: patients arrive, doctors call them in, and
now and then someone deteriorates and raises an alert. Its data is reset on every
start. Without `--demo` the system starts empty, keeps its data in `hms.db`, and
prints a one-time admin password on the first run.

**Windows:** Smart App Control may block programs you have just compiled ("An
Application Control policy has blocked this file"). Run the command again, or use
Docker.

## What it does

- **Emergency triage:** five urgency levels with target waits. Overdue patients are flagged.
- **Outpatient queue:** numbered tokens, "call next", and a public screen that never shows names.
- **Bed board:** reserve, admit, transfer, clean and discharge. Unused reservations expire.
- **Vitals:** every reading is scored with [NEWS2](https://www.rcp.ac.uk/resources/national-early-warning-score-news-2/), the UK's early-warning score (oxygen scale 1 only).
- **Alerts:** go to the ward's nurses, then to doctors after 2 minutes without an answer, then to the dashboard after 5.
- **Roles and audit log:** admin, reception, nurse and doctor each see only what they need, and the log records who viewed or changed what.

## How it works

```mermaid
flowchart LR
  subgraph Browser
    R[React app]
  end
  subgraph "One Go program"
    A[API<br/>sessions, permissions] --> S[Store<br/>transactions, audit]
    S --> D[Hospital rules<br/>NEWS2, triage, alerts]
    S -- after commit --> H[Live hub]
    M[Simulator<br/>demo only] --> S
  end
  R -- JSON --> A
  H -- "topic names (server-sent events)" --> R
  S --> Q[(SQLite)]
```

- **Live updates carry no patient data.** The server announces only a topic such as
  `beds`. Each browser then re-fetches through the normal API, so permission checks
  apply every time and a missed message cannot leave wrong data behind.
- **Two people cannot get the same bed.** Each change is one transaction, and a
  partial unique index makes the database itself refuse a second patient. A test
  sends 20 simultaneous requests for one bed and checks that exactly one wins.
- **Audit entries share the transaction** with the change they describe, so neither
  can exist without the other. Database triggers refuse edits and deletions.
- **Escalation survives a restart,** because it is worked out from stored times and
  not from timers in memory.
- **Security:** Argon2id passwords, hashed session tokens, HttpOnly and SameSite
  cookies, cross-site request checks, sign-in limits and a strict content security
  policy. Use `--secure-cookies` behind HTTPS.

| Folder | Contents |
|---|---|
| `cmd/hms` | Starts the program |
| `internal/vitals`, `alert`, `queue` | Hospital rules, with no database or web code |
| `internal/store` | Database access and migrations |
| `internal/api`, `live`, `auth` | API, live connection, permissions |
| `internal/simulator` | Demo hospital |
| `web` | React app. The built files in `web/dist` are committed so that Go alone can run the project |

## Develop

```bash
go run ./cmd/hms --demo      # API on :8080
cd web && npm install && npm run dev   # app on :5173 with instant reload
```

```bash
go test ./...                # add -race if you have a C compiler
cd web && npm test && npm run build
```

One test signs in as every role and tries every API route, so a new route with the
wrong permission fails the build.

## Limits and next steps

It runs one hospital on one server. Planned next: consultations, prescriptions, lab
and pharmacy, then operating theatres, billing and reports.
