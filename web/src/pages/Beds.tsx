import { useState } from 'react'
import { Link } from 'react-router-dom'
import { post, type Admission, type Bed, type BedState, type Ward } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Allergies, Dialog, ErrorNote, Field, Form, Loaded, Page, Panel, bedStates, clock, duration, useAction, useNow } from '../ui'

export function Beds() {
  const { can } = useSession()
  const wards = useLive<Ward[]>('/api/wards', 'beds')
  const beds = useLive<Bed[]>('/api/beds', 'beds')
  const admissions = useLive<Admission[]>(can('admission.view') ? '/api/admissions' : null, 'beds')
  const [bedId, setBedId] = useState(0)
  const [assigning, setAssigning] = useState(0)
  const now = useNow(10_000)
  const waiting = admissions.data?.filter((a) => a.state === 'requested') ?? []
  const bed = beds.data?.find((b) => b.id === bedId)
  const assign = waiting.find((a) => a.id === assigning)
  const count = (state: BedState) => beds.data?.filter((b) => b.state === state).length ?? 0
  return (
    <Page title="Beds" actions={<div className="legend">{(Object.keys(bedStates) as BedState[]).map((s) => <span key={s} className={`key ${s}`}>{bedStates[s]} <strong>{count(s)}</strong></span>)}</div>}>
      {waiting.length > 0 && (
        <Panel title="Waiting for a bed">
          {waiting.map((a) => (
            <div className="line" key={a.id}>
              <span><Link to={`/patients/${a.patientId}`}>{a.patient}</Link> → {a.ward} <span className="muted">{a.reason}, {duration(now - a.requestedAt)}</span> <Allergies text={a.allergies} /></span>
              <span className="actions">
                {can('bed.assign') && <button onClick={() => setAssigning(a.id)}>Assign bed</button>}
                {can('admission.request') && <CancelButton admissionId={a.id} />}
              </span>
            </div>
          ))}
        </Panel>
      )}
      <Loaded from={beds}>{(all) => <>{wards.data?.map((w) => (
        <Panel key={w.id} title={w.name}>
          <div className="beds">{all.filter((b) => b.wardId === w.id).map((b) => (
            <button key={b.id} className={`bed ${b.state}`} onClick={() => setBedId(b.id)}>
              <strong>{b.code}</strong><span>{b.patient ?? bedStates[b.state]}</span>
              {b.state === 'reserved' && <small>Reserved{b.reservedUntil ? ` until ${clock(b.reservedUntil)}` : ''}</small>}
            </button>
          ))}</div>
        </Panel>
      ))}</>}</Loaded>
      {bed && <BedDialog bed={bed} beds={beds.data ?? []} onClose={() => setBedId(0)} />}
      {assign && <ChooseBed title={`Assign a bed to ${assign.patient}`} submit="Reserve bed" beds={beds.data ?? []} preferWard={assign.wardId}
        onChoose={(id) => post(`/api/admissions/${assign.id}/reserve`, { bedId: id })} onClose={() => setAssigning(0)} />}
    </Page>
  )
}

function CancelButton({ admissionId }: { admissionId: number }) {
  const action = useAction()
  return <><button className="secondary" disabled={action.busy} onClick={() => action.run(() => post(`/api/admissions/${admissionId}/cancel`))}>Cancel request</button><ErrorNote>{action.error}</ErrorNote></>
}

function ChooseBed({ title, submit, beds, preferWard, onChoose, onClose }: {
  title: string; submit: string; beds: Bed[]; preferWard: number; onChoose: (bedId: number) => Promise<unknown>; onClose: () => void
}) {
  const action = useAction()
  const free = beds.filter((b) => b.state === 'free').sort((a, b) => Number(b.wardId === preferWard) - Number(a.wardId === preferWard))
  return (
    <Dialog title={title} onClose={onClose}>
      {/* The error stays visible even if the last free bed has just gone. */}
      {free.length === 0 ? <><p>No beds are free.</p><ErrorNote>{action.error}</ErrorNote></> : (
        <Form submit={submit} action={action} onSubmit={async (f) => { if (await action.run(() => onChoose(Number(f.get('bed'))))) onClose() }}>
          <Field label="Free beds"><select name="bed">{free.map((b) => <option key={b.id} value={b.id}>{b.code}</option>)}</select></Field>
        </Form>
      )}
    </Dialog>
  )
}

function BedDialog({ bed, beds, onClose }: { bed: Bed; beds: Bed[]; onClose: () => void }) {
  const { can } = useSession()
  const action = useAction()
  const [moving, setMoving] = useState(false)
  const act = async (path: string, body?: unknown) => { if (await action.run(() => post(path, body))) onClose() }
  const admission = `/api/admissions/${bed.admissionId}`
  if (moving) return <ChooseBed title={`Transfer ${bed.patient}`} submit="Transfer" beds={beds} preferWard={bed.wardId} onChoose={(id) => post(`${admission}/transfer`, { bedId: id })} onClose={onClose} />
  return (
    <Dialog title={`Bed ${bed.code}`} onClose={onClose}>
      <p><span className={`key ${bed.state}`}>{bedStates[bed.state]}</span> {bed.patient && <Link to={`/patients/${bed.patientId}`}>{bed.patient}</Link>}</p>
      <div className="stack">
        {bed.state === 'occupied' && bed.admissionId && can('vitals.view') && <Link className="button" to={`/monitor/${bed.admissionId}`}>View vitals</Link>}
        {bed.state === 'occupied' && can('bed.assign') && <button className="secondary" onClick={() => setMoving(true)}>Transfer to another bed</button>}
        {bed.state === 'occupied' && can('admission.request') && <button className="danger" disabled={action.busy} onClick={() => act(`${admission}/discharge`)}>Discharge {bed.patient}</button>}
        {bed.state === 'reserved' && can('bed.assign') && <button disabled={action.busy} onClick={() => act(`${admission}/arrive`)}>Patient has arrived</button>}
        {bed.state === 'reserved' && can('admission.request') && <button className="secondary" disabled={action.busy} onClick={() => act(`${admission}/cancel`)}>Cancel admission</button>}
        {bed.state === 'cleaning' && can('bed.assign') && <button disabled={action.busy} onClick={() => act(`/api/beds/${bed.id}/clean`)}>Mark as clean</button>}
        {bed.state === 'free' && can('ward.manage') && <button className="secondary" disabled={action.busy} onClick={() => act(`/api/beds/${bed.id}/service`, { inService: false })}>Take out of service</button>}
        {bed.state === 'out_of_service' && can('ward.manage') && <button disabled={action.busy} onClick={() => act(`/api/beds/${bed.id}/service`, { inService: true })}>Return to service</button>}
      </div>
      <ErrorNote>{action.error}</ErrorNote>
    </Dialog>
  )
}
