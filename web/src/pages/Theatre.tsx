import { AlarmClock, Check, Plus } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { post, type Doctor, type Named, type Operation, type Patient, type Procedure } from '../api'
import { useLive } from '../live'
import { PatientPicker } from '../PatientPicker'
import { useSession } from '../session'
import { Allergies, DayPicker, Dialog, Empty, ErrorNote, Field, Form, Loaded, Page, Panel, clock, dayOf, duration, longDate, momentOf, useAction, useNow } from '../ui'

export const operationStates: Record<Operation['state'], [string, string]> = {
  scheduled: ['', 'Planned'], in_theatre: ['info', 'In theatre'], recovery: ['info', 'In recovery'], done: ['ok', 'Finished'], cancelled: ['', 'Cancelled'],
}

export function Theatre() {
  const { can } = useSession()
  const [day, setDay] = useState(() => dayOf(Date.now()))
  const theatres = useLive<Named[]>('/api/theatres')
  const from = useLive<Operation[]>(`/api/operations?day=${day}`, 'theatre')
  const [open, setOpen] = useState<{ id: number; what: 'start' | 'cancel' } | null>(null)
  const [planning, setPlanning] = useState(false)
  const action = useAction()
  const now = useNow(10_000)
  const chosen = from.data?.find((o) => o.id === open?.id)
  const move = (o: Operation, to: string, done: string) => action.run(async () => { await post(`/api/operations/${o.id}/${to}`); await from.reload() }, done)
  return (
    <Page title="Theatres" about={longDate(day)} actions={<>
      <DayPicker day={day} onChange={setDay} />
      {can('theatre.schedule') && <button onClick={() => setPlanning(true)}><Plus size={18} aria-hidden />Plan operation</button>}
    </>}>
      <ErrorNote>{action.error}</ErrorNote>
      <Loaded from={from}>{(all) => (
        <div className="columns">{theatres.data?.map((t) => {
          const list = all.filter((o) => o.theatreId === t.id)
          const current = list.find((o) => o.state === 'in_theatre')
          return (
            <Panel key={t.id} title={t.name} aside={current ? <span className="tag info">In use</span> : <span className="tag ok">Free</span>}>
              {list.length === 0 && <Empty>No operations on this day.</Empty>}
              {list.map((o) => {
                const over = o.state === 'in_theatre' && now > o.endsAt
                const late = o.state === 'scheduled' && now > o.startsAt
                return (
                  <article key={o.id} className={`op ${o.state} ${over ? 'overrun' : ''}`} aria-label={`${o.procedure}, ${o.patient}`}>
                    <div className="line"><strong className="num">{clock(o.startsAt)}–{clock(o.endsAt)}</strong><span className={`tag ${operationStates[o.state][0]}`}>{operationStates[o.state][1]}</span></div>
                    <h3>{o.procedure}</h3>
                    <div className="tags"><Link to={`/patients/${o.patientId}/history`}>{o.patient}</Link><Allergies text={o.allergies} /></div>
                    <small>{o.surgeon}</small>
                    {over && <span className="tags late"><AlarmClock size={16} aria-hidden />{duration(now - o.endsAt)} over the planned time</span>}
                    {late && <span className="tags late"><AlarmClock size={16} aria-hidden />{duration(now - o.startsAt)} late to start</span>}
                    {o.cancelReason && <small>Reason: {o.cancelReason}</small>}
                    <div className="actions">
                      {o.state === 'scheduled' && can('theatre.run') && o.startsAt - now <= 3_600_000 && <button onClick={() => setOpen({ id: o.id, what: 'start' })}>Start</button>}
                      {o.state === 'scheduled' && can('theatre.schedule') && <button className="secondary" onClick={() => setOpen({ id: o.id, what: 'cancel' })}>Cancel</button>}
                      {o.state === 'in_theatre' && can('theatre.run') && <button disabled={action.busy} onClick={() => move(o, 'finish', 'Moved to recovery')}>Move to recovery</button>}
                      {o.state === 'recovery' && can('theatre.run') && <button className="secondary" disabled={action.busy} onClick={() => move(o, 'recovered', 'Recovery finished')}>Recovery finished</button>}
                    </div>
                  </article>
                )
              })}
            </Panel>
          )
        })}</div>
      )}</Loaded>
      {chosen && open?.what === 'start' && <StartForm operation={chosen} onClose={() => setOpen(null)} />}
      {chosen && open?.what === 'cancel' && <CancelForm operation={chosen} onClose={() => setOpen(null)} />}
      {planning && <OperationForm day={day} onClose={() => setPlanning(false)} />}
    </Page>
  )
}

const checks = [['identity', 'Patient identity confirmed'], ['site', 'Operation and site confirmed'], ['consent', 'Consent signed']] as const

