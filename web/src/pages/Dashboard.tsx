import { BedDouble, BellRing, CalendarDays, ClipboardList, FlaskConical, Flag, Pill, Siren, Syringe, type LucideIcon } from 'lucide-react'
import type { Dashboard as Data } from '../api'
import { useLive } from '../live'
import { Empty, Loaded, Page, Panel, Severity, Table, TriageTag, clock, dayOf, duration, longDate, useNow } from '../ui'

export function Dashboard() {
  const from = useLive<Data>('/api/dashboard', 'beds', 'queue', 'emergency', 'alerts', 'staff', 'appointments', 'lab', 'pharmacy', 'doses', 'theatre')
  const now = useNow()
  return (
    <Page title="Dashboard" about={longDate(dayOf(now))}>
      <Loaded from={from}>{(d) => {
        const occupied = d.wards.reduce((n, w) => n + w.occupied, 0)
        const total = d.wards.reduce((n, w) => n + w.total, 0)
        const overdue = d.emergencyDue.filter((t) => t < now).length
        const critical = d.alerts.filter((a) => a.severity > 1).length
        const busiest = Math.max(1, ...d.emergencyLevels)
        return (
          <>
            <div className="stats">
              <Stat icon={BedDouble} name="Beds occupied" value={total ? `${Math.round((occupied / total) * 100)}%` : '–'} note={`${occupied} of ${total} beds`} />
              <Stat icon={Siren} name="In emergency" value={d.emergencyLevels.reduce((a, b) => a + b, 0)} note={overdue ? `${overdue} past target wait` : 'All within target'} bad={overdue > 0} />
              <Stat icon={BellRing} name="Open alerts" value={d.alerts.length} note={`${critical} critical`} bad={critical > 0} />
              <Stat icon={ClipboardList} name="Outpatients" value={d.waiting} note={d.oldestWaiting ? `Longest ${duration(now - d.oldestWaiting)}` : 'Nobody waiting'} />
              <Stat icon={CalendarDays} name="Appointments" value={d.appointments} note="Still expected today" />
              <Stat icon={FlaskConical} name="Lab tests" value={d.labPending} note="Awaiting results" />
              <Stat icon={Pill} name="To dispense" value={d.toDispense} note={d.lowStock ? `${d.lowStock} medicines low` : 'Stock is fine'} bad={d.lowStock > 0} />
              <Stat icon={Syringe} name="Overdue doses" value={d.overdueDoses} note="Over 1 hour late" bad={d.overdueDoses > 0} />
            </div>
            <Panel title="Patient alerts" flush>
              {d.alerts.length === 0 ? <Empty>No open alerts.</Empty> : (
                <Table head={['Severity', 'Bed', 'NEWS2 score', 'Response']}>{d.alerts.map((a) => (
                  <tr key={a.id} className={a.level > 1 ? 'flag' : ''}>
                    <td><Severity level={a.severity} /></td><td className="num">{a.bed}</td><td className="num">{a.score}</td>
                    <td>{a.acknowledgedBy ? `Acknowledged by ${a.acknowledgedBy}` : <span className={a.level > 1 ? 'late' : ''}>{a.level > 1 && <Flag size={15} aria-hidden />} Unanswered for {duration(now - a.raisedAt)}</span>}</td>
                  </tr>
                ))}</Table>
              )}
            </Panel>
            <div className="columns">
              <Panel title="Ward occupancy" aside={<small>Today: {d.admittedToday} admitted, {d.dischargedToday} discharged</small>}>
                {d.wards.length === 0 && <Empty>No wards yet. Add them under Staff and wards.</Empty>}
                {d.wards.map((w) => <Load key={w.name} name={w.name} value={w.occupied} total={w.total} tone={w.total && w.occupied / w.total > 0.9 ? 'bad' : w.total && w.occupied / w.total > 0.8 ? 'warn' : ''} />)}
              </Panel>
              <Panel title="Emergency by urgency" aside={<small>{d.oldestEmergency ? `Longest stay ${duration(now - d.oldestEmergency)}` : 'Nobody waiting'}</small>}>
                {d.emergencyLevels.map((n, level) => (
                  <div className="load" key={level}><TriageTag level={level} /><span className="bar"><i style={{ width: `${(n / busiest) * 100}%` }} /></span><strong className="num">{n}</strong></div>
                ))}
              </Panel>
              <Panel title="Theatres">
                {d.theatres.map((t) => (
                  <div className="line" key={t.name}><span>{t.name}</span><span className="tags">
                    {t.until ? <span className={now > t.until ? 'tag warn' : 'tag info'}>{now > t.until ? `${duration(now - t.until)} over` : `In use until ${clock(t.until)}`}</span> : <span className="tag ok">Free</span>}
                    {t.next > 0 && <small>Next {clock(t.next)}</small>}
                  </span></div>
                ))}
              </Panel>
              <Panel title="Staff on duty">
                {(['doctor', 'nurse', 'reception', 'lab', 'pharmacist', 'billing', 'admin'] as const).map((r) => (
                  <div className="line" key={r}><span className="cap">{r}</span><strong className="num">{d.onDuty[r] ?? 0}</strong></div>
                ))}
              </Panel>
            </div>
          </>
        )
      }}</Loaded>
    </Page>
  )
}

const Load = ({ name, value, total, tone }: { name: string; value: number; total: number; tone: string }) => (
  <div className="load"><span>{name}</span><span className={`bar ${tone}`}><i style={{ width: `${total ? (value / total) * 100 : 0}%` }} /></span><span className="num">{value}/{total}</span></div>
)

const Stat = ({ icon: Icon, name, value, note, bad }: { icon: LucideIcon; name: string; value: string | number; note: string; bad?: boolean }) => (
  <div className={bad ? 'stat bad' : 'stat'}><span>{name}<Icon size={18} aria-hidden /></span><strong>{value}</strong><small>{note}</small></div>
)
