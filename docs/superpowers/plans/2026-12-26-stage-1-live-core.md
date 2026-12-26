# Stage 1: Live Core Implementation Plan

**Goal:** a running hospital system covering register, triage, admit, monitor, alert, transfer and discharge, live across browsers.

**Architecture:** pure hospital rules in small packages; `internal/store` runs them inside SQLite transactions, writes the audit entry in the same transaction and announces the changed topic after commit; `internal/api` checks permissions and serves JSON; React re-fetches a topic when it is announced.

**Tech stack:** Go 1.27, modernc.org/sqlite, golang.org/x/crypto, React, TypeScript, Vite, Vitest.

**Spec:** `docs/superpowers/specs/2026-12-26-hospital-management-design.md`

**Execution:** in one session, in task order, one commit per task.

## Global constraints

- No C compiler: SQLite must be the pure Go driver. Race detection runs in CI.
- Listens on 127.0.0.1 by default. No default accounts outside demo mode.
- Announcements carry a topic name only, never patient data.
- Times are stored as Unix milliseconds; the store takes its clock as a function.

## Review focus

1. A staff member is deactivated while their screen is open: the live connection ends and requests fail.
2. A patient is discharged with an open alert: the alert closes.
3. A reservation expires as the nurse confirms arrival: arrival is refused and the bed is not left stuck.
4. A vitals form is submitted with a missing value: rejected, not scored as zero.
5. The server restarts during an unacknowledged alert: escalation continues from the original time.

## Tasks

- [ ] **1. Rules.** `vitals.Score(Reading) Result`, `vitals.Validate`, `alert.Next(*State, Severity, score, now)`, `alert.Level(State, now)`, `queue.Less`, `queue.TargetWait`, `auth.Can(Role, Permission)`, `auth.HashPassword/CheckPassword`, `auth.Limiter`. Tests: every NEWS2 boundary; raise, worsen, acknowledge, escalate, close; triage order.
- [ ] **2. Store.** Schema, transactions, audit, staff and sessions, patients, tokens, emergency, beds, admissions, vitals, alerts, dashboard. Tests: simultaneous bed and call-next races; one-step transfer; reservation expiry; review focus 2, 3 and 5.
- [ ] **3. Live and API.** `live.Hub`, route table with one permission per route, sessions, security headers. Tests: every route against every role; change reaches another session within one second; review focus 1 and 4.
- [ ] **4. Demo.** Seed data, simulator, `cmd/hms`.
- [ ] **5. React app.** Sign-in, dashboard, patients, outpatient queue, waiting-room screen, emergency, beds, monitoring, alerts, staff, audit. Tests: live connection, bed board, alerts.
- [ ] **6. Finish.** Browser check of the full journey in two sessions, README with screenshots, CI.
