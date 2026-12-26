import { Activity, FileText, History, FlaskConical, IdCard, Pill, Plus } from 'lucide-react'
import { useState } from 'react'
import { NavLink, Navigate, useNavigate, useParams } from 'react-router-dom'
import { post, put, type Chart, type Department, type Patient, type Ward } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Allergies, Dialog, Empty, Field, Form, Loaded, Page, Panel, age, dayOf, useAction } from '../ui'
import { BookForm } from './Appointments'
import { LabTab, MedicinesTab, NotesTab } from './ChartTabs'
import { DischargeForm, HistoryTab } from './Discharge'
import { InsurancePanel } from './Billing'
import { VitalsPanel } from './Monitor'
import { OperationForm } from './Theatre'
import { PatientForm, where } from './Patients'

const tabs = [
  { key: '', name: 'Details', icon: IdCard }, { key: 'notes', name: 'Notes', icon: FileText }, { key: 'medicines', name: 'Medicines', icon: Pill },
  { key: 'lab', name: 'Lab results', icon: FlaskConical }, { key: 'vitals', name: 'Vitals', icon: Activity },
  { key: 'history', name: 'Stays and operations', icon: History },
]

export function PatientPage() {
  const params = useParams()
  const id = Number(params.id)
  const tab = params.tab ?? ''
  const { can } = useSession()
  const from = useLive<Patient>(`/api/patients/${id}`, 'patients', 'beds')
  const chart = useLive<Chart>(can('chart.view') ? `/api/patients/${id}/chart` : null, 'chart')
  const [open, setOpen] = useState<'edit' | 'token' | 'emergency' | 'admit' | 'book' | 'operate' | 'discharge' | null>(null)
  const close = () => setOpen(null)
  if (tab && (!can('chart.view') || !tabs.some((t) => t.key === tab))) return <Navigate to={`/patients/${id}`} replace />
  return (
    <Loaded from={from}>{(p) => (
      <Page title={p.name} actions={<>
        {can('appointment.manage') && <button className="secondary" onClick={() => setOpen('book')}>Book appointment</button>}
        {can('queue.issue') && <button className="secondary" onClick={() => setOpen('token')}>Issue token</button>}
        {can('emergency.arrive') && p.admissionState !== 'active' && <button className="secondary" onClick={() => setOpen('emergency')}>Send to emergency</button>}
        {can('admission.request') && !p.admissionState && <button className="secondary" onClick={() => setOpen('admit')}>Request admission</button>}
        {can('theatre.schedule') && <button className="secondary" onClick={() => setOpen('operate')}>Plan operation</button>}
        {can('admission.request') && p.admissionState === 'active' && <button className="secondary" onClick={() => setOpen('discharge')}>Discharge</button>}
        {can('patient.write') && <button onClick={() => setOpen('edit')}>Edit details</button>}
      </>}>
        <section className={p.allergies ? 'card identity has-allergy' : 'card identity'} aria-label="Patient summary">
          <div className="tags"><span className="num">{p.mrn}</span><span>{age(p.dob)}</span><span className="cap">{p.sex}</span><span>{where(p)}</span>
            {p.provisional && <span className="tag warn">Identity not confirmed</span>}</div>
          {p.allergies ? <Allergies text={p.allergies} /> : <span className="muted">No allergies recorded</span>}
        </section>
        {can('chart.view') && (
          <nav className="tabs" aria-label="Patient record">
            {tabs.map((t) => <NavLink key={t.key} end to={`/patients/${id}${t.key && `/${t.key}`}`}><t.icon size={17} aria-hidden />{t.name}</NavLink>)}
          </nav>
        )}
        {tab === '' && <Panel title="Details">
          <dl>
            <dt>Date of birth</dt><dd>{p.dob || 'Unknown'}</dd>
            <dt>Blood group</dt><dd>{p.bloodGroup || 'Unknown'}</dd>
            <dt>Phone</dt><dd>{p.phone || '–'}</dd>
            <dt>Address</dt><dd>{p.address || '–'}</dd>
            <dt>Emergency contact</dt><dd>{p.emergencyContact || '–'}</dd>
            <dt>Registered</dt><dd>{dayOf(p.createdAt)}</dd>
          </dl>
        </Panel>}
        {tab === '' && can('insurance.edit') && <InsurancePanel patientId={p.id} />}
        {tab === 'history' && <Loaded from={chart}>{(c) => <HistoryTab stays={c.stays} operations={c.operations} />}</Loaded>}
        {tab === 'notes' && <Loaded from={chart}>{(c) => <NotesTab patient={p} notes={c.notes} />}</Loaded>}
        {tab === 'medicines' && <Loaded from={chart}>{(c) => <MedicinesTab patient={p} list={c.prescriptions} />}</Loaded>}
        {tab === 'lab' && <Loaded from={chart}>{(c) => <LabTab patient={p} list={c.lab} />}</Loaded>}
        {tab === 'vitals' && (p.admissionState === 'active' ? <VitalsPanel admissionId={p.admissionId} /> : <Empty>Vitals are recorded while a patient is on a ward.</Empty>)}
        {open === 'edit' && <PatientForm title="Edit details" patient={p} onClose={close} onSave={(input) => put(`/api/patients/${p.id}`, input)} />}
        {open === 'book' && <BookForm patient={p} onClose={close} />}
        {open === 'operate' && <OperationForm patient={p} onClose={close} />}
        {open === 'discharge' && <DischargeForm patientId={p.id} name={p.name} admissionId={p.admissionId} onClose={close} />}
        {open === 'token' && <TokenForm patient={p} onClose={close} />}
        {open === 'emergency' && <EmergencyForm patient={p} onClose={close} />}
        {open === 'admit' && <AdmitForm patientId={p.id} name={p.name} onClose={close} />}
      </Page>
    )}</Loaded>
  )
}

