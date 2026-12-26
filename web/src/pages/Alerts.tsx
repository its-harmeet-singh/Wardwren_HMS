import { Link } from 'react-router-dom'
import { post, type Alert } from '../api'
import { useLive } from '../live'
import { Empty, ErrorNote, Loaded, Page, Severity, Table, duration, useAction, useNow } from '../ui'

const reached = ['Ward nurses', 'Nurses and doctors', 'Everyone, flagged on dashboard']

export function Alerts() {
  const from = useLive<Alert[]>('/api/alerts', 'alerts', 'beds')
  const action = useAction()
  const now = useNow()
  return (
    <Page title="Alerts" about="Raised when a patient's NEWS2 score shows they may be getting worse">
      <ErrorNote>{action.error}</ErrorNote>
      <Loaded from={from}>{(list) => list.length === 0 ? <Empty>No open alerts. Patients are stable.</Empty> : (
        <Table head={['Severity', 'Bed', 'Patient', 'NEWS2 score', 'Sent to', 'Response', '']}>{list.map((a) => (
          <tr key={a.id} className={a.status === 'open' && a.level > 0 ? 'flag' : ''}>
            <td><Severity level={a.severity} /></td><td className="num"><strong>{a.bed}</strong></td>
            <td><Link to={`/monitor/${a.admissionId}`}>{a.patient}</Link></td><td className="num">{a.score}</td>
            <td>{a.status === 'open' ? reached[a.level] : '–'}</td>
            <td>{a.status === 'open' ? `Waiting ${duration(now - a.raisedAt)}` : `Acknowledged by ${a.acknowledgedBy}`}</td>
            <td className="end">{a.status === 'open' && <button disabled={action.busy} onClick={() => action.run(async () => {
              try { await post(`/api/alerts/${a.id}/ack`) } finally { await from.reload() }
            }, 'Alert acknowledged')}>Acknowledge</button>}</td>
          </tr>
        ))}</Table>
      )}</Loaded>
    </Page>
  )
}
