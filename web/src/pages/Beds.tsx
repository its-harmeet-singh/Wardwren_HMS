import { useState } from 'react'
import { Link } from 'react-router-dom'
import { post, type Admission, type Bed, type BedState, type Ward } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { DischargeForm } from './Discharge'
import { Allergies, ConfirmButton, Dialog, Empty, ErrorNote, Field, Form, Loaded, Page, Panel, bedStates, clock, duration, useAction, useNow } from '../ui'

function State({ state, count }: { state: BedState; count?: number }) {
  const { name, icon: Icon } = bedStates[state]
  return <span className={`key ${state}`}><Icon size={15} aria-hidden />{name}{count !== undefined && <strong className="num">{count}</strong>}</span>
}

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
    <Page title="Beds" actions={<div className="legend">{(Object.keys(bedStates) as BedState[]).map((s) => <State key={s} state={s} count={count(s)} />)}</div>}>
      {waiting.length > 0 && (
        <Panel title={`Waiting for a bed (${waiting.length})`}><div className="stack divided">
          {waiting.map((a) => (
            <div className="line" key={a.id}>
              <span className="tags"><Link to={`/patients/${a.patientId}`}>{a.patient}</Link><span>{a.ward}</span><span className="muted">{a.reason}, waiting {duration(now - a.requestedAt)}</span><Allergies text={a.allergies} /></span>
              <span className="actions">
                {can('admission.request') && <CancelButton admissionId={a.id} />}
                {can('bed.assign') && <button onClick={() => setAssigning(a.id)}>Assign bed</button>}
              </span>
            </div>
          ))}
        </div></Panel>
      )}
      <Loaded from={beds}>{(all) => all.length === 0 ? <Empty>No beds yet. An admin can add wards and beds.</Empty> : <>{wards.data?.map((w) => {
        const here = all.filter((b) => b.wardId === w.id)
        return (
          <Panel key={w.id} title={w.name} aside={<small>{here.filter((b) => b.state === 'free').length} of {here.length} free</small>}>
            <div className="beds">{here.map((b) => {
              const { name, icon: Icon } = bedStates[b.state]
              return (
                <button key={b.id} className={`bed ${b.state}`} onClick={() => setBedId(b.id)}>
                  <header><strong className="num">{b.code}</strong><Icon size={16} aria-hidden /></header>
                  <span>{b.patient ?? name}</span>
                  {b.state === 'reserved' && <small>{b.reservedUntil ? `Held until ${clock(b.reservedUntil)}` : 'Reserved'}</small>}
                </button>
              )
            })}</div>
          </Panel>
        )
      })}</>}</Loaded>
      {bed && <BedDialog bed={bed} beds={beds.data ?? []} onClose={() => setBedId(0)} />}
      {assign && <ChooseBed title={`Assign a bed to ${assign.patient}`} submit="Reserve bed" done="Bed reserved" beds={beds.data ?? []} preferWard={assign.wardId}
        onChoose={(id) => post(`/api/admissions/${assign.id}/reserve`, { bedId: id })} onClose={() => setAssigning(0)} />}
    </Page>
  )
}

function CancelButton({ admissionId }: { admissionId: number }) {
  const action = useAction()
  return <><ErrorNote>{action.error}</ErrorNote><ConfirmButton label="Cancel request" confirm="Cancel this request" keep="Keep it" busy={action.busy} onConfirm={() => action.run(() => post(`/api/admissions/${admissionId}/cancel`), 'Request cancelled')} /></>
}

function ChooseBed({ title, submit, done, beds, preferWard, onChoose, onClose }: {
  title: string; submit: string; done: string; beds: Bed[]; preferWard: number; onChoose: (bedId: number) => Promise<unknown>; onClose: () => void
}) {
  const action = useAction()
  const free = beds.filter((b) => b.state === 'free').sort((a, b) => Number(b.wardId === preferWard) - Number(a.wardId === preferWard))
  return (
    <Dialog title={title} onClose={onClose}>
      {/* The error stays visible even if the last free bed has just gone. */}
      {free.length === 0 ? <><p>No beds are free.</p><ErrorNote>{action.error}</ErrorNote></> : (
        <Form submit={submit} action={action} onSubmit={async (f) => { if (await action.run(() => onChoose(Number(f.get('bed'))), done)) onClose() }}>
          <Field label="Free beds" hint="Beds in the requested ward come first"><select name="bed" required>{free.map((b) => <option key={b.id} value={b.id}>{b.code}</option>)}</select></Field>
        </Form>
      )}
    </Dialog>
  )
}

function BedDialog({ bed, beds, onClose }: { bed: Bed; beds: Bed[]; onClose: () => void }) {
  const { can } = useSession()
  const action = useAction()
  const [moving, setMoving] = useState(false)
  const [leaving, setLeaving] = useState(false)
  const act = async (path: string, done: string, body?: unknown) => { if (await action.run(() => post(path, body), done)) onClose() }
  const admission = `/api/admissions/${bed.admissionId}`
  if (leaving && bed.patientId && bed.admissionId) return <DischargeForm patientId={bed.patientId} name={bed.patient ?? ''} admissionId={bed.admissionId} onClose={onClose} />
  if (moving) return <ChooseBed title={`Transfer ${bed.patient}`} submit="Transfer" done="Patient transferred" beds={beds} preferWard={bed.wardId} onChoose={(id) => post(`${admission}/transfer`, { bedId: id })} onClose={onClose} />
  return (
    <Dialog title={`Bed ${bed.code}`} onClose={onClose}>
      <p className="tags"><State state={bed.state} />{bed.patient && (can('patient.read') ? <Link to={`/patients/${bed.patientId}`}>{bed.patient}</Link> : bed.patient)}</p>
      <div className="actions">
        {bed.state === 'occupied' && bed.admissionId && can('vitals.view') && <Link className="button" to={`/monitor/${bed.admissionId}`}>View vitals</Link>}
        {bed.state === 'occupied' && can('bed.assign') && <button className="secondary" onClick={() => setMoving(true)}>Transfer to another bed</button>}
        {bed.state === 'occupied' && can('admission.request') && <button className="secondary" onClick={() => setLeaving(true)}>Discharge</button>}
        {bed.state === 'reserved' && can('bed.assign') && <button disabled={action.busy} onClick={() => act(`${admission}/arrive`, 'Patient admitted')}>Patient has arrived</button>}
        {bed.state === 'reserved' && can('admission.request') && <ConfirmButton label="Cancel admission" confirm="Cancel this admission" keep="Keep it" busy={action.busy} onConfirm={() => act(`${admission}/cancel`, 'Admission cancelled')} />}
        {bed.state === 'cleaning' && can('bed.assign') && <button disabled={action.busy} onClick={() => act(`/api/beds/${bed.id}/clean`, `${bed.code} is free`)}>Mark as clean</button>}
        {bed.state === 'free' && can('ward.manage') && <button className="secondary" disabled={action.busy} onClick={() => act(`/api/beds/${bed.id}/service`, `${bed.code} is out of service`, { inService: false })}>Take out of service</button>}
        {bed.state === 'out_of_service' && can('ward.manage') && <button disabled={action.busy} onClick={() => act(`/api/beds/${bed.id}/service`, `${bed.code} is back in service`, { inService: true })}>Return to service</button>}
      </div>
      <ErrorNote focus>{action.error}</ErrorNote>
    </Dialog>
  )
}
