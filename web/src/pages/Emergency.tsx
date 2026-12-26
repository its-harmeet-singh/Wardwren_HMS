import { UserPlus } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { post, type Emergency as Entry } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Allergies, Dialog, Empty, ErrorNote, Loaded, Page, Table, TriageTag, duration, useAction, useNow } from '../ui'
import { AdmitForm } from './Patient'

export function Emergency() {
  const { can } = useSession()
  const from = useLive<Entry[]>('/api/emergency', 'emergency', 'beds')
  const now = useNow()
  const action = useAction()
  const [open, setOpen] = useState<{ id: number; what: 'triage' | 'admit' } | null>(null)
  const entry = from.data?.find((e) => e.id === open?.id)
  const late = (e: Entry) => e.dueAt > 0 && now > e.dueAt
  const close = (id: number, outcome: string, done: string) => action.run(async () => { await post(`/api/emergency/${id}/close`, { outcome }); await from.reload() }, done)
  return (
    <Page title="Emergency" about={from.data && `${from.data.length} waiting, ${from.data.filter(late).length} past target, ${from.data.filter((e) => !e.level).length} to triage`}
      actions={can('emergency.arrive') && <Link className="button" to="/patients"><UserPlus size={18} aria-hidden />Add arrival</Link>}>
      <ErrorNote>{action.error}</ErrorNote>
      <Loaded from={from}>{(list) => list.length === 0 ? <Empty>The emergency queue is empty.</Empty> : (
        <Table head={['Priority', 'Patient', 'Problem', 'Waiting', 'Target', '']}>{list.map((e) => (
          <tr key={e.id} className={late(e) ? 'flag' : ''}>
            <td><TriageTag level={e.level} /></td>
            <td><Link to={`/patients/${e.patientId}`}>{e.patient}</Link> <Allergies text={e.allergies} /></td>
            <td>{e.complaint}</td><td className="num">{duration(now - e.arrivedAt)}</td>
            <td className={late(e) ? 'num late' : 'num'}>{e.dueAt === 0 ? '–' : late(e) ? `${duration(now - e.dueAt)} over` : `${duration(e.dueAt - now)} left`}</td>
            <td className="end">
              {e.admission ? <span className="tag info">{e.admission === 'reserved' ? 'Bed reserved' : 'Waiting for bed'}</span> : <>
                {can('emergency.triage') && <button className="quiet" disabled={action.busy} onClick={() => close(e.id, 'left', 'Marked as left')}>Left unseen</button>}
                {can('admission.request') && <button className="secondary" disabled={action.busy} onClick={() => close(e.id, 'treated', 'Marked as treated')}>Treated</button>}
                {can('admission.request') && <button onClick={() => setOpen({ id: e.id, what: 'admit' })}>Admit</button>}
              </>}
              {can('emergency.triage') && <button className={e.level ? 'secondary' : ''} onClick={() => setOpen({ id: e.id, what: 'triage' })}>{e.level ? 'Re-triage' : 'Triage'}</button>}
            </td>
          </tr>
        ))}</Table>
      )}</Loaded>
      {entry && open?.what === 'triage' && <TriageDialog entry={entry} onClose={() => setOpen(null)} />}
      {entry && open?.what === 'admit' && <AdmitForm patientId={entry.patientId} name={entry.patient} onClose={() => setOpen(null)} />}
    </Page>
  )
}

const targets = ['', 'See now', 'Within 10 minutes', 'Within 1 hour', 'Within 2 hours', 'Within 4 hours']

function TriageDialog({ entry, onClose }: { entry: Entry; onClose: () => void }) {
  const action = useAction()
  return (
    <Dialog title={`Triage ${entry.patient}`} onClose={onClose}>
      <p className="tags"><strong>{entry.complaint}</strong><Allergies text={entry.allergies} /></p>
      <div className="stack">
        {[1, 2, 3, 4, 5].map((level) => (
          <button key={level} className="secondary line" disabled={action.busy} onClick={async () => {
            if (await action.run(() => post(`/api/emergency/${entry.id}/triage`, { level }), 'Triage saved')) onClose()
          }}><TriageTag level={level} /><span>{targets[level]}</span></button>
        ))}
      </div>
      <ErrorNote focus>{action.error}</ErrorNote>
    </Dialog>
  )
}
