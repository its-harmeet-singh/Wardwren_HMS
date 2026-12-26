import { Link } from 'react-router-dom'
import { post, type Alert } from './api'
import { useLive } from './live'
import { ErrorNote, Severity, duration, useAction, useNow } from './ui'

/** Alerts this person is expected to answer, shown above every page. */
export function AlertBanner() {
  const alerts = useLive<Alert[]>('/api/alerts', 'alerts', 'staff')
  const action = useAction()
  const now = useNow()
  const mine = alerts.data?.filter((a) => a.forMe) ?? []
  if (mine.length === 0 && !action.error) return null
  return (
    <section className="banner" aria-label="Alerts for you" aria-live="assertive">
      {mine.slice(0, 3).map((a) => (
        <div key={a.id} className={a.severity > 1 ? 'critical' : 'urgent'}>
          <Severity level={a.severity} />
          <strong>{a.bed}</strong>
          <Link to={`/monitor/${a.admissionId}`}>{a.patient}</Link>
          <span>score {a.score}, waiting {duration(now - a.raisedAt)}</span>
          <button disabled={action.busy} onClick={() => action.run(async () => {
            try { await post(`/api/alerts/${a.id}/ack`) } finally { await alerts.reload() }
          })}>Acknowledge</button>
        </div>
      ))}
      {mine.length > 3 && <Link to="/alerts">{mine.length - 3} more</Link>}
      <ErrorNote>{action.error}</ErrorNote>
    </section>
  )
}
