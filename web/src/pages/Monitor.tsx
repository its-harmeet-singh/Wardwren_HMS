import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { post, type Admission, type Monitor as Row, type Vitals, type Ward } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Allergies, Dialog, Empty, Field, Form, Loaded, Page, Severity, clock, duration, useAction, useNow } from '../ui'

export function Monitor() {
  const { me } = useSession()
  const wards = useLive<Ward[]>('/api/wards', 'beds')
  const from = useLive<Row[]>('/api/monitor', 'vitals', 'beds')
  const [ward, setWard] = useState(me.wardId)
  const now = useNow()
  return (
    <Page title="Vitals" actions={
      <select aria-label="Ward" value={ward} onChange={(e) => setWard(Number(e.target.value))}>
        <option value={0}>All wards</option>{wards.data?.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
      </select>
    }>
      <Loaded from={from}>{(all) => {
        const list = all.filter((v) => !ward || v.wardId === ward)
        return list.length === 0 ? <Empty>No readings yet.</Empty> : (
          <div className="monitors">{list.map((v) => (
            <Link key={v.admissionId} to={`/monitor/${v.admissionId}`} className={`monitor s${v.severity}`}>
              <header><strong>{v.bed}</strong><Severity level={v.severity} /></header>
              <span className="who">{v.patient}</span>
              <div className="readings">
                <span><b>{v.pulse}</b> pulse</span><span><b>{v.spo2}</b> SpO₂ %</span>
                <span><b>{v.systolic}/{v.diastolic}</b> BP</span><span><b>{v.respRate}</b> breaths</span>
                <span><b>{v.temperature.toFixed(1)}</b> °C</span><span><b>{v.score}</b> NEWS2</span>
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
  const { can } = useSession()
  const from = useLive<Vitals[]>(`/api/admissions/${id}/vitals`, 'vitals')
  const admissions = useLive<Admission[]>('/api/admissions', 'beds')
  const [recording, setRecording] = useState(false)
  const adm = admissions.data?.find((a) => a.id === id)
  return (
    <Page title={adm ? `${adm.patient}, ${adm.bed}` : 'Vitals'} actions={adm && can('vitals.record') && <button onClick={() => setRecording(true)}>Record vitals</button>}>
      {adm && <p className="tags"><Link to={`/patients/${adm.patientId}`}>{adm.mrn}</Link> <span>{adm.reason}</span> <Allergies text={adm.allergies} /></p>}
      {admissions.data && !adm && <p className="muted">This patient has been discharged.</p>}
      <Loaded from={from}>{(list) => list.length === 0 ? <Empty>No readings yet.</Empty> : (
        <>
          <div className="charts">
            <Chart name="NEWS2 score" list={list} value={(v) => v.score} floor={[0, 8]} />
            <Chart name="Pulse (per min)" list={list} value={(v) => v.pulse} floor={[50, 110]} />
            <Chart name="Oxygen saturation (%)" list={list} value={(v) => v.spo2} floor={[90, 100]} />
            <Chart name="Systolic pressure (mmHg)" list={list} value={(v) => v.systolic} floor={[90, 150]} />
            <Chart name="Breaths (per min)" list={list} value={(v) => v.respRate} floor={[10, 25]} />
            <Chart name="Temperature (°C)" list={list} value={(v) => v.temperature} floor={[36, 39]} />
          </div>
          <table><thead><tr><th>Time</th><th>NEWS2</th><th>Status</th><th>Pulse</th><th>SpO₂</th><th>BP</th><th>Breaths</th><th>Temp</th><th>Recorded by</th></tr></thead>
            <tbody>{list.toReversed().slice(0, 12).map((v) => (
              <tr key={v.id}><td>{clock(v.takenAt)}</td><td className="num"><strong>{v.score}</strong></td><td><Severity level={v.severity} /></td><td className="num">{v.pulse}</td>
                <td className="num">{v.spo2}%{v.onOxygen && ' on oxygen'}</td><td className="num">{v.systolic}/{v.diastolic}</td><td className="num">{v.respRate}</td>
                <td className="num">{v.temperature.toFixed(1)}</td><td>{v.by || 'Simulator'}</td></tr>
            ))}</tbody></table>
        </>
      )}</Loaded>
      {recording && <VitalsForm admissionId={id} onClose={() => setRecording(false)} />}
    </Page>
  )
}

function Chart({ name, list, value, floor }: { name: string; list: Vitals[]; value: (v: Vitals) => number; floor: [number, number] }) {
  const values = list.map(value)
  // Always show at least the usual range, so that small variation looks small.
  const lo = Math.min(floor[0], ...values), hi = Math.max(floor[1], ...values)
  const x = (i: number) => (values.length < 2 ? 100 : (i / (values.length - 1)) * 200)
  const y = (v: number) => 56 - ((v - lo) / (hi - lo)) * 52
  const last = values[values.length - 1]!
  return (
    <figure>
      <figcaption>{name} <strong className="num">{Number.isInteger(last) ? last : last.toFixed(1)}</strong></figcaption>
      <svg viewBox="-4 0 208 60" preserveAspectRatio="none" role="img" aria-label={`${name}: latest ${last}, range ${Math.min(...values)} to ${Math.max(...values)}`}>
        <polyline points={values.map((v, i) => `${x(i)},${y(v)}`).join(' ')} vectorEffect="non-scaling-stroke" />
      </svg>
      <small><span>{lo}–{hi}</span><span>{clock(list[0]!.takenAt)} to {clock(list[list.length - 1]!.takenAt)}</span></small>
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
        }))) onClose()
      }}>
        <div className="grid">
          {number('respRate', 'Breaths per minute', 1, 80)}{number('spo2', 'Oxygen saturation %', 40, 100)}
          {number('systolic', 'Systolic pressure', 30, 300)}{number('diastolic', 'Diastolic pressure', 10, 200)}
          {number('pulse', 'Pulse per minute', 10, 300)}{number('temperature', 'Temperature °C', 25, 45, 0.1)}
        </div>
        <Field label="Consciousness"><select name="consciousness" required defaultValue=""><option value="" disabled>Choose…</option><option value="alert">Alert</option><option value="altered">New confusion, or not fully awake</option></select></Field>
        <label className="check"><input type="checkbox" name="onOxygen" /> On extra oxygen</label>
      </Form>
    </Dialog>
  )
}
