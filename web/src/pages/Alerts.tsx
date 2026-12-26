import { Link } from 'react-router-dom'
import { post, type Alert } from '../api'
import { useLive } from '../live'
import { Empty, ErrorNote, Loaded, Page, Severity, duration, useAction, useNow } from '../ui'

const reached = ['Ward nurses', 'Nurses and doctors', 'Everyone, flagged on dashboard']

export function Alerts() {
  const from = useLive<Alert[]>('/api/alerts', 'alerts', 'beds')
  const action = useAction()
  const now = useNow()
  return (
    <Page title="Alerts">
      <ErrorNote>{action.error}</ErrorNote>
      <Loaded from={from}>{(list) => list.length === 0 ? <Empty>No open alerts. Patients are stable.</Empty> : (
        <table><thead><tr><th>Severity</th><th>Bed</th><th>Patient</th><th>NEWS2</th><th>Sent to</th><th>Response</th></tr></thead>
          <tbody>{list.map((a) => (
            <tr key={a.id} className={a.status === 'open' && a.level > 0 ? 'flag' : ''}>
              <td><Severity level={a.severity} /></td><td><strong>{a.bed}</strong></td>
              <td><Link to={`/monitor/${a.admissionId}`}>{a.patient}</Link></td><td className="num">{a.score}</td>
              <td>{a.status === 'open' ? reached[a.level] : '–'}</td>
              <td>{a.status === 'open'
                ? <span className="actions"><span>Waiting {duration(now - a.raisedAt)}</span><button disabled={action.busy} onClick={() => action.run(async () => {
                    try { await post(`/api/alerts/${a.id}/ack`) } finally { await from.reload() }
                  })}>Acknowledge</button></span>
                : `Acknowledged by ${a.acknowledgedBy}`}</td>
            </tr>
          ))}</tbody></table>
      )}</Loaded>
    </Page>
  )
}
