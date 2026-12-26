import { Lock } from 'lucide-react'
import { useState } from 'react'
import { post, type LabOrder, type LabTest, type Medicine, type Note, type Patient, type Prescription } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Allergies, ConfirmButton, Dialog, Empty, ErrorNote, Field, Form, LabFlag, Notice, Table, dateTime, useAction } from '../ui'
import { AddButton } from './Patient'

export function NotesTab({ patient, notes }: { patient: Patient; notes: Note[] }) {
  const { can } = useSession()
  const [writing, setWriting] = useState(false)
  const doctor = can('note.consult')
  return (
    <>
      {writing ? <NoteForm patient={patient} doctor={doctor} onClose={() => setWriting(false)} /> : (doctor || can('note.nursing')) && (
        <div className="actions"><AddButton onClick={() => setWriting(true)}>{doctor ? 'Write consultation note' : 'Write nursing note'}</AddButton></div>
      )}
      {notes.length === 0 && !writing && <Empty>No notes yet.</Empty>}
      {notes.map((n) => (
        <article className="box note" key={n.id}>
          <header><h3>{n.kind === 'consultation' ? n.diagnosis : 'Nursing note'}</h3><small>{n.author}, {dateTime(n.writtenAt)}</small></header>
          {n.kind === 'consultation' ? (
            <dl><dt>Complaint</dt><dd className="pre">{n.complaint}</dd><dt>Findings</dt><dd className="pre">{n.findings}</dd><dt>Plan</dt><dd className="pre">{n.plan || '–'}</dd></dl>
          ) : <p className="pre">{n.findings}</p>}
        </article>
      ))}
    </>
  )
}

function NoteForm({ patient, doctor, onClose }: { patient: Patient; doctor: boolean; onClose: () => void }) {
  const action = useAction()
  return (
    <section className="box note">
      <h3>{doctor ? 'Consultation note' : 'Nursing note'}</h3>
      <Form submit="Save note" action={action} onSubmit={async (f) => {
        const text = (k: string) => String(f.get(k) ?? '')
        const body = { complaint: text('complaint'), findings: text('findings'), diagnosis: text('diagnosis'), plan: text('plan') }
        if (await action.run(() => post(`/api/patients/${patient.id}/${doctor ? 'consultations' : 'nursing-notes'}`, body), 'Note saved')) onClose()
      }}>
        {doctor && <Field label="Complaint"><textarea name="complaint" rows={2} required autoFocus /></Field>}
        <Field label={doctor ? 'Findings' : 'Observations and care given'}><textarea name="findings" rows={4} required autoFocus={!doctor} /></Field>
        {doctor && <><Field label="Diagnosis"><input name="diagnosis" required /></Field><Field label="Plan (optional)"><textarea name="plan" rows={2} /></Field></>}
        <small><Lock size={14} aria-hidden /> A saved note cannot be changed. Correct a mistake by writing another note.</small>
      </Form>
      <button className="secondary" onClick={onClose}>Discard</button>
    </section>
  )
}

const rxStates = { ordered: ['info', 'With pharmacy'], dispensed: ['ok', 'Active'], finished: ['', 'Finished'], stopped: ['', 'Stopped'] } as const

export const directions = (p: Pick<Prescription, 'unitsPerDose' | 'timesPerDay' | 'days'>) =>
  `${p.unitsPerDose} × ${p.timesPerDay} a day for ${p.days} ${p.days === 1 ? 'day' : 'days'}`

export function MedicinesTab({ patient, list }: { patient: Patient; list: Prescription[] }) {
  const { can } = useSession()
  const [adding, setAdding] = useState(false)
  const action = useAction()
  return (
    <>
      {can('prescription.write') && <div className="actions"><AddButton onClick={() => setAdding(true)}>Prescribe medicine</AddButton></div>}
      <ErrorNote>{action.error}</ErrorNote>
      {list.length === 0 ? <Empty>No medicines prescribed.</Empty> : (
        <Table head={['Medicine', 'Directions', 'Status', 'Doses given', 'Prescribed', '']}>{list.map((p) => (
          <tr key={p.id} className={p.state === 'finished' || p.state === 'stopped' ? 'inactive' : ''}>
            <td><strong>{p.medicine}</strong>{p.overrideReason && <div><span className="tag bad">Allergy override: {p.overrideReason}</span></div>}</td>
            <td>{directions(p)}{p.instructions && <><br /><small>{p.instructions}</small></>}</td>
            <td><span className={`tag ${rxStates[p.state][0]}`}>{rxStates[p.state][1]}</span></td>
            <td className="num">{p.dosesTotal ? `${p.dosesGiven}/${p.dosesTotal}` : '–'}</td>
            <td>{p.doctor}<br /><small>{dateTime(p.orderedAt)}</small></td>
            <td className="end">{can('prescription.write') && (p.state === 'ordered' || p.state === 'dispensed') &&
              <ConfirmButton label="Stop" confirm="Stop medicine" keep="Keep" busy={action.busy} onConfirm={() => action.run(() => post(`/api/prescriptions/${p.id}/stop`), 'Medicine stopped')} />}</td>
          </tr>
        ))}</Table>
      )}
      {adding && <PrescribeForm patient={patient} onClose={() => setAdding(false)} />}
    </>
  )
}