function TokenForm({ patient, onClose }: { patient: Patient; onClose: () => void }) {
  const action = useAction()
  const deps = useLive<Department[]>('/api/departments')
  const [label, setLabel] = useState('')
  return (
    <Dialog title="Issue outpatient token" onClose={onClose}>
      {label ? <><p className="big-token">{label}</p><button onClick={onClose}>Done</button></> : (
        <Form submit="Issue token" action={action} onSubmit={(f) => action.run(async () => {
          setLabel((await post<{ label: string }>('/api/tokens', { patientId: patient.id, departmentId: Number(f.get('department')) })).label)
        })}>
          <Field label="Department"><select name="department" required>{deps.data?.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}</select></Field>
        </Form>
      )}
    </Dialog>
  )
}

function EmergencyForm({ patient, onClose }: { patient: Patient; onClose: () => void }) {
  const action = useAction()
  const go = useNavigate()
  return (
    <Dialog title="Emergency arrival" onClose={onClose}>
      <Form submit="Add to emergency queue" action={action} onSubmit={(f) => action.run(async () => {
        await post('/api/emergency', { patientId: patient.id, complaint: f.get('complaint') })
        go('/emergency')
      }, 'Added to the emergency queue')}>
        <Field label="Main problem"><input name="complaint" required maxLength={500} autoFocus /></Field>
      </Form>
    </Dialog>
  )
}

export function AdmitForm({ patientId, name, onClose }: { patientId: number; name: string; onClose: () => void }) {
  const action = useAction()
  const wards = useLive<Ward[]>('/api/wards', 'beds')
  return (
    <Dialog title={`Request admission for ${name}`} onClose={onClose}>
      <Form submit="Request bed" action={action} onSubmit={async (f) => {
        if (await action.run(() => post('/api/admissions', { patientId, wardId: Number(f.get('ward')), reason: f.get('reason') }), 'Bed requested')) onClose()
      }}>
        <Field label="Ward"><select name="ward" required>{wards.data?.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}</select></Field>
        <Field label="Reason"><input name="reason" required maxLength={500} /></Field>
      </Form>
    </Dialog>
  )
}

export const AddButton = ({ onClick, children }: { onClick: () => void; children: string }) => <button onClick={onClick}><Plus size={18} aria-hidden />{children}</button>