export function StartForm({ operation: o, onClose }: { operation: Operation; onClose: () => void }) {
  const action = useAction()
  const [done, setDone] = useState<string[]>([])
  return (
    <Dialog title="Safety checks" onClose={onClose}>
      <p><strong>{o.procedure}</strong> for {o.patient} <span className="num">{o.mrn}</span></p>
      {o.allergies ? <p><Allergies text={o.allergies} /></p> : <p className="muted">No allergies recorded</p>}
      <div className="checks" role="group" aria-label="Safety checks">
        {checks.map(([key, text]) => <label className="check" key={key}><input type="checkbox" checked={done.includes(key)} onChange={(e) => setDone(e.target.checked ? [...done, key] : done.filter((k) => k !== key))} />{text}</label>)}
      </div>
      <ErrorNote focus>{action.error}</ErrorNote>
      <button disabled={action.busy || done.length < checks.length} onClick={async () => {
        if (await action.run(() => post(`/api/operations/${o.id}/start`, Object.fromEntries(done.map((k) => [k, true]))), 'Operation started')) onClose()
      }}><Check size={18} aria-hidden />Start operation</button>
    </Dialog>
  )
}

function CancelForm({ operation: o, onClose }: { operation: Operation; onClose: () => void }) {
  const action = useAction()
  return (
    <Dialog title="Cancel operation" onClose={onClose}>
      <p><strong>{o.procedure}</strong> for {o.patient}, {clock(o.startsAt)}</p>
      <Form submit="Cancel this operation" action={action} onSubmit={async (f) => {
        if (await action.run(() => post(`/api/operations/${o.id}/cancel`, { reason: f.get('reason') }), 'Operation cancelled')) onClose()
      }}><Field label="Reason"><input name="reason" required maxLength={500} autoFocus /></Field></Form>
    </Dialog>
  )
}

const times = Array.from({ length: 96 }, (_, i) => [Math.floor(i / 4), (i % 4) * 15] as const)
const lengths = [30, 45, 60, 90, 120, 180, 240, 360]

export function OperationForm({ patient, day: firstDay, onClose }: { patient?: Patient; day?: string; onClose: () => void }) {
  const { me } = useSession()
  const action = useAction()
  const theatres = useLive<Named[]>('/api/theatres')
  const procedures = useLive<Procedure[]>('/api/procedures')
  const doctors = useLive<Doctor[]>('/api/doctors', 'staff')
  const today = dayOf(Date.now())
  const [who, setWho] = useState(patient)
  const [day, setDay] = useState(firstDay && firstDay > today ? firstDay : today)
  const [procedure, setProcedure] = useState(0)
  const [minutes, setMinutes] = useState(60)
  const [theatre, setTheatre] = useState(0)
  const [time, setTime] = useState(0)
  const booked = useLive<Operation[]>(`/api/operations?day=${day}`, 'theatre')
  const room = theatre || theatres.data?.[0]?.id || 0
  const length = minutes * 60_000
  const free = times.map(([h, m]) => momentOf(day, h, m)).filter((at) => at > Date.now() - 600_000
    && !booked.data?.some((o) => o.theatreId === room && (o.state === 'scheduled' || o.state === 'in_theatre') && o.startsAt < at + length && o.endsAt > at))
  const at = free.includes(time) ? time : free.find((t) => t >= momentOf(day, 8, 0)) ?? free[0]
  const options = lengths.includes(minutes) ? lengths : [...lengths, minutes].sort((a, b) => a - b)
  return (
    <Dialog title="Plan operation" onClose={onClose}>
      <Form submit="Plan operation" action={action} onSubmit={async (f) => {
        if (await action.run(async () => {
          if (!who) throw new Error('Choose a patient first')
          if (!at) throw new Error('This theatre has no free time on this day')
          await post('/api/operations', { patientId: who.id, theatreId: room, surgeonId: Number(f.get('surgeon')), procedureId: procedure, startsAt: at, minutes })
        }, 'Operation planned')) onClose()
      }}>
        {who ? <div className="line"><span><strong>{who.name}</strong> <small className="num">{who.mrn}</small> <Allergies text={who.allergies} /></span>{!patient && <button type="button" className="secondary" onClick={() => setWho(undefined)}>Change</button>}</div>
          : <div className="field"><span>Patient</span><PatientPicker label="Search name, ID or phone" onPick={setWho} /></div>}
        <Field label="Procedure"><select required value={procedure || ''} onChange={(e) => {
          const id = Number(e.target.value)
          setProcedure(id)
          setMinutes(Math.ceil((procedures.data?.find((p) => p.id === id)?.minutes ?? 60) / 15) * 15)
        }}><option value="" disabled>Choose…</option>{procedures.data?.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select></Field>
        <Field label="Surgeon"><select key={doctors.data ? 1 : 0} name="surgeon" required defaultValue={me.id}>{doctors.data?.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}</select></Field>
        <div className="grid">
          <Field label="Theatre"><select required value={room} onChange={(e) => setTheatre(Number(e.target.value))}>{theatres.data?.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}</select></Field>
          <Field label="Length"><select value={minutes} onChange={(e) => setMinutes(Number(e.target.value))}>{options.map((m) => <option key={m} value={m}>{duration(m * 60_000)}</option>)}</select></Field>
          <Field label="Day"><input type="date" required min={today} value={day} onChange={(e) => e.target.value && setDay(e.target.value)} /></Field>
          <Field label="Start" hint="Only free times are listed"><select required value={at ?? ''} disabled={free.length === 0} onChange={(e) => setTime(Number(e.target.value))}>{free.map((t) => <option key={t} value={t}>{clock(t)}</option>)}</select></Field>
        </div>
      </Form>
    </Dialog>
  )
}
