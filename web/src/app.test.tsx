import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { AlertBanner } from './AlertBanner'
import { LiveBadge } from './App'
import type { Alert, Bed, Dose, Medicine, Operation, Patient, Profile } from './api'
import { LiveProvider, useLive } from './live'
import { Beds } from './pages/Beds'
import { PrescribeForm } from './pages/ChartTabs'
import { MedicationRound } from './pages/MedicationRound'
import { monday } from './pages/Shifts'
import { StartForm } from './pages/Theatre'
import { SessionContext } from './session'
import { cents, clock, dayOf, momentOf, setHospitalClock } from './ui'

class FakeSource {
  static readonly CLOSED = 2
  static last: FakeSource
  readyState = 1
  onopen = () => {}
  onerror = () => {}
  onmessage = (_: { data: string }) => {}
  constructor(readonly url: string) { FakeSource.last = this }
  close() {}
}

type Reply = unknown | ((body: unknown) => [number, unknown])
let replies: Record<string, Reply>
let calls: string[]

beforeEach(() => {
  // jsdom has no showModal, and a closed dialog cannot take focus.
  HTMLDialogElement.prototype.showModal = function () { this.open = true }
  replies = {}
  calls = []
  vi.stubGlobal('EventSource', FakeSource)
  vi.stubGlobal('fetch', async (path: string, init: RequestInit) => {
    const key = `${init.method} ${path}`
    calls.push(key)
    const r = replies[key]
    const [status, body] = typeof r === 'function' ? r(JSON.parse(String(init.body ?? 'null'))) : r === undefined ? [404, { error: 'missing' }] : [200, r]
    return new Response(status === 204 ? null : JSON.stringify(body), { status })
  })
})
afterEach(() => { cleanup(); vi.unstubAllGlobals() })

const me = (permissions: string[]): Profile => ({ id: 1, username: 'n', name: 'Nurse', role: 'nurse', wardId: 0, onDuty: true, active: true, mustChangePassword: false, permissions, utcOffset: 0 })
const show = (ui: React.ReactNode, permissions: string[] = []) => render(
  <MemoryRouter><SessionContext value={{ me: me(permissions), refresh: async () => {} }}><LiveProvider path="/api/events">{ui}</LiveProvider></SessionContext></MemoryRouter>)
const count = (key: string) => calls.filter((c) => c === key).length

test('reloads only for its own topic, and after reconnecting', async () => {
  replies['GET /api/x'] = 'hello'
  const Probe = () => <><LiveBadge /><p>{useLive<string>('/api/x', 'beds').data}</p></>
  show(<Probe />)
  await screen.findByText('hello')
  act(() => FakeSource.last.onopen())
  expect(screen.getByRole('status').textContent).toBe('Live')

  replies['GET /api/x'] = 'changed'
  act(() => FakeSource.last.onmessage({ data: 'queue' }))
  await new Promise((r) => setTimeout(r, 250))
  expect(count('GET /api/x')).toBe(1)
  act(() => FakeSource.last.onmessage({ data: 'beds' }))
  await screen.findByText('changed')

  replies['GET /api/x'] = 'missed while away'
  act(() => FakeSource.last.onerror())
  expect(screen.getByRole('status').textContent).toContain('out of date')
  act(() => FakeSource.last.onopen())
  await screen.findByText('missed while away')
})

test('losing a race for a bed explains why and updates the list', async () => {
  const user = userEvent.setup()
  const beds: Bed[] = [{ id: 1, code: 'GEN-01', wardId: 1, state: 'free' }, { id: 2, code: 'GEN-02', wardId: 1, state: 'free' }]
  replies['GET /api/wards'] = [{ id: 1, name: 'General', code: 'GEN' }]
  replies['GET /api/beds'] = beds
  replies['GET /api/admissions'] = [{ id: 7, state: 'requested', patientId: 3, patient: 'Asha', mrn: '', allergies: '', wardId: 1, ward: 'General', bed: '', reason: 'x', requestedAt: 0, reservedUntil: 0, admittedAt: 0 }]
  replies['POST /api/admissions/7/reserve'] = () => [409, { error: 'This bed was just taken' }]
  show(<Beds />, ['admission.view', 'bed.assign'])
  await user.click(await screen.findByText('Assign bed'))
  await user.click(screen.getByText('Reserve bed'))
  await screen.findByText('This bed was just taken')

  replies['GET /api/beds'] = [{ ...beds[0], state: 'reserved' }, beds[1]]
  act(() => FakeSource.last.onmessage({ data: 'beds' }))
  await waitFor(() => expect(screen.queryByRole('option', { name: 'GEN-01', hidden: true })).toBeNull())
  expect(screen.getByRole('option', { name: 'GEN-02', hidden: true })).toBeTruthy()
  expect(screen.getByText('This bed was just taken')).toBeTruthy()
})