export function PrescribeForm({ patient, onClose }: { patient: Patient; onClose: () => void }) {
  const action = useAction()
  const medicines = useLive<Medicine[]>('/api/medicines', 'pharmacy')
  const [chosen, setChosen] = useState(0)
  const [course, setCourse] = useState({ unitsPerDose: 1, timesPerDay: 3, days: 5 })
  const [warned, setWarned] = useState(0) // the medicine the allergy warning was about
  const m = medicines.data?.find((x) => x.id === chosen)
  const total = course.unitsPerDose * course.timesPerDay * course.days
  const allergy = warned === chosen && chosen > 0
  const number = (key: keyof typeof course, label: string, max: number) => (
    <Field label={label}><input type="number" min={1} max={max} required value={course[key] || ''} onChange={(e) => setCourse({ ...course, [key]: Number(e.target.value) })} /></Field>
  )
  return (
    <Dialog title={`Prescribe for ${patient.name}`} onClose={onClose}>
      {patient.allergies && <p><Allergies text={patient.allergies} /></p>}
      <Form submit={allergy ? 'Prescribe despite allergy' : 'Prescribe'} action={action} onSubmit={async (f) => {
        let refusal = ''
        const saved = await action.run(async () => {
          try {
            await post(`/api/patients/${patient.id}/prescriptions`, { medicineId: chosen, ...course, instructions: f.get('instructions'), overrideReason: allergy ? f.get('override') : '' })
          } catch (e) { refusal = (e as { code?: string }).code ?? ''; throw e }
        }, 'Sent to pharmacy')
        if (saved) onClose()
        else if (refusal === 'allergy') setWarned(chosen)
      }}>
        <Field label="Medicine"><select required value={chosen || ''} onChange={(e) => setChosen(Number(e.target.value))}>
          <option value="" disabled>Choose…</option>
          {medicines.data?.map((x) => <option key={x.id} value={x.id}>{x.name} {x.strength} {x.form}{x.stock === 0 ? ' (out of stock)' : ''}</option>)}
        </select></Field>
        <div className="grid">{number('unitsPerDose', 'Units per dose', 20)}{number('timesPerDay', 'Times a day', 4)}{number('days', 'Days', 90)}
          <div className="field"><span>Total</span><span className="num">{total || 0} units</span>{m && <small>{m.stock} in stock</small>}</div></div>
        {m && m.stock < total && <Notice>The pharmacy does not have enough stock for this course.</Notice>}
        <Field label="Instructions (optional)"><input name="instructions" maxLength={500} placeholder="With food" /></Field>
        {allergy && <Field label="Reason for prescribing despite the allergy" hint="The pharmacist and nurses will see this."><input name="override" required maxLength={500} /></Field>}
      </Form>
    </Dialog>
  )
}

export const reference = (t: LabTest) => `${t.low}–${t.high} ${t.unit}`

export function LabTab({ patient, list }: { patient: Patient; list: LabOrder[] }) {
  const { can } = useSession()
  const [ordering, setOrdering] = useState(false)
  const action = useAction()
  return (
    <>
      {can('lab.order') && <div className="actions"><AddButton onClick={() => setOrdering(true)}>Order tests</AddButton></div>}
      <ErrorNote>{action.error}</ErrorNote>
      {list.length === 0 ? <Empty>No tests ordered.</Empty> : (
        <Table head={['Test', 'Result', 'Status', 'Reference range', 'Ordered', '']}>{list.map((o) => (
          <tr key={o.id} className={o.flag === 'critical' ? 'flag' : ''}>
            <td><strong>{o.test.name}</strong> {o.urgent && <span className="tag bad">Urgent</span>}</td>
            <td>{o.value === null ? '–' : <><strong className="num">{o.value}</strong> {o.test.unit}</>}{o.comment && <><br /><small>{o.comment}</small></>}</td>
            <td><LabFlag order={o} /></td><td className="num">{reference(o.test)}</td>
            <td>{o.doctor}<br /><small>{dateTime(o.orderedAt)}</small></td>
            <td className="end">{can('lab.order') && o.state === 'ordered' && <button className="secondary" disabled={action.busy} onClick={() => action.run(() => post(`/api/lab/orders/${o.id}/cancel`), 'Test cancelled')}>Cancel test</button>}</td>
          </tr>
        ))}</Table>
      )}
      {ordering && <OrderForm patient={patient} onClose={() => setOrdering(false)} />}
    </>
  )
}

function OrderForm({ patient, onClose }: { patient: Patient; onClose: () => void }) {
  const action = useAction()
  const tests = useLive<LabTest[]>('/api/lab/tests')
  return (
    <Dialog title={`Order tests for ${patient.name}`} onClose={onClose}>
      <Form submit="Send to laboratory" action={action} onSubmit={async (f) => {
        const body = { testIds: f.getAll('test').map(Number), urgent: f.get('urgent') === 'on' }
        if (await action.run(() => post(`/api/patients/${patient.id}/lab-orders`, body), 'Tests ordered')) onClose()
      }}>
        <div className="checks" role="group" aria-label="Tests">
          {tests.data?.map((t) => <label className="check" key={t.id}><input type="checkbox" name="test" value={t.id} />{t.name}<small>{t.sample}</small></label>)}
        </div>
        <label className="check"><input type="checkbox" name="urgent" />Urgent</label>
      </Form>
    </Dialog>
  )
}
