import { Download } from 'lucide-react'
import { useState } from 'react'
import type { DayCount, Report } from '../api'
import { useLive } from '../live'
import { Empty, Loaded, Page, Panel, Segments, Table, addDays, dayOf, duration, money } from '../ui'
import { categories } from './Billing'

const columns: [Exclude<keyof DayCount, 'day'>, string][] = [
  ['outpatients', 'Outpatients'], ['emergency', 'Emergency arrivals'], ['admissions', 'Admissions'], ['operations', 'Operations'], ['billed', 'Invoiced'],
]
const show = (key: string, n: number) => (key === 'billed' ? money(n) : String(n))

function exportDays(days: DayCount[]) {
  const rows = [['Day', ...columns.map(([, name]) => name)], ...days.map((d) => [d.day, ...columns.map(([key]) => (key === 'billed' ? (d[key] / 100).toFixed(2) : d[key]))])]
  const link = document.createElement('a')
  link.href = URL.createObjectURL(new Blob([rows.map((r) => r.join(',')).join('\r\n')], { type: 'text/csv' }))
  link.download = `wardwren-${days[0]!.day}-to-${days[days.length - 1]!.day}.csv`
  link.click()
  URL.revokeObjectURL(link.href)
}

export function Reports() {
  const [range, setRange] = useState<'7' | '14' | '30' | '90'>('14')
  const to = dayOf(Date.now())
  const from = useLive<Report>(`/api/reports?from=${addDays(to, 1 - Number(range))}&to=${to}`)
  return (
    <Page title="Reports" about={`${addDays(to, 1 - Number(range))} to ${to}`} actions={<>
      <Segments label="Period" value={range} onChange={setRange} options={[['7', '7 days'], ['14', '14 days'], ['30', '30 days'], ['90', '90 days']]} />
      <button className="secondary" disabled={!from.data} onClick={() => from.data && exportDays(from.data.days)}><Download size={18} aria-hidden />Export CSV</button>
    </>}>
      <Loaded from={from}>{(r) => {
        const invoiced = r.days.reduce((n, d) => n + d.billed, 0)
        const most = Math.max(1, ...r.income.map((i) => i.value))
        return (
          <>
            <div className="stats">
              <Figure name="Average stay" value={r.discharges ? `${(r.averageStay / 86_400_000).toFixed(1)} days` : '–'} note={`${r.discharges} discharged`} />
              <Figure name="Time in emergency" value={r.emergencySeen ? duration(r.emergencyWait) : '–'} note={r.emergencySeen ? `Median until treated or admitted. ${Math.round((r.emergencyOnTarget / r.emergencySeen) * 100)}% within triage target` : 'Nobody treated'} />
              <Figure name="Lab results" value={r.labTurnaround ? duration(r.labTurnaround) : '–'} note="Median, order to result" />
              <Figure name="Missed or cancelled" value={r.noShows + r.cancelled} note={`Outpatients ${r.noShows}, operations ${r.cancelled}`} />
              <Figure name="Invoiced" value={money(invoiced)} note="In this period" />
              <Figure name="Collected" value={money(r.collected)} note="In this period" />
              <Figure name="Still to be paid" value={money(r.outstanding)} note="All unpaid invoices" />
            </div>
            <div className="charts">{columns.map(([key, name]) => <DailyBars key={key} name={name} days={r.days} column={key} />)}</div>
            <div className="columns">
              <Panel title="Beds in use, share of the time">{r.occupancy.map((w) => (
                <div className="load" key={w.name}><span>{w.name}</span><span className="bar"><i style={{ width: `${Math.min(100, w.value)}%` }} /></span><span className="num">{Math.round(w.value)}%</span></div>
              ))}</Panel>
              <Panel title="Invoiced by type of care">
                {r.income.length === 0 && <Empty>Nothing was invoiced.</Empty>}
                {r.income.map((i) => (
                  <div className="load money" key={i.name}><span>{categories[i.name]}</span><span className="bar"><i style={{ width: `${(i.value / most) * 100}%` }} /></span><span className="num">{money(i.value)}</span></div>
                ))}
              </Panel>
            </div>
            <details><summary>Daily figures</summary>
              <Table head={['Day', ...columns.map(([, name]) => name)]}>{r.days.toReversed().map((d) => (
                <tr key={d.day}><td className="num">{d.day}</td>{columns.map(([key]) => <td className="num" key={key}>{show(key, d[key])}</td>)}</tr>
              ))}</Table>
            </details>
          </>
        )
      }}</Loaded>
    </Page>
  )
}

const Figure = ({ name, value, note }: { name: string; value: string | number; note: string }) => <div className="stat"><span>{name}</span><strong>{value}</strong><small>{note}</small></div>

function DailyBars({ name, days, column }: { name: string; days: DayCount[]; column: Exclude<keyof DayCount, 'day'> }) {
  const [over, setOver] = useState<number | null>(null)
  const top = Math.max(1, ...days.map((d) => d[column]))
  const total = days.reduce((n, d) => n + d[column], 0)
  const day = over === null ? undefined : days[over]
  return (
    <figure className="box">
      <figcaption>{name}<strong>{show(column, day ? day[column] : total)}</strong></figcaption>
      <div className="bars" role="img" onPointerLeave={() => setOver(null)}
        aria-label={`${name} per day: ${show(column, total)} in total, at most ${show(column, Math.max(...days.map((d) => d[column])))} in a day. All values are under Daily figures.`}>
        {days.map((d, i) => <span key={d.day} onPointerEnter={() => setOver(i)}><i style={{ height: `${(d[column] / top) * 100}%` }} /></span>)}
      </div>
      <small><span>{day ? day.day : `${days[0]!.day} to ${days[days.length - 1]!.day}`}</span><span>{day ? 'On this day' : 'Total'}</span></small>
    </figure>
  )
}
