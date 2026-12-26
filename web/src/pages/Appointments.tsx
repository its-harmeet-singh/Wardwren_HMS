import { ChevronLeft, ChevronRight, Plus } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { post, type Appointment, type Department, type Doctor, type Patient } from '../api'
import { useLive } from '../live'
import { PatientPicker } from '../PatientPicker'
import { useSession } from '../session'
import { ConfirmButton, Dialog, Empty, ErrorNote, Field, Form, Loaded, Page, addDays, clock, dayOf, longDate, momentOf, useAction, useNow } from '../ui'

const slots = Array.from({ length: 32 }, (_, i) => ({ hour: 9 + Math.floor(i / 4), minute: (i % 4) * 15 }))
const slotTime = (day: string, s: { hour: number; minute: number }) => momentOf(day, s.hour, s.minute)
const states = { booked: 'Booked', arrived: 'Arrived', completed: 'Seen', missed: 'Did not come' }

export function Appointments() {
  const { me, can } = useSession()
  const [day, setDay] = useState(() => dayOf(Date.now()))
  const doctors = useLive<Doctor[]>('/api/doctors', 'staff')
  const from = useLive<Appointment[]>(`/api/appointments?day=${day}`, 'appointments')
  const [open, setOpen] = useState(0)
  const [booking, setBooking] = useState<{ doctorId?: number; startsAt?: number } | null>(null)
  const now = useNow(30_000)
  const move = (days: number) => setDay(addDays(day, days))
  // A doctor sees their own day; reception sees everyone's.
  const columns = doctors.data?.filter((d) => me.role !== 'doctor' || d.id === me.id) ?? []
  const chosen = from.data?.find((a) => a.id === open)
  return (
    <Page title="Appointments" about={longDate(day)} actions={<>
      <button className="secondary icon" aria-label="Previous day" onClick={() => move(-1)}><ChevronLeft size={18} aria-hidden /></button>
      <input type="date" aria-label="Day" required value={day} onChange={(e) => e.target.value && setDay(e.target.value)} />
      <button className="secondary icon" aria-label="Next day" onClick={() => move(1)}><ChevronRight size={18} aria-hidden /></button>
      <button className="secondary" onClick={() => setDay(dayOf(Date.now()))}>Today</button>
      {can('appointment.manage') && <button onClick={() => setBooking({})}><Plus size={18} aria-hidden />Book</button>}
    </>}>
      <Loaded from={from}>{(list) => columns.length === 0 ? <Empty>No doctors yet. An admin can add them under Staff and wards.</Empty> : (
        <div className="day" tabIndex={0} role="region" aria-label="Appointments by time and doctor"><table>
          <thead><tr><th scope="col">Time</th>{columns.map((d) => <th scope="col" key={d.id}>{d.name}</th>)}</tr></thead>
          <tbody>{slots.map((s) => {
            const at = slotTime(day, s)
            return (
              <tr key={at} className={at < now ? 'past' : ''}>
                <th scope="row">{clock(at)}</th>
                {columns.map((d) => {
                  const a = list.find((x) => x.doctorId === d.id && x.startsAt === at && x.state !== 'missed') ?? list.find((x) => x.doctorId === d.id && x.startsAt === at)
                  return (
                    <td key={d.id}>
                      {a ? <button className={`slot ${a.state}`} onClick={() => setOpen(a.id)}><strong>{a.patient}</strong><small>{states[a.state]}</small></button>
                        : can('appointment.manage') && at > now && <button className="slot open" aria-label={`Book ${d.name} at ${clock(at)}`} onClick={() => setBooking({ doctorId: d.id, startsAt: at })}><Plus size={16} aria-hidden />Book</button>}
                    </td>
                  )
                })}
              </tr>
            )
          })}</tbody>
        </table></div>
      )}</Loaded>
      {chosen && <Details a={chosen} onClose={() => setOpen(0)} />}
      {booking && <BookForm {...booking} onClose={() => setBooking(null)} />}
    </Page>
  )
}

