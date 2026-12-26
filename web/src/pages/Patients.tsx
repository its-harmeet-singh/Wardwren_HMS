import { UserPlus } from 'lucide-react'
import { useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { get, post, type Patient, type PatientInput } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Allergies, Dialog, Empty, Field, Form, Loaded, Notice, Page, Table, age, useAction } from '../ui'

export function Patients() {
  const { can } = useSession()
  const go = useNavigate()
  const [text, setText] = useState('')
  const [query, setQuery] = useState('')
  const [adding, setAdding] = useState(false)
  useEffect(() => { const id = setTimeout(() => setQuery(text), 200); return () => clearTimeout(id) }, [text])
  const from = useLive<Patient[]>(`/api/patients?q=${encodeURIComponent(query)}`, 'patients', 'beds')
  return (
    <Page title="Patients" about={query ? 'Up to 50 matches' : 'Most recently registered'} actions={<>
      <input type="search" placeholder="Hospital ID, name or phone" aria-label="Filter patients" value={text} onChange={(e) => setText(e.target.value)} />
      {can('patient.write') && <button onClick={() => setAdding(true)}><UserPlus size={18} aria-hidden />Register patient</button>}
    </>}>
      <Loaded from={from}>{(list) => list.length === 0 ? <Empty>No patients match. Check the spelling, or search by phone number.</Empty> : (
        <Table head={['Hospital ID', 'Name', 'Age', 'Allergies', 'Phone', 'Where']}>{list.map((p) => (
          <tr key={p.id}>
            <td className="num">{p.mrn}</td>
            <td><Link to={`/patients/${p.id}`}>{p.name}</Link> {p.provisional && <span className="tag warn">Identity not confirmed</span>}</td>
            <td>{age(p.dob)}</td><td>{p.allergies ? <Allergies text={p.allergies} /> : <span className="muted">None recorded</span>}</td>
            <td className="num">{p.phone || '–'}</td><td>{where(p)}</td>
          </tr>
        ))}</Table>
      )}</Loaded>
      {adding && <PatientForm title="Register patient" onClose={() => setAdding(false)} onSave={async (input) => {
        const { id } = await post<{ id: number }>('/api/patients', input)
        go(`/patients/${id}`)
      }} />}
    </Page>
  )
}

export function where(p: Patient) {
  if (p.admissionState === 'active') return `${p.ward}, ${p.bed}`
  return p.admissionState ? `Waiting for a bed in ${p.ward}` : 'Not admitted'
}

export function PatientForm({ title, patient, onSave, onClose }: {
  title: string; patient?: Patient; onSave: (input: PatientInput) => Promise<unknown>; onClose: () => void
}) {
  const action = useAction()
  const [similar, setSimilar] = useState<Patient[]>([])
  const [unknown, setUnknown] = useState(patient?.provisional ?? false)
  const save = async (f: FormData) => {
    const text = (k: string) => String(f.get(k) ?? '')
    const input: PatientInput = {
      name: text('name'), dob: text('dob'), sex: text('sex'), phone: text('phone'), address: text('address'), bloodGroup: text('bloodGroup'),
      allergies: text('allergies'), emergencyContact: text('emergencyContact'), provisional: unknown,
    }
    let found: Patient[] = []
    const saved = await action.run(async () => {
      if (!patient && similar.length === 0) {
        found = await get<Patient[]>(`/api/patients/similar?${new URLSearchParams({ name: input.name, dob: input.dob })}`)
      }
      if (found.length === 0) await onSave(input)
    })
    if (found.length > 0) setSimilar(found)
    else if (saved) onClose()
  }
  return (
    <Dialog title={title} onClose={onClose}>
      <Form submit={similar.length > 0 ? 'Register anyway' : 'Save patient'} action={action} onSubmit={save}>
        <label className="check"><input type="checkbox" checked={unknown} onChange={(e) => setUnknown(e.target.checked)} />Identity not yet known</label>
        <Field label="Full name" hint={unknown ? 'For example: Unknown male, about 40' : undefined}><input name="name" required maxLength={200} defaultValue={patient?.name} autoFocus /></Field>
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
        <Field label="Allergies" hint="Checked against every prescription. Leave empty if none are known."><input name="allergies" defaultValue={patient?.allergies} /></Field>
        <Field label="Address"><input name="address" defaultValue={patient?.address} /></Field>
        <Field label="Emergency contact"><input name="emergencyContact" defaultValue={patient?.emergencyContact} /></Field>
        {similar.length > 0 && (
          <Notice><strong>This person may already be registered</strong>
            <ul>{similar.map((p) => <li key={p.id}><Link to={`/patients/${p.id}`}>{p.mrn} {p.name}</Link>, born {p.dob}</li>)}</ul>
          </Notice>
        )}
      </Form>
    </Dialog>
  )
}