test('banner shows only alerts meant for this person and clears once answered', async () => {
  const user = userEvent.setup()
  const alert = (id: number, patient: string, forMe: boolean): Alert => ({ id, admissionId: id, patientId: id, patient, ward: 'ICU', bed: `ICU-0${id}`, severity: 2, status: 'open', score: 9, raisedAt: Date.now(), acknowledgedBy: '', level: 0, forMe })
  replies['GET /api/alerts'] = [alert(1, 'Asha', true), alert(2, 'Rohan', false)]
  replies['POST /api/alerts/1/ack'] = () => { replies['GET /api/alerts'] = []; return [204, null] }
  show(<AlertBanner />)
  await screen.findByText('Asha')
  expect(screen.queryByText('Rohan')).toBeNull()
  await user.click(screen.getByText('Acknowledge'))
  await waitFor(() => expect(screen.queryByText('Asha')).toBeNull())
})

test('an allergy stops a prescription until a reason is given, and keeps what was entered', async () => {
  const user = userEvent.setup()
  const medicine: Medicine = { id: 4, name: 'Amoxicillin', strength: '500 mg', form: 'capsule', allergens: 'penicillin', reorderLevel: 1, stock: 100, batches: [] }
  const sent: Record<string, unknown>[] = []
  replies['GET /api/medicines'] = [medicine]
  replies['POST /api/patients/3/prescriptions'] = (body: unknown) => {
    sent.push(body as Record<string, unknown>)
    return sent.length === 1 ? [409, { error: 'Allergy warning', code: 'allergy' }] : [200, { id: 1 }]
  }
  const closed = vi.fn()
  show(<PrescribeForm patient={{ id: 3, name: 'Asha', allergies: 'Penicillin' } as Patient} onClose={closed} />)
  await screen.findByRole('option', { name: /Amoxicillin/, hidden: true })
  await user.selectOptions(screen.getByLabelText('Medicine'), '4')
  await user.type(screen.getByLabelText(/Instructions/), 'With food')
  await user.click(screen.getByText('Prescribe'))
  await user.type(await screen.findByLabelText(/Reason for prescribing/), 'Tolerated before')
  await user.click(screen.getByText('Prescribe despite allergy'))
  await waitFor(() => expect(closed).toHaveBeenCalled())
  expect(sent[1]).toMatchObject({ medicineId: 4, timesPerDay: 3, instructions: 'With food', overrideReason: 'Tolerated before' })
})

test('medication round separates overdue, due and later doses', async () => {
  const dose = (id: number, patient: string, minutes: number): Dose => ({ id, patientId: id, patient, allergies: '', wardId: 1, bed: 'GEN-01', medicine: 'X', unitsPerDose: 1, instructions: '', overrideReason: '', dueAt: Date.now() + minutes * 60_000, state: 'due', recordedAt: 0, recordedBy: '', reason: '' })
  replies['GET /api/wards'] = []
  replies['GET /api/doses'] = [dose(1, 'Asha', -90), dose(2, 'Rohan', 10), dose(3, 'Meera', 200)]
  show(<MedicationRound />, ['dose.give'])
  await screen.findByText('Asha')
  expect(screen.getByText(/Overdue \(1\)/)).toBeTruthy()
  expect(screen.getByText('Due now (1)')).toBeTruthy()
  expect(screen.getByText(/Next 12 hours \(1\)/)).toBeTruthy()
  expect(screen.getAllByText('Given')).toHaveLength(2) // a later dose cannot be given yet
})

test('times follow the hospital clock, not the browser', () => {
  const at = Date.UTC(2026, 11, 26, 20, 30)
  for (const [offset, time, day] of [[0, '20:30', '2026-12-26'], [330, '02:00', '2026-12-27'], [-600, '10:30', '2026-12-26']] as const) {
    setHospitalClock(offset)
    // Only today's offset is known, so compare in the same season as now.
    const now = new Date(), shift = (now.getTimezoneOffset() - new Date(at).getTimezoneOffset()) * 60_000
    expect(clock(at - shift)).toBe(time)
    expect(dayOf(at - shift)).toBe(day)
    expect(momentOf(day, Number(time.slice(0, 2)), Number(time.slice(3)))).toBe(at - shift)
  }
})

test('an operation starts only after all three safety checks', async () => {
  const user = userEvent.setup()
  const sent: unknown[] = []
  replies['POST /api/operations/7/start'] = (body: unknown) => { sent.push(body); return [204, null] }
  const closed = vi.fn()
  show(<StartForm operation={{ id: 7, procedure: 'Hernia repair', patient: 'Asha', mrn: 'HMS-000003', allergies: '' } as Operation} onClose={closed} />)
  const start = screen.getByRole<HTMLButtonElement>('button', { name: 'Start operation' })
  await user.click(screen.getByLabelText('Patient identity confirmed'))
  await user.click(screen.getByLabelText('Consent signed'))
  expect(start.disabled).toBe(true)
  await user.click(screen.getByLabelText('Operation and site confirmed'))
  await user.click(start)
  await waitFor(() => expect(closed).toHaveBeenCalled())
  expect(sent).toEqual([{ identity: true, consent: true, site: true }])
})

test('money is sent in whole cents, and weeks start on Monday', () => {
  expect(['19.99', '0.29', '1150', '4.35'].map(cents)).toEqual([1999, 29, 115000, 435])
  expect(['2026-12-28', '2027-01-03', '2026-12-26'].map(monday)).toEqual(['2026-12-28', '2026-12-28', '2026-12-21'])
})