function Details({ a, onClose }: { a: Appointment; onClose: () => void }) {
  const { can } = useSession()
  const action = useAction()
  const [token, setToken] = useState('')
  const now = useNow(30_000)
  const close = async (state: string, done: string) => { if (await action.run(() => post(`/api/appointments/${a.id}/close`, { state }), done)) onClose() }
  return (
    <Dialog title={`${clock(a.startsAt)} with ${a.doctor}`} onClose={onClose}>
      <dl>
        <dt>Patient</dt><dd><Link to={`/patients/${a.patientId}`}>{a.patient}</Link> <small className="num">{a.mrn}</small></dd>
        <dt>Department</dt><dd>{a.department}</dd><dt>Reason</dt><dd>{a.reason}</dd><dt>Status</dt><dd>{states[a.state]}</dd>
      </dl>
      {token && <><p>Checked in. Their token is</p><p className="big-token">{token}</p></>}
      {can('appointment.manage') && a.state === 'booked' && (
        <div className="actions">
          {dayOf(a.startsAt) === dayOf(now) && <button disabled={action.busy} onClick={() => action.run(async () => setToken((await post<{ label: string }>(`/api/appointments/${a.id}/checkin`)).label))}>Check in</button>}
          {a.startsAt < now && <button className="secondary" disabled={action.busy} onClick={() => close('missed', 'Marked as missed')}>Did not come</button>}
          <ConfirmButton label="Cancel appointment" confirm="Cancel this appointment" keep="Keep it" busy={action.busy} onConfirm={() => close('cancelled', 'Appointment cancelled')} />
        </div>
      )}
      <ErrorNote>{action.error}</ErrorNote>
    </Dialog>
  )
}

export function BookForm({ patient, doctorId, startsAt, onClose }: { patient?: Patient; doctorId?: number; startsAt?: number; onClose: () => void }) {
  const action = useAction()
  const doctors = useLive<Doctor[]>('/api/doctors', 'staff')
  const deps = useLive<Department[]>('/api/departments')
  const [who, setWho] = useState(patient)
  const [doctor, setDoctor] = useState(doctorId ?? 0)
  const [day, setDay] = useState(() => dayOf(startsAt ?? Date.now()))
  const [time, setTime] = useState(startsAt ?? 0)
  const booked = useLive<Appointment[]>(`/api/appointments?day=${day}`, 'appointments')
  const doc = doctor || doctors.data?.[0]?.id || 0
  const free = slots.map((s) => slotTime(day, s)).filter((at) => at > Date.now() && !booked.data?.some((a) => a.doctorId === doc && a.startsAt === at && a.state !== 'missed'))
  const at = free.includes(time) ? time : free[0]
  return (
    <Dialog title="Book appointment" onClose={onClose}>
      <Form submit="Book appointment" action={action} onSubmit={async (f) => {
        if (await action.run(async () => {
          if (!who) throw new Error('Choose a patient first')
          if (!at) throw new Error('No free times on this day. Try another day.')
          await post('/api/appointments', { patientId: who.id, doctorId: doc, departmentId: Number(f.get('department')), startsAt: at, reason: f.get('reason') })
        }, 'Appointment booked')) onClose()
      }}>
        {who ? <div className="line"><span><strong>{who.name}</strong> <small className="num">{who.mrn}</small></span>{!patient && <button type="button" className="secondary" onClick={() => setWho(undefined)}>Change</button>}</div>
          : <div className="field"><span>Patient</span><PatientPicker label="Search name, ID or phone" onPick={setWho} /></div>}
        <Field label="Doctor"><select value={doc} onChange={(e) => setDoctor(Number(e.target.value))}>{doctors.data?.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}</select></Field>
        <Field label="Department"><select name="department">{deps.data?.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}</select></Field>
        <div className="grid">
          <Field label="Day"><input type="date" required min={dayOf(Date.now())} value={day} onChange={(e) => e.target.value && setDay(e.target.value)} /></Field>
          <Field label="Time" hint={`${free.length} times free`}><select value={at ?? ''} onChange={(e) => setTime(Number(e.target.value))} disabled={free.length === 0}>{free.map((t) => <option key={t} value={t}>{clock(t)}</option>)}</select></Field>
        </div>
        <Field label="Reason"><input name="reason" required maxLength={500} /></Field>
      </Form>
    </Dialog>
  )
}
