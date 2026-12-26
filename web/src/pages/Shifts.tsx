import { useState } from 'react'
import { put, type Period, type Roster, type Shift } from '../api'
import { useLive } from '../live'
import { DayPicker, Empty, ErrorNote, Loaded, Notice, Page, Table, addDays, dayOf, longDate, useAction } from '../ui'

const periods: Record<Period, { name: string; hours: string }> = {
  early: { name: 'Early', hours: '07:00 to 15:00' }, late: { name: 'Late', hours: '15:00 to 23:00' }, night: { name: 'Night', hours: '23:00 to 07:00' },
}
const kinds = Object.keys(periods) as Period[]

/** The Monday of a day's week. */
export function monday(day: string) {
  const [y = 0, m = 1, d = 1] = day.split('-').map(Number)
  return addDays(day, -((new Date(y, m - 1, d).getDay() + 6) % 7))
}
const short = (day: string) => { const [y = 0, m = 1, d = 1] = day.split('-').map(Number); return new Date(y, m - 1, d).toLocaleDateString([], { weekday: 'short', day: 'numeric' }) }

export function Shifts() {
  const [week, setWeek] = useState(() => monday(dayOf(Date.now())))
  const from = useLive<Roster>(`/api/shifts?from=${week}`, 'shifts', 'staff')
  const action = useAction()
  const today = dayOf(Date.now())
  const days = Array.from({ length: 7 }, (_, i) => addDays(week, i))
  const set = (staffId: number, day: string, period: string) => action.run(async () => {
    try { await put('/api/shifts', { staffId, day, period }) } finally { await from.reload() }
  })
  return (
    <Page title="Shift plan" about={`Week of ${longDate(week)}`} actions={<DayPicker day={week} step={7} onChange={(d) => setWeek(monday(d))} />}>
      <ErrorNote>{action.error}</ErrorNote>
      <Loaded from={from}>{(r) => {
        const at = (staffId: number, day: string) => r.shifts.find((s) => s.staffId === staffId && s.day === day)?.period ?? ''
        const gaps = days.filter((d) => d >= today).map((day) => ({
          day, missing: kinds.flatMap((p) => (['doctor', 'nurse'] as const).filter((role) => !r.staff.some((s) => s.role === role && at(s.id, day) === p)).map((role) => `${role} on ${p}`)),
        })).filter((g) => g.missing.length > 0)
        return (
          <>
            {gaps.length > 0 ? (
              <Notice><strong>Shifts without cover</strong><ul>{gaps.map((g) => <li key={g.day}>{short(g.day)}: no {g.missing.join(', no ')}</li>)}</ul></Notice>
            ) : week >= today && <p className="muted">Every shift this week has a doctor and a nurse.</p>}
            <div className="table roster" tabIndex={0} role="region" aria-label="Shift plan"><table>
              <thead><tr><th scope="col">Staff</th>{days.map((d) => <th scope="col" key={d} className={d === today ? 'today' : ''}>{short(d)}</th>)}</tr></thead>
              <tbody>{r.staff.map((s) => (
                <tr key={s.id}><th scope="row">{s.name}<br /><small className="cap">{s.role}</small></th>
                  {days.map((d) => (
                    <td key={d}><select className={`is-${at(s.id, d)}`} aria-label={`${s.name}, ${short(d)}`} value={at(s.id, d)} disabled={d < today || action.busy} onChange={(e) => set(s.id, d, e.target.value)}>
                      <option value="">Off</option>{kinds.map((p) => <option key={p} value={p}>{periods[p].name}</option>)}
                    </select></td>
                  ))}</tr>
              ))}</tbody>
            </table></div>
            <small>{kinds.map((p) => `${periods[p].name} ${periods[p].hours}`).join(', ')}. Everyone needs 11 hours of rest between shifts.</small>
          </>
        )
      }}</Loaded>
    </Page>
  )
}

export function MyShifts() {
  const from = useLive<Shift[]>('/api/me/shifts', 'shifts')
  return (
    <Page title="My shifts" about="The next four weeks">
      <Loaded from={from}>{(list) => list.length === 0 ? <Empty>You have no planned shifts. An admin plans them.</Empty> : (
        <Table head={['Day', 'Shift', 'Hours']}>{list.map((s) => (
          <tr key={s.day} className={s.day === dayOf(Date.now()) ? 'highlight' : ''}><td>{longDate(s.day)}</td><td><strong>{periods[s.period].name}</strong></td><td className="num">{periods[s.period].hours}</td></tr>
        ))}</Table>
      )}</Loaded>
    </Page>
  )
}
