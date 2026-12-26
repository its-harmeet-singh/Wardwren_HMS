import { useState } from 'react'
import { Link } from 'react-router-dom'
import { post, type Department, type Token } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Empty, ErrorNote, Loaded, Page, Panel, duration, useAction, useNow } from '../ui'

const states = { waiting: 'Waiting', called: 'Called', in_consultation: 'In consultation' }

export function Queue() {
  const { me, can } = useSession()
  const deps = useLive<Department[]>('/api/departments')
  const from = useLive<Token[]>('/api/tokens', 'queue')
  const [chosen, setChosen] = useState(0)
  const action = useAction()
  const now = useNow()
  const department = chosen || deps.data?.[0]?.id || 0
  const mine = from.data?.find((t) => t.doctorId === me.id)
  const move = (state: string) => action.run(async () => { await post(`/api/tokens/${mine!.id}/state`, { state }); await from.reload() })
  return (
    <Page title="Outpatients" actions={
      <select aria-label="Department" value={department} onChange={(e) => setChosen(Number(e.target.value))}>
        {deps.data?.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}
      </select>
    }>
      {can('queue.call') && (
        <Panel title="Your patient">
          {mine ? (
            <div className="line">
              <span><strong className="num">{mine.label}</strong> <Link to={`/patients/${mine.patientId}`}>{mine.patient}</Link> <span className="muted">{states[mine.state]}</span></span>
              <span className="actions">
                {mine.state === 'called' ? <>
                  <button disabled={action.busy} onClick={() => move('in_consultation')}>Start consultation</button>
                  <button className="secondary" disabled={action.busy} onClick={() => move('no_show')}>Did not come</button>
                </> : <button disabled={action.busy} onClick={() => move('done')}>Finish visit</button>}
              </span>
            </div>
          ) : <button disabled={action.busy || !department} onClick={() => action.run(async () => { await post('/api/tokens/next', { departmentId: department }); await from.reload() })}>Call next patient</button>}
          <ErrorNote>{action.error}</ErrorNote>
        </Panel>
      )}
      <Loaded from={from}>{(all) => {
        const list = all.filter((t) => t.departmentId === department)
        return list.length === 0 ? <Empty>Nobody is in this queue.</Empty> : (
          <table><thead><tr><th>Token</th><th>Patient</th><th>Status</th><th>Doctor</th><th>In queue for</th></tr></thead>
            <tbody>{list.map((t) => (
              <tr key={t.id} className={t.state === 'waiting' ? '' : 'highlight'}>
                <td className="num"><strong>{t.label}</strong></td><td><Link to={`/patients/${t.patientId}`}>{t.patient}</Link></td>
                <td>{states[t.state]}</td><td>{t.doctor || '–'}</td><td>{duration(now - t.issuedAt)}</td>
              </tr>
            ))}</tbody></table>
        )
      }}</Loaded>
    </Page>
  )
}
