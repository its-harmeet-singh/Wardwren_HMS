import { Check, Clock, OctagonAlert } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { post, type Dose, type Ward } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Allergies, Dialog, Empty, ErrorNote, Field, Form, Loaded, Page, Panel, Table, clock, duration, useAction, useNow } from '../ui'

const HOUR = 3_600_000 // the server allows a dose from an hour early and calls it overdue an hour late

export function MedicationRound() {
  const { me, can } = useSession()
  const wards = useLive<Ward[]>('/api/wards', 'beds')
  const from = useLive<Dose[]>('/api/doses', 'doses', 'beds')
  const [ward, setWard] = useState(me.wardId)
  const [withholding, setWithholding] = useState<Dose | null>(null)
  const action = useAction()
  const now = useNow(10_000)
  const give = (d: Dose) => action.run(async () => {
    try { await post(`/api/doses/${d.id}`, { outcome: 'given', reason: '' }) } finally { await from.reload() }
  }, `Dose recorded for ${d.patient}`)
  const table = (list: Dose[], kind: 'overdue' | 'now' | 'later') => (
    <Table head={['Due', 'Bed', 'Patient', 'Medicine', '']}>{list.map((d) => (
      <tr key={d.id} className={kind === 'overdue' ? 'flag' : ''}>
        <td><strong className="num">{clock(d.dueAt)}</strong>{kind === 'overdue' && <><br /><small className="late">{duration(now - d.dueAt)} late</small></>}</td>
        <td className="num">{d.bed}</td>
        <td><Link to={`/patients/${d.patientId}/medicines`}>{d.patient}</Link> <Allergies text={d.allergies} /></td>
        <td><strong>{d.unitsPerDose} × {d.medicine}</strong>{d.instructions && <><br /><small>{d.instructions}</small></>}{d.overrideReason && <div><span className="tag bad">Allergy override: {d.overrideReason}</span></div>}</td>
        <td className="end">{can('dose.give') && kind !== 'later' && <>
          <button className="secondary" onClick={() => setWithholding(d)}>Withhold</button>
          <button disabled={action.busy} onClick={() => give(d)}><Check size={17} aria-hidden />Given</button>
        </>}</td>
      </tr>
    ))}</Table>
  )
  return (
    <Page title="Medication round" about="Doses for patients on the wards" actions={
      <select aria-label="Ward" value={ward} onChange={(e) => setWard(Number(e.target.value))}>
        <option value={0}>All wards</option>{wards.data?.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
      </select>
    }>
      <ErrorNote>{action.error}</ErrorNote>
      <Loaded from={from}>{(all) => {
        const list = all.filter((d) => !ward || d.wardId === ward)
        const due = list.filter((d) => d.state === 'due')
        const overdue = due.filter((d) => now - d.dueAt > HOUR)
        const current = due.filter((d) => now - d.dueAt <= HOUR && d.dueAt - now <= HOUR)
        const later = due.filter((d) => d.dueAt - now > HOUR)
        const done = list.filter((d) => d.state !== 'due').sort((a, b) => b.recordedAt - a.recordedAt).slice(0, 30)
        return (
          <>
            {overdue.length > 0 && <Panel flush title={<span className="late"><OctagonAlert size={17} aria-hidden /> Overdue ({overdue.length})</span>}>{table(overdue, 'overdue')}</Panel>}
            <Panel flush title={`Due now (${current.length})`} aside={<small>Within an hour of the time due</small>}>{current.length ? table(current, 'now') : <Empty>Nothing is due right now.</Empty>}</Panel>
            {later.length > 0 && <Panel flush title={<><Clock size={17} aria-hidden /> Next 12 hours ({later.length})</>}>{table(later, 'later')}</Panel>}
            {done.length > 0 && <Panel flush title="Recently recorded">
              <Table head={['Recorded', 'Bed', 'Patient', 'Medicine', 'Outcome']}>{done.map((d) => (
                <tr key={d.id}><td className="num">{clock(d.recordedAt)}</td><td className="num">{d.bed}</td><td>{d.patient}</td><td>{d.unitsPerDose} × {d.medicine}</td>
                  <td>{d.state === 'given' ? <span className="tag ok"><Check size={14} aria-hidden />Given</span> : <span className="tag warn">Withheld: {d.reason}</span>} <small>{d.recordedBy}</small></td></tr>
              ))}</Table>
            </Panel>}
          </>
        )
      }}</Loaded>
      {withholding && <Withhold dose={withholding} onClose={() => setWithholding(null)} />}
    </Page>
  )
}

function Withhold({ dose, onClose }: { dose: Dose; onClose: () => void }) {
  const action = useAction()
  return (
    <Dialog title="Withhold dose" onClose={onClose}>
      <p><strong>{dose.unitsPerDose} × {dose.medicine}</strong> for {dose.patient}, due {clock(dose.dueAt)}</p>
      <Form submit="Record as withheld" action={action} onSubmit={async (f) => {
        if (await action.run(() => post(`/api/doses/${dose.id}`, { outcome: 'withheld', reason: f.get('reason') }), 'Dose recorded as withheld')) onClose()
      }}>
        <Field label="Reason" hint="For example: patient declined, vomiting, nil by mouth"><input name="reason" required maxLength={500} autoFocus /></Field>
      </Form>
    </Dialog>
  )
}
