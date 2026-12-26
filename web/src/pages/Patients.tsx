import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { get, post, put, type Department, type Patient, type PatientInput, type Ward } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Allergies, Dialog, Empty, Field, Form, Loaded, Page, Panel, age, useAction } from '../ui'

export function Patients() {
  const { can } = useSession()
  const go = useNavigate()
  const [text, setText] = useState('')
  const [query, setQuery] = useState('')
  const [adding, setAdding] = useState(false)
  useEffect(() => { const id = setTimeout(() => setQuery(text), 200); return () => clearTimeout(id) }, [text])
  const from = useLive<Patient[]>(`/api/patients?q=${encodeURIComponent(query)}`, 'patients', 'beds')
  return (
    <Page title="Patients" actions={can('patient.write') && <button onClick={() => setAdding(true)}>Register patient</button>}>
      <input className="search" type="search" placeholder="Search by hospital ID, name or phone" aria-label="Search patients" value={text} onChange={(e) => setText(e.target.value)} />
      <Loaded from={from}>{(list) => list.length === 0 ? <Empty>No patients match.</Empty> : (
        <table><thead><tr><th>ID</th><th>Name</th><th>Age</th><th>Phone</th><th>Where</th></tr></thead>
          <tbody>{list.map((p) => (
            <tr key={p.id}>
              <td className="num">{p.mrn}</td>
              <td><Link to={`/patients/${p.id}`}>{p.name}</Link> {p.provisional && <span className="tag urgent">Identity not confirmed</span>}</td>
              <td>{age(p.dob)}</td><td>{p.phone}</td><td>{where(p)}</td>
            </tr>
          ))}</tbody></table>
      )}</Loaded>
      {adding && <PatientForm title="Register patient" onClose={() => setAdding(false)} onSave={async (input) => {
        const { id } = await post<{ id: number }>('/api/patients', input)
        go(`/patients/${id}`)
      }} />}
    </Page>
  )
}

function where(p: Patient) {
  if (p.admissionState === 'active') return `${p.ward}, ${p.bed}`
  return p.admissionState ? `Waiting for a bed in ${p.ward}` : '–'
}

function PatientForm({ title, patient, onSave, onClose }: {
  title: string; patient?: Patient; onSave: (input: PatientInput) => Promise<unknown>; onClose: () => void
}) {
  const action = useAction()
  const [similar, setSimilar] = useState<Patient[]>([])
  const [unknown, setUnknown] = useState(patient?.provisional ?? false)
  const save = (f: FormData) => action.run(async () => {
    const text = (k: string) => String(f.get(k) ?? '')
    const input: PatientInput = {
      name: text('name'), dob: text('dob'), sex: text('sex'), phone: text('phone'), address: text('address'), bloodGroup: text('bloodGroup'),
      allergies: text('allergies'), emergencyContact: text('emergencyContact'), provisional: unknown,
    }
    if (!patient && similar.length === 0) {
      const found = await get<Patient[]>(`/api/patients/similar?${new URLSearchParams({ name: input.name, dob: input.dob })}`)
      if (found.length > 0) { setSimilar(found); return }
    }
    await onSave(input)
    onClose()
  })
  return (
    <Dialog title={title} onClose={onClose}>
      <Form submit={similar.length > 0 ? 'Register anyway' : 'Save'} action={action} onSubmit={save}>
        <label className="check"><input type="checkbox" checked={unknown} onChange={(e) => setUnknown(e.target.checked)} /> Identity not yet known</label>
        <Field label="Full name"><input name="name" required maxLength={200} defaultValue={patient?.name ?? ''} placeholder={unknown ? 'e.g. Unknown male, approx. 40' : ''} /></Field>
        <div className="grid">
          <Field label="Date of birth"><input name="dob" type="date" required={!unknown} defaultValue={patient?.dob} /></Field>
          <Field label="Sex"><select name="sex" defaultValue={patient?.sex ?? ''} required>
            <option value="" disabled>Choose…</option><option value="female">Female</option><option value="male">Male</option><option value="other">Other</option><option value="unknown">Unknown</option>
          </select></Field>
          <Field label="Phone"><input name="phone" type="tel" defaultValue={patient?.phone} /></Field>
          <Field label="Blood group"><select name="bloodGroup" defaultValue={patient?.bloodGroup ?? ''}>
            <option value="">Unknown</option>{['A+', 'A-', 'B+', 'B-', 'AB+', 'AB-', 'O+', 'O-'].map((b) => <option key={b}>{b}</option>)}
          </select></Field>
        </div>
        <Field label="Address"><input name="address" defaultValue={patient?.address} /></Field>
        <Field label="Allergies"><input name="allergies" defaultValue={patient?.allergies} placeholder="Leave empty if none known" /></Field>
        <Field label="Emergency contact"><input name="emergencyContact" defaultValue={patient?.emergencyContact} /></Field>
        {similar.length > 0 && (
          <div className="warning" role="alert">
            <strong>This person may already be registered:</strong>
            <ul>{similar.map((p) => <li key={p.id}><Link to={`/patients/${p.id}`}>{p.mrn} {p.name}</Link>, born {p.dob}</li>)}</ul>
          </div>
        )}
      </Form>
    </Dialog>
  )
}

