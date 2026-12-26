import { Link } from 'react-router-dom'
import { post, type Alert, type LabOrder } from './api'
import { useLive } from './live'
import { ErrorNote, LabFlag, Severity, duration, useAction, useNow } from './ui'

/** Alerts this person is expected to answer, shown above every page. */
export function AlertBanner() {
  const alerts = useLive<Alert[]>('/api/alerts', 'alerts', 'staff')
  const action = useAction()
  const now = useNow()
  const mine = alerts.data?.filter((a) => a.forMe) ?? []
  if (mine.length === 0 && !action.error) return null
  return (
    <section className="banner" aria-label="Alerts for you">
      <p className="sr" role="alert">{mine.length} patient {mine.length === 1 ? 'alert needs' : 'alerts need'} an answer</p>
      {mine.slice(0, 3).map((a) => (
        <div key={a.id} className={a.severity > 1 ? 'critical' : ''}>
          <Severity level={a.severity} />
          <strong className="num">{a.bed}</strong>
          <Link to={`/monitor/${a.admissionId}`}>{a.patient}</Link>
          <span>NEWS2 score {a.score}, waiting {duration(now - a.raisedAt)}</span>
          <button disabled={action.busy} onClick={() => action.run(async () => {
            try { await post(`/api/alerts/${a.id}/ack`) } finally { await alerts.reload() }
          }, 'Alert acknowledged')}>Acknowledge</button>
        </div>
      ))}
      {mine.length > 3 && <Link to="/alerts">{mine.length - 3} more alerts</Link>}
      <ErrorNote>{action.error}</ErrorNote>
    </section>
  )
}

/** Critical laboratory results this doctor ordered and has not yet seen. */
export function ResultBanner() {
  const results = useLive<LabOrder[]>('/api/lab/unseen', 'lab')
  const action = useAction()
  const critical = results.data?.filter((o) => o.flag === 'critical') ?? []
  if (critical.length === 0 && !action.error) return null
  return (
    <section className="banner" aria-label="Critical results">
      {critical.slice(0, 2).map((o) => (
        <div key={o.id} className="critical" role="alert">
          <LabFlag order={o} />
          <Link to={`/patients/${o.patientId}/lab`}>{o.patient}</Link>
          <span>{o.test.name} <strong className="num">{o.value}</strong> {o.test.unit}</span>
          <button disabled={action.busy} onClick={() => action.run(async () => {
            try { await post(`/api/lab/orders/${o.id}/seen`) } finally { await results.reload() }
          }, 'Result marked as seen')}>Mark as seen</button>
        </div>
      ))}
      {critical.length > 2 && <Link to="/results">{critical.length - 2} more critical results</Link>}
      <ErrorNote>{action.error}</ErrorNote>
    </section>
  )
}
