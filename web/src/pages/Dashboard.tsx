import type { Dashboard as Data } from '../api'
import { useLive } from '../live'
import { Empty, Loaded, Page, Panel, Severity, TriageTag, duration, useNow } from '../ui'

export function Dashboard() {
  const from = useLive<Data>('/api/dashboard', 'beds', 'queue', 'emergency', 'alerts', 'staff')
  const now = useNow()
  return (
    <Page title="Dashboard">
      <Loaded from={from}>{(d) => {
        const occupied = d.wards.reduce((n, w) => n + w.occupied, 0)
        const total = d.wards.reduce((n, w) => n + w.total, 0)
        const overdue = d.emergencyDue.filter((t) => t < now).length
        const critical = d.alerts.filter((a) => a.severity > 1).length
        return (
          <>
            <div className="stats">
              <Stat name="Beds occupied" value={total ? `${Math.round((occupied / total) * 100)}%` : '–'} note={`${occupied} of ${total}`} />
              <Stat name="Outpatients waiting" value={d.waiting} note={d.oldestWaiting ? `longest ${duration(now - d.oldestWaiting)}` : 'nobody waiting'} />
              <Stat name="In emergency" value={d.emergencyLevels.reduce((a, b) => a + b, 0)} note={overdue ? `${overdue} past target wait` : 'all within target'} bad={overdue > 0} />
              <Stat name="Open alerts" value={d.alerts.length} note={`${critical} critical`} bad={critical > 0} />
              <Stat name="Today" value={`+${d.admittedToday} / −${d.dischargedToday}`} note="admitted / discharged" />
            </div>
            <div className="columns">
              <Panel title="Wards">
                {d.wards.length === 0 && <Empty>No wards yet. Add them under Staff and wards.</Empty>}
                {d.wards.map((w) => (
                  <div className="load" key={w.name}>
                    <span>{w.name}</span>
                    <meter min={0} max={w.total || 1} high={w.total * 0.85} value={w.occupied} aria-label={`${w.name} occupancy`} />
                    <span className="num">{w.occupied}/{w.total}</span>
                  </div>
                ))}
              </Panel>
              <Panel title="Emergency">
                {d.emergencyLevels.map((n, level) => <div className="line" key={level}><TriageTag level={level} /><strong className="num">{n}</strong></div>)}
                <p className="muted">{d.oldestEmergency ? `Longest stay ${duration(now - d.oldestEmergency)}` : 'Nobody waiting'}</p>
              </Panel>
              <Panel title="On duty">
                {(['doctor', 'nurse', 'reception', 'admin'] as const).map((r) => (
                  <div className="line" key={r}><span className="cap">{r}</span><strong className="num">{d.onDuty[r] ?? 0}</strong></div>
                ))}
              </Panel>
            </div>
            <Panel title="Alerts">
              {d.alerts.length === 0 ? <Empty>No open alerts.</Empty> : (
                <table><thead><tr><th>Severity</th><th>Bed</th><th>NEWS2</th><th>Response</th></tr></thead>
                  <tbody>{d.alerts.map((a) => (
                    <tr key={a.id} className={a.level > 1 ? 'flag' : ''}>
                      <td><Severity level={a.severity} /></td><td>{a.bed}</td><td className="num">{a.score}</td>
                      <td>{a.acknowledgedBy ? `Acknowledged by ${a.acknowledgedBy}` : `${a.level > 1 ? '⚑ ' : ''}Unanswered for ${duration(now - a.raisedAt)}`}</td>
                    </tr>
                  ))}</tbody></table>
              )}
            </Panel>
          </>
        )
      }}</Loaded>
    </Page>
  )
}

const Stat = ({ name, value, note, bad }: { name: string; value: string | number; note: string; bad?: boolean }) => (
  <div className={bad ? 'stat bad' : 'stat'}><span>{name}</span><strong>{value}</strong><small>{bad && '▲ '}{note}</small></div>
)
