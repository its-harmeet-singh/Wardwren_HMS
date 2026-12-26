import { Lock, Printer } from 'lucide-react'
import { Link, useParams } from 'react-router-dom'
import { post, type Chart, type Operation, type Stay, type Summary } from '../api'
import { useLive } from '../live'
import { Allergies, Dialog, Empty, Field, Form, Loaded, Page, Table, dateTime, dayOf, longDate, useAction } from '../ui'
import { operationStates } from './Theatre'

export function DischargeForm({ patientId, name, admissionId, onClose }: { patientId: number; name: string; admissionId: number; onClose: () => void }) {
  const action = useAction()
  const chart = useLive<Chart>(`/api/patients/${patientId}/chart`)
  return (
    <Dialog title={`Discharge ${name}`} onClose={onClose}>
      <Loaded from={chart}>{(c) => (
        <Form submit={`Discharge ${name}`} action={action} onSubmit={async (f) => {
          const text = (k: string) => String(f.get(k) ?? '')
          if (await action.run(() => post(`/api/admissions/${admissionId}/discharge`, {
            diagnosis: text('diagnosis'), treatment: text('treatment'), instructions: text('instructions'), followUpOn: text('followUp'),
          }), 'Patient discharged')) onClose()
        }}>
          <Field label="Diagnosis"><input name="diagnosis" required defaultValue={c.notes.find((n) => n.diagnosis)?.diagnosis} /></Field>
          <Field label="Treatment given"><textarea name="treatment" required rows={4} /></Field>
          <Field label="Instructions for the patient"><textarea name="instructions" required rows={4} /></Field>
          <Field label="Follow-up date (optional)"><input name="followUp" type="date" min={dayOf(Date.now())} /></Field>
          <small><Lock size={14} aria-hidden /> This saves the discharge summary for good, stops the patient's medicines and sends the bed for cleaning.</small>
        </Form>
      )}</Loaded>
    </Dialog>
  )
}

export function HistoryTab({ stays, operations }: { stays: Stay[]; operations: Operation[] }) {
  return (
    <>
      <h2>Stays</h2>
      {stays.length === 0 ? <Empty>No hospital stays.</Empty> : (
        <Table head={['Admitted', 'Discharged', 'Ward', 'Reason', 'Diagnosis', '']}>{stays.map((s) => (
          <tr key={s.admissionId}>
            <td className="num">{dateTime(s.admittedAt)}</td><td>{s.dischargedAt ? <span className="num">{dateTime(s.dischargedAt)}</span> : <span className="tag info">On the ward</span>}</td>
            <td>{s.ward}</td><td>{s.reason}</td><td>{s.diagnosis || '–'}</td>
            <td className="end">{s.diagnosis && <Link className="button secondary" to={`/stays/${s.admissionId}`}>Open summary</Link>}</td>
          </tr>
        ))}</Table>
      )}
      <h2>Operations</h2>
      {operations.length === 0 ? <Empty>No operations.</Empty> : (
        <Table head={['Date', 'Operation', 'Surgeon', 'Theatre', 'Status']}>{operations.map((o) => (
          <tr key={o.id}><td className="num">{dateTime(o.startsAt)}</td><td>{o.procedure}</td><td>{o.surgeon}</td><td>{o.theatre}</td>
            <td><span className={`tag ${operationStates[o.state][0]}`}>{operationStates[o.state][1]}</span> {o.cancelReason && <small>{o.cancelReason}</small>}</td></tr>
        ))}</Table>
      )}
    </>
  )
}

export const PrintButton = () => <button className="secondary" onClick={() => window.print()}><Printer size={18} aria-hidden />Print</button>

export const Letterhead = ({ title, children }: { title: string; children?: React.ReactNode }) => (
  <header><div className="brand"><img src="/icon.svg" alt="" width="34" height="34" /><span>Wardwren</span></div><div><h2>{title}</h2>{children}</div></header>
)

export function SummaryPage() {
  const from = useLive<Summary>(`/api/admissions/${useParams().id}/summary`)
  return (
    <Page title="Discharge summary" actions={<>{from.data && <Link className="button secondary" to={`/patients/${from.data.patientId}/history`}>Open patient record</Link>}<PrintButton /></>}>
      <Loaded from={from}>{(s) => (
        <article className="document">
          <Letterhead title="Discharge summary"><small>Written by {s.doctor || 'unknown'}, {dateTime(s.dischargedAt)}</small></Letterhead>
          <dl>
            <dt>Patient</dt><dd><strong>{s.patient}</strong> <span className="num">{s.mrn}</span></dd>
            <dt>Born</dt><dd>{s.dob || 'Unknown'}, <span className="cap">{s.sex}</span></dd>
            <dt>Allergies</dt><dd>{s.allergies ? <Allergies text={s.allergies} /> : 'None recorded'}</dd>
            <dt>Stay</dt><dd>{s.ward}, {dateTime(s.admittedAt)} to {dateTime(s.dischargedAt)}</dd>
            <dt>Reason</dt><dd>{s.reason}</dd>
          </dl>
          <dl>
            <dt>Diagnosis</dt><dd><strong>{s.diagnosis}</strong></dd>
            <dt>Treatment</dt><dd className="pre">{s.treatment}</dd>
            {s.operations.length > 0 && <><dt>Operations</dt><dd>{s.operations.join(', ')}</dd></>}
            <dt>Medicines at discharge</dt><dd>{s.medicines.length ? s.medicines.map((m) => <div key={m}>{m}</div>) : 'None'}</dd>
            <dt>Instructions</dt><dd className="pre">{s.instructions}</dd>
            <dt>Follow-up</dt><dd>{s.followUpOn ? longDate(s.followUpOn) : 'None planned'}</dd>
          </dl>
          <small>Demonstration project. Not for clinical use.</small>
        </article>
      )}</Loaded>
    </Page>
  )
}
