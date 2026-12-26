import { useState } from 'react'
import { Link } from 'react-router-dom'
import { post, type LabOrder } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Dialog, Empty, ErrorNote, Field, Form, LabFlag, Loaded, Notice, Page, Segments, Table, dateTime, duration, useAction, useNow } from '../ui'
import { reference } from './ChartTabs'

type View = LabOrder['state']

export function LabPage() {
  const { can } = useSession()
  const from = useLive<LabOrder[]>('/api/lab/orders', 'lab')
  const [view, setView] = useState<View>(can('lab.result') ? 'collected' : 'ordered')
  const [entering, setEntering] = useState(0)
  const action = useAction()
  const now = useNow(10_000)
  const count = (s: View) => from.data?.filter((o) => o.state === s).length ?? 0
  const order = from.data?.find((o) => o.id === entering && o.state === 'collected')
  return (
    <Page title="Laboratory" about="Urgent samples come first" actions={
      <Segments label="Stage" value={view} onChange={setView} options={[['ordered', `To collect (${count('ordered')})`], ['collected', `In the lab (${count('collected')})`], ['resulted', `Results, last 24 hours (${count('resulted')})`]]} />
    }>
      <ErrorNote>{action.error}</ErrorNote>
      <Loaded from={from}>{(all) => {
        const list = all.filter((o) => o.state === view)
        if (list.length === 0) return <Empty>{view === 'ordered' ? 'No samples to collect.' : view === 'collected' ? 'No samples waiting for a result.' : 'No results in the last 24 hours.'}</Empty>
        return (
          <Table head={['Sample', 'Patient', 'Test', view === 'resulted' ? 'Result' : 'Waiting', 'Ordered by', '']}>{list.map((o) => (
            <tr key={o.id} className={o.flag === 'critical' ? 'flag' : ''}>
              <td className="num">{o.label}</td>
              <td>{can('patient.read') ? <Link to={`/patients/${o.patientId}`}>{o.patient}</Link> : o.patient} <small className="num">{o.bed || o.mrn}</small></td>
              <td><strong>{o.test.name}</strong> {o.urgent && <span className="tag bad">Urgent</span>}<br /><small>{o.test.sample}</small></td>
              <td>{o.state === 'resulted' ? <span className="tags"><span><strong className="num">{o.value}</strong> {o.test.unit}</span><LabFlag order={o} /></span> : <span className="num">{duration(now - (o.state === 'ordered' ? o.orderedAt : o.collectedAt))}</span>}</td>
              <td>{o.doctor}</td>
              <td className="end">
                {o.state === 'ordered' && can('lab.collect') && <button disabled={action.busy} onClick={() => action.run(async () => { await post(`/api/lab/orders/${o.id}/collect`); await from.reload() }, `${o.label} collected`)}>Sample collected</button>}
                {o.state === 'collected' && can('lab.result') && <button onClick={() => setEntering(o.id)}>Enter result</button>}
              </td>
            </tr>
          ))}</Table>
        )
      }}</Loaded>
      {order && <ResultForm order={order} onClose={() => setEntering(0)} />}
    </Page>
  )
}

function ResultForm({ order, onClose }: { order: LabOrder; onClose: () => void }) {
  const action = useAction()
  const [text, setText] = useState('')
  const t = order.test
  const v = text === '' ? null : Number(text)
  const critical = v !== null && ((t.criticalLow !== null && v <= t.criticalLow) || (t.criticalHigh !== null && v >= t.criticalHigh))
  return (
    <Dialog title={`${t.name}, ${order.label}`} onClose={onClose}>
      <dl><dt>Patient</dt><dd>{order.patient} <small className="num">{order.mrn}</small></dd><dt>Reference range</dt><dd className="num">{reference(t)}</dd></dl>
      <Form submit="Save result" action={action} onSubmit={async (f) => {
        if (await action.run(() => post(`/api/lab/orders/${order.id}/result`, { value: v, comment: f.get('comment') }), `Result sent to ${order.doctor}`)) onClose()
      }}>
        <Field label={`Result in ${t.unit}`}><input type="number" inputMode="decimal" min={0} step="any" required autoFocus value={text} onChange={(e) => setText(e.target.value)} /></Field>
        {critical ? <Notice><strong>Critical result.</strong> Check the value before saving. {order.doctor} will be alerted at once.</Notice>
          : v !== null && (v < t.low || v > t.high) && <Notice>Outside the reference range.</Notice>}
        <Field label="Comment (optional)"><input name="comment" maxLength={500} /></Field>
        <small>A saved result cannot be changed.</small>
      </Form>
    </Dialog>
  )
}

/** Results a doctor ordered and has not reviewed yet. */
export function Results() {
  const from = useLive<LabOrder[]>('/api/lab/unseen', 'lab')
  const action = useAction()
  return (
    <Page title="My results" about="Tests you ordered, waiting for your review">
      <ErrorNote>{action.error}</ErrorNote>
      <Loaded from={from}>{(list) => list.length === 0 ? <Empty>You are up to date. New results appear here as soon as the lab enters them.</Empty> : (
        <Table head={['Status', 'Patient', 'Test', 'Result', 'Reference range', 'Reported', '']}>{list.map((o) => (
          <tr key={o.id} className={o.flag === 'critical' ? 'flag' : ''}>
            <td><LabFlag order={o} /></td><td><Link to={`/patients/${o.patientId}/lab`}>{o.patient}</Link> <small className="num">{o.bed}</small></td><td>{o.test.name}</td>
            <td><strong className="num">{o.value}</strong> {o.test.unit}{o.comment && <><br /><small>{o.comment}</small></>}</td><td className="num">{reference(o.test)}</td><td>{dateTime(o.resultedAt)}</td>
            <td className="end"><button className="secondary" disabled={action.busy} onClick={() => action.run(async () => { await post(`/api/lab/orders/${o.id}/seen`); await from.reload() }, 'Result marked as seen')}>Mark as seen</button></td>
          </tr>
        ))}</Table>
      )}</Loaded>
    </Page>
  )
}
