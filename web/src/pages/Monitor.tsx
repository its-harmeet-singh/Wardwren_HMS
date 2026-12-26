import { useState, type PointerEvent } from 'react'
import { Link, useParams } from 'react-router-dom'
import { post, type Admission, type Monitor as Row, type Vitals, type Ward } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Allergies, Dialog, Empty, Field, Form, Loaded, Page, Severity, Table, clock, duration, useAction, useNow } from '../ui'
import { AddButton } from './Patient'

export function Monitor() {
  const { me } = useSession()
  const wards = useLive<Ward[]>('/api/wards', 'beds')
  const from = useLive<Row[]>('/api/monitor', 'vitals', 'beds')
  const [ward, setWard] = useState(me.wardId)
  const now = useNow()
  return (
    <Page title="Vitals" about="Latest reading for each patient, most unwell first" actions={
      <select aria-label="Ward" value={ward} onChange={(e) => setWard(Number(e.target.value))}>
        <option value={0}>All wards</option>{wards.data?.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
      </select>
    }>
      <Loaded from={from}>{(all) => {
        // Only severity reorders the cards: sorting by score would make them jump about.
        const list = all.filter((v) => !ward || v.wardId === ward).sort((a, b) => b.severity - a.severity)
        return list.length === 0 ? <Empty>No readings yet.</Empty> : (
          <div className="monitors">{list.map((v) => (
            <Link key={v.admissionId} to={`/monitor/${v.admissionId}`} className={`box monitor s${v.severity}`}>
              <header><strong className="num">{v.bed}</strong><Severity level={v.severity} /></header>
              <span>{v.patient}</span>
              <div className="readings">
                <span><b>{v.score}</b>NEWS2</span><span><b>{v.pulse}</b>Pulse</span><span><b>{v.spo2}%</b>Oxygen</span>
                <span><b>{v.respRate}</b>Breaths</span><span><b>{v.systolic}/{v.diastolic}</b>Pressure</span><span><b>{v.temperature.toFixed(1)}</b>Temp °C</span>
              </div>
              <small>{duration(now - v.takenAt)} ago{v.source === 'simulator' && ', simulated'}</small>
            </Link>
          ))}</div>
        )
      }}</Loaded>
    </Page>
  )
}

export function PatientVitals() {
  const id = Number(useParams().id)
  const admissions = useLive<Admission[]>('/api/admissions', 'beds')
  const adm = admissions.data?.find((a) => a.id === id)
  return (
    <Page title={adm ? adm.patient : 'Vitals'} about={adm && `${adm.ward}, ${adm.bed}. ${adm.reason}.`} actions={adm && <Link className="button secondary" to={`/patients/${adm.patientId}/notes`}>Open full record</Link>}>
      {adm && <Allergies text={adm.allergies} />}
      {admissions.data && !adm ? <Empty>This patient has been discharged.</Empty> : <VitalsPanel admissionId={id} />}
    </Page>
  )
}

export function VitalsPanel({ admissionId }: { admissionId: number }) {
  const { can } = useSession()
  const from = useLive<Vitals[]>(`/api/admissions/${admissionId}/vitals`, 'vitals')
  const [recording, setRecording] = useState(false)
  return (
    <>
      {can('vitals.record') && <div className="actions"><AddButton onClick={() => setRecording(true)}>Record vitals</AddButton></div>}
      <Loaded from={from}>{(list) => list.length === 0 ? <Empty>No readings yet.</Empty> : (
        <>
          {/* The shaded bands are the values that add nothing to the NEWS2 score. */}
          <div className="charts">
            <Chart name="NEWS2 score" list={list} value={(v) => v.score} normal={[0, 4]} show={[0, 8]} />
            <Chart name="Pulse, per minute" list={list} value={(v) => v.pulse} normal={[51, 90]} show={[45, 110]} />
            <Chart name="Oxygen saturation, %" list={list} value={(v) => v.spo2} normal={[96, 100]} show={[90, 100]} />
            <Chart name="Systolic pressure, mmHg" list={list} value={(v) => v.systolic} normal={[111, 219]} show={[90, 150]} />
            <Chart name="Breaths, per minute" list={list} value={(v) => v.respRate} normal={[12, 20]} show={[8, 26]} />
            <Chart name="Temperature, °C" list={list} value={(v) => v.temperature} normal={[36.1, 38]} show={[35.5, 39]} />
          </div>
          <Table head={['Time', 'NEWS2', 'Status', 'Pulse', 'Oxygen', 'Pressure', 'Breaths', 'Temp °C', 'Recorded by']}>{list.toReversed().slice(0, 15).map((v) => (
            <tr key={v.id}><td className="num">{clock(v.takenAt)}</td><td className="num"><strong>{v.score}</strong></td><td><Severity level={v.severity} /></td><td className="num">{v.pulse}</td>
              <td className="num">{v.spo2}%{v.onOxygen && ' on oxygen'}</td><td className="num">{v.systolic}/{v.diastolic}</td><td className="num">{v.respRate}</td>
              <td className="num">{v.temperature.toFixed(1)}</td><td>{v.by || 'Simulator'}</td></tr>
          ))}</Table>
        </>
      )}</Loaded>
      {recording && <VitalsForm admissionId={admissionId} onClose={() => setRecording(false)} />}
    </>
  )
}

const W = 300, H = 84

function Chart({ name, list, value, normal, show }: { name: string; list: Vitals[]; value: (v: Vitals) => number; normal: [number, number]; show: [number, number] }) {
  const [point, setPoint] = useState<number | null>(null)
  const values = list.map(value)
  // Always show at least the usual range, so that small variation looks small.
  const lo = Math.min(show[0], ...values), hi = Math.max(show[1], ...values)
  const start = list[0]!.takenAt, span = Math.max(1, list[list.length - 1]!.takenAt - start)
  const x = (i: number) => ((list[i]!.takenAt - start) / span) * W
  const y = (v: number) => H - 3 - ((Math.min(hi, Math.max(lo, v)) - lo) / (hi - lo)) * (H - 6)
  const at = point !== null && point < list.length ? point : list.length - 1
  const text = (n: number) => (Number.isInteger(n) ? String(n) : n.toFixed(1))
  const follow = (e: PointerEvent<SVGSVGElement>) => {
    const box = e.currentTarget.getBoundingClientRect()
    const px = ((e.clientX - box.left) / box.width) * W
    let near = 0
    list.forEach((_, i) => { if (Math.abs(x(i) - px) < Math.abs(x(near) - px)) near = i })
    setPoint(near)
  }
  return (
    <figure className="box">
      <figcaption>{name}<strong>{text(values[at]!)}</strong></figcaption>
      <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" onPointerMove={follow} onPointerLeave={() => setPoint(null)}
        aria-label={`${name}: latest ${text(values[values.length - 1]!)}, lowest ${text(Math.min(...values))}, highest ${text(Math.max(...values))}. Values are in the table below.`}>
        <rect className="normal" x={0} width={W} y={y(normal[1])} height={Math.max(0, y(normal[0]) - y(normal[1]))} />
        {point !== null && <line x1={x(at)} x2={x(at)} y1={0} y2={H} vectorEffect="non-scaling-stroke" />}
        <polyline points={values.map((v, i) => `${x(i)},${y(v)}`).join(' ')} vectorEffect="non-scaling-stroke" />
      </svg>
      <small><span>{point === null ? `${clock(start)} to ${clock(start + span)}` : clock(list[at]!.takenAt)}</span><span>Shaded: normal</span></small>
    </figure>
  )
}

function VitalsForm({ admissionId, onClose }: { admissionId: number; onClose: () => void }) {
  const action = useAction()
  const number = (name: string, label: string, min: number, max: number, step = 1) =>
    <Field label={label}><input name={name} type="number" inputMode="decimal" min={min} max={max} step={step} required /></Field>
  return (
    <Dialog title="Record vitals" onClose={onClose}>
      <Form submit="Save reading" action={action} onSubmit={async (f) => {
        const n = (k: string) => Number(f.get(k))
        if (await action.run(() => post(`/api/admissions/${admissionId}/vitals`, {
          respRate: n('respRate'), spo2: n('spo2'), onOxygen: f.get('onOxygen') === 'on', systolic: n('systolic'), diastolic: n('diastolic'),
          pulse: n('pulse'), temperature: n('temperature'), consciousness: f.get('consciousness'),
        }), 'Reading saved')) onClose()
      }}>
        <div className="grid">
          {number('respRate', 'Breaths per minute', 1, 80)}{number('spo2', 'Oxygen saturation %', 40, 100)}
          {number('systolic', 'Systolic pressure', 30, 300)}{number('diastolic', 'Diastolic pressure', 10, 200)}
          {number('pulse', 'Pulse per minute', 10, 300)}{number('temperature', 'Temperature °C', 25, 45, 0.1)}
        </div>
        <Field label="Consciousness"><select name="consciousness" required defaultValue=""><option value="" disabled>Choose…</option><option value="alert">Alert</option><option value="altered">New confusion, or not fully awake</option></select></Field>
        <label className="check"><input type="checkbox" name="onOxygen" />On extra oxygen</label>
      </Form>
    </Dialog>
  )
}
