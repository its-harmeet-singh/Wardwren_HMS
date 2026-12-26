import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { AlertBanner } from './AlertBanner'
import { LiveBadge } from './App'
import type { Alert, Bed, Profile } from './api'
import { LiveProvider, useLive } from './live'
import { Beds } from './pages/Beds'
import { SessionContext } from './session'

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

const me = (permissions: string[]): Profile => ({ id: 1, username: 'n', name: 'Nurse', role: 'nurse', wardId: 0, onDuty: true, active: true, mustChangePassword: false, permissions })
const show = (ui: React.ReactNode, permissions: string[] = []) => render(
  <MemoryRouter><SessionContext value={{ me: me(permissions), refresh: async () => {} }}><LiveProvider path="/api/events">{ui}</LiveProvider></SessionContext></MemoryRouter>)
const count = (key: string) => calls.filter((c) => c === key).length

test('reloads only for its own topic, and after reconnecting', async () => {
  replies['GET /api/x'] = 'hello'
  const Probe = () => <><LiveBadge /><p>{useLive<string>('/api/x', 'beds').data}</p></>
  show(<Probe />)
  await screen.findByText('hello')
  act(() => FakeSource.last.onopen())
  expect(screen.getByRole('status').textContent).toBe('● Live')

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