export function PatientPage() {
  const id = Number(useParams().id)
  const { can } = useSession()
  const from = useLive<Patient>(`/api/patients/${id}`, 'patients', 'beds')
  const [open, setOpen] = useState<'edit' | 'token' | 'emergency' | 'admit' | null>(null)
  const close = () => setOpen(null)
  return (
    <Loaded from={from}>{(p) => (
      <Page title={p.name} actions={<>
        {can('queue.issue') && <button onClick={() => setOpen('token')}>Issue token</button>}
        {can('emergency.arrive') && p.admissionState !== 'active' && <button onClick={() => setOpen('emergency')}>Send to emergency</button>}
        {can('admission.request') && !p.admissionState && <button onClick={() => setOpen('admit')}>Request admission</button>}
        {can('patient.write') && <button className="secondary" onClick={() => setOpen('edit')}>Edit</button>}
      </>}>
        <p className="tags"><span className="num">{p.mrn}</span> <Allergies text={p.allergies} /> {p.provisional && <span className="tag urgent">Identity not confirmed</span>}</p>
        <Panel title="Details">
          <dl>
            <dt>Date of birth</dt><dd>{p.dob ? `${p.dob} (${age(p.dob)})` : 'Unknown'}</dd>
            <dt>Sex</dt><dd className="cap">{p.sex}</dd>
            <dt>Blood group</dt><dd>{p.bloodGroup || 'Unknown'}</dd>
            <dt>Allergies</dt><dd>{p.allergies || 'None recorded'}</dd>
            <dt>Phone</dt><dd>{p.phone || '–'}</dd>
            <dt>Address</dt><dd>{p.address || '–'}</dd>
            <dt>Emergency contact</dt><dd>{p.emergencyContact || '–'}</dd>
            <dt>Current location</dt><dd>{p.admissionState ? where(p) : 'Not admitted'} {p.admissionState === 'active' && can('vitals.view') && <Link to={`/monitor/${p.admissionId}`}>View vitals</Link>}</dd>
          </dl>
        </Panel>
        {open === 'edit' && <PatientForm title="Edit patient" patient={p} onClose={close} onSave={(input) => put(`/api/patients/${p.id}`, input)} />}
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
          <Field label="Department"><select name="department">{deps.data?.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}</select></Field>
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
      })}>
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
        if (await action.run(() => post('/api/admissions', { patientId, wardId: Number(f.get('ward')), reason: f.get('reason') }))) onClose()
      }}>
        <Field label="Ward"><select name="ward">{wards.data?.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}</select></Field>
        <Field label="Reason"><input name="reason" required maxLength={500} /></Field>
      </Form>
    </Dialog>
  )
}
