import { useState } from 'react'
import { Link } from 'react-router-dom'
import { post, type Emergency as Entry } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Allergies, Dialog, Empty, ErrorNote, Loaded, Page, TriageTag, duration, useAction, useNow } from '../ui'
import { AdmitForm } from './Patients'

export function Emergency() {
  const { can } = useSession()
  const from = useLive<Entry[]>('/api/emergency', 'emergency', 'beds')
  const now = useNow()
  const action = useAction()
  const [open, setOpen] = useState<{ id: number; what: 'triage' | 'admit' } | null>(null)
  const entry = from.data?.find((e) => e.id === open?.id)
  const close = (id: number, outcome: string) => action.run(async () => { await post(`/api/emergency/${id}/close`, { outcome }); await from.reload() })
  return (
    <Page title="Emergency" actions={can('emergency.arrive') && <Link className="button" to="/patients">Find or register arrival</Link>}>
      <ErrorNote>{action.error}</ErrorNote>
      <Loaded from={from}>{(list) => list.length === 0 ? <Empty>The emergency queue is empty.</Empty> : (
        <table><thead><tr><th>Priority</th><th>Patient</th><th>Problem</th><th>Waiting</th><th>Target</th><th><span className="sr">Actions</span></th></tr></thead>
          <tbody>{list.map((e) => {
            const late = e.dueAt > 0 && now > e.dueAt
            return (
              <tr key={e.id} className={late ? 'flag' : ''}>
                <td><TriageTag level={e.level} /></td>
                <td><Link to={`/patients/${e.patientId}`}>{e.patient}</Link> <Allergies text={e.allergies} /></td>
                <td>{e.complaint}</td><td>{duration(now - e.arrivedAt)}</td>
                <td>{e.dueAt === 0 ? '–' : late ? <strong className="late">▲ {duration(now - e.dueAt)} over</strong> : `${duration(e.dueAt - now)} left`}</td>
                <td className="actions">
                  {can('emergency.triage') && <button className={e.level ? 'secondary' : ''} onClick={() => setOpen({ id: e.id, what: 'triage' })}>{e.level ? 'Re-triage' : 'Triage'}</button>}
                  {e.admission ? <span className="tag">{e.admission === 'reserved' ? 'Bed reserved' : 'Waiting for bed'}</span> : <>
                    {can('admission.request') && <button onClick={() => setOpen({ id: e.id, what: 'admit' })}>Admit</button>}
                    {can('admission.request') && <button className="secondary" disabled={action.busy} onClick={() => close(e.id, 'treated')}>Treated</button>}
                    {can('emergency.triage') && <button className="secondary" disabled={action.busy} onClick={() => close(e.id, 'left')}>Left unseen</button>}
                  </>}
                </td>
              </tr>
            )
          })}</tbody></table>
      )}</Loaded>
      {entry && open?.what === 'triage' && <TriageDialog entry={entry} onClose={() => setOpen(null)} />}
      {entry && open?.what === 'admit' && <AdmitForm patientId={entry.patientId} name={entry.patient} onClose={() => setOpen(null)} />}
    </Page>
  )
}

const targets = ['', 'see now', 'within 10 min', 'within 1 hour', 'within 2 hours', 'within 4 hours']

function TriageDialog({ entry, onClose }: { entry: Entry; onClose: () => void }) {
  const action = useAction()
  return (
    <Dialog title={`Triage ${entry.patient}`} onClose={onClose}>
      <p>{entry.complaint} <Allergies text={entry.allergies} /></p>
      <div className="stack">
        {[1, 2, 3, 4, 5].map((level) => (
          <button key={level} className="secondary line" disabled={action.busy} onClick={async () => {
            if (await action.run(() => post(`/api/emergency/${entry.id}/triage`, { level }))) onClose()
          }}><TriageTag level={level} /><span>{targets[level]}</span></button>
        ))}
      </div>
      <ErrorNote>{action.error}</ErrorNote>
    </Dialog>
  )
}
