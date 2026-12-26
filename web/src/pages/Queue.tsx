import { Megaphone } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { post, type Department, type Token } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Empty, ErrorNote, Loaded, Page, Panel, Segments, Table, duration, useAction, useNow } from '../ui'

const states = { waiting: 'Waiting', called: 'Called', in_consultation: 'With doctor' }

export function Queue() {
  const { me, can } = useSession()
  const go = useNavigate()
  const deps = useLive<Department[]>('/api/departments')
  const from = useLive<Token[]>('/api/tokens', 'queue')
  const [chosen, setChosen] = useState(0)
  const action = useAction()
  const now = useNow()
  const department = chosen || deps.data?.[0]?.id || 0
  const mine = from.data?.find((t) => t.doctorId === me.id)
  const move = (state: string) => action.run(async () => { await post(`/api/tokens/${mine!.id}/state`, { state }); await from.reload() })
  const count = (id: number) => from.data?.filter((t) => t.departmentId === id && t.state === 'waiting').length ?? 0
  return (
    <Page title="Outpatients" about="Today's queue" actions={
      <Segments label="Department" value={String(department)} options={deps.data?.map((d) => [String(d.id), `${d.name} (${count(d.id)})`]) ?? []} onChange={(v) => setChosen(Number(v))} />
    }>
      {can('queue.call') && (
        <Panel title="Your patient">
          {mine ? (
            <div className="line">
              <span className="tags"><strong className="num">{mine.label}</strong><Link to={`/patients/${mine.patientId}/notes`}>{mine.patient}</Link><span className="tag info">{states[mine.state]}</span></span>
              <span className="actions">
                {mine.state === 'called' ? <>
                  <button className="secondary" disabled={action.busy} onClick={() => move('no_show')}>Did not come</button>
                  <button disabled={action.busy} onClick={async () => { if (await move('in_consultation')) go(`/patients/${mine.patientId}/notes`) }}>Start consultation</button>
                </> : <>
                  <Link className="button secondary" to={`/patients/${mine.patientId}/notes`}>Open record</Link>
                  <button disabled={action.busy} onClick={() => move('done')}>Finish visit</button>
                </>}
              </span>
            </div>
          ) : <div><button disabled={action.busy || !department} onClick={() => action.run(async () => { await post('/api/tokens/next', { departmentId: department }); await from.reload() })}><Megaphone size={18} aria-hidden />Call next patient</button></div>}
          <ErrorNote>{action.error}</ErrorNote>
        </Panel>
      )}
      <Loaded from={from}>{(all) => {
        const list = all.filter((t) => t.departmentId === department)
        return list.length === 0 ? <Empty>Nobody is in this queue.</Empty> : (
          <Table head={['Token', 'Patient', 'Status', 'Doctor', 'In queue for']}>{list.map((t) => (
            <tr key={t.id} className={t.state === 'waiting' ? '' : 'highlight'}>
              <td className="num"><strong>{t.label}</strong></td><td><Link to={`/patients/${t.patientId}`}>{t.patient}</Link></td>
              <td><span className={t.state === 'waiting' ? 'tag' : 'tag info'}>{states[t.state]}</span></td>
              <td>{t.doctor || (t.bookedWith ? `Booked with ${t.bookedWith}` : 'First available')}</td><td className="num">{duration(now - t.issuedAt)}</td>
            </tr>
          ))}</Table>
        )
      }}</Loaded>
    </Page>
  )
}
