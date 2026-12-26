import { useState } from 'react'
import { post, type Medicine, type Prescription } from '../api'
import { useLive } from '../live'
import { Allergies, Dialog, Empty, ErrorNote, Field, Form, Loaded, Page, Segments, Table, dayOf, duration, useAction, useNow } from '../ui'
import { directions } from './ChartTabs'
import { AddButton } from './Patient'

export function Pharmacy() {
  const waiting = useLive<Prescription[]>('/api/prescriptions', 'pharmacy')
  const stock = useLive<Medicine[]>('/api/medicines', 'pharmacy')
  const [view, setView] = useState<'dispense' | 'stock'>('dispense')
  const [adding, setAdding] = useState(false)
  const [receiving, setReceiving] = useState<Medicine | null>(null)
  const low = stock.data?.filter((m) => m.stock < m.reorderLevel).length ?? 0
  return (
    <Page title="Pharmacy" about={low > 0 ? `${low} ${low === 1 ? 'medicine is' : 'medicines are'} below the reorder level` : 'All medicines are above their reorder level'} actions={<>
      <Segments label="View" value={view} onChange={setView} options={[['dispense', `To dispense (${waiting.data?.length ?? 0})`], ['stock', `Stock (${low} low)`]]} />
      {view === 'stock' && <AddButton onClick={() => setAdding(true)}>Add medicine</AddButton>}
    </>}>
      {view === 'dispense' ? <Dispensing waiting={waiting} stock={stock.data ?? []} /> : (
        <Loaded from={stock}>{(list) => list.length === 0 ? <Empty>No medicines yet. Add the first one.</Empty> : (
          <Table head={['Medicine', 'Usable stock', 'Status', 'Next to expire', '']}>{[...list].sort((a, b) => Number(b.stock < b.reorderLevel) - Number(a.stock < a.reorderLevel)).map((m) => {
            const next = m.batches.find((b) => !b.expired)
            const expired = m.batches.filter((b) => b.expired).reduce((n, b) => n + b.quantity, 0)
            return (
              <tr key={m.id}>
                <td><strong>{m.name}</strong> {m.strength} {m.form}{m.allergens && <><br /><small>Allergy group: {m.allergens}</small></>}</td>
                <td><div className="load" style={{ gridTemplateColumns: '4rem 1fr' }}><span className="num">{m.stock}</span>
                  <span className={`bar ${m.stock < m.reorderLevel ? 'bad' : ''}`}><i style={{ width: `${Math.min(100, (m.stock / Math.max(1, m.reorderLevel * 3)) * 100)}%` }} /></span></div><small>Reorder at {m.reorderLevel}</small></td>
                <td>{m.stock === 0 ? <span className="tag critical">Out of stock</span> : m.stock < m.reorderLevel ? <span className="tag warn">Low</span> : <span className="tag ok">In stock</span>}
                  {expired > 0 && <> <span className="tag bad">{expired} expired</span></>}</td>
                <td>{next ? <><span className="num">{next.expiresOn}</span><br /><small>Batch {next.number}, {next.quantity} left</small></> : '–'}</td>
                <td className="end"><button className="secondary" onClick={() => setReceiving(m)}>Receive stock</button></td>
              </tr>
            )
          })}</Table>
        )}</Loaded>
      )}
      {adding && <MedicineForm onClose={() => setAdding(false)} />}
      {receiving && <BatchForm medicine={receiving} onClose={() => setReceiving(null)} />}
    </Page>
  )
}

function Dispensing({ waiting, stock }: { waiting: ReturnType<typeof useLive<Prescription[]>>; stock: Medicine[] }) {
  const action = useAction()
  const now = useNow(10_000)
  return (
    <>
      <ErrorNote>{action.error}</ErrorNote>
      <Loaded from={waiting}>{(list) => list.length === 0 ? <Empty>Nothing to dispense. New prescriptions appear here at once.</Empty> : (
        <Table head={['Patient', 'Medicine', 'Quantity', 'Prescribed by', 'Waiting', '']}>{list.map((p) => {
          const available = stock.find((m) => m.id === p.medicineId)?.stock ?? 0
          return (
            <tr key={p.id} className={p.overrideReason ? 'flag' : ''}>
              <td><strong>{p.patient}</strong> <small className="num">{p.inpatient ? p.bed : p.mrn}</small><br />{p.allergies ? <Allergies text={p.allergies} /> : <small>No allergies recorded</small>}</td>
              <td><strong>{p.medicine}</strong><br /><small>{directions(p)}{p.instructions && `. ${p.instructions}`}</small>{p.overrideReason && <div><span className="tag bad">Allergy override: {p.overrideReason}</span></div>}</td>
              <td><span className="num">{p.quantity}</span><br />{available < p.quantity ? <small className="late">Only {available} in stock</small> : <small>{available} in stock</small>}</td>
              <td>{p.doctor}</td><td className="num">{duration(now - p.orderedAt)}</td>
              <td className="end"><button disabled={action.busy || available < p.quantity} onClick={() => action.run(async () => {
                try { await post(`/api/prescriptions/${p.id}/dispense`) } finally { await waiting.reload() }
              }, `Dispensed for ${p.patient}`)}>Dispense</button></td>
            </tr>
          )
        })}</Table>
      )}</Loaded>
    </>
  )
}

function MedicineForm({ onClose }: { onClose: () => void }) {
  const action = useAction()
  return (
    <Dialog title="Add medicine" onClose={onClose}>
      <Form submit="Add medicine" action={action} onSubmit={async (f) => {
        if (await action.run(() => post('/api/medicines', { name: f.get('name'), strength: f.get('strength'), form: f.get('form'), allergens: f.get('allergens'), reorderLevel: Number(f.get('reorder')) }), 'Medicine added')) onClose()
      }}>
        <Field label="Name"><input name="name" required autoFocus /></Field>
        <div className="grid"><Field label="Strength"><input name="strength" required placeholder="500 mg" /></Field><Field label="Form"><input name="form" required placeholder="tablet" /></Field></div>
        <Field label="Allergy groups (optional)" hint="Separate with commas, for example: penicillin"><input name="allergens" /></Field>
        <Field label="Reorder level" hint="Below this many units, the medicine is marked low"><input name="reorder" type="number" min={0} required defaultValue={100} /></Field>
      </Form>
    </Dialog>
  )
}

function BatchForm({ medicine, onClose }: { medicine: Medicine; onClose: () => void }) {
  const action = useAction()
  return (
    <Dialog title={`Receive ${medicine.name} ${medicine.strength}`} onClose={onClose}>
      <Form submit="Add to stock" action={action} onSubmit={async (f) => {
        if (await action.run(() => post(`/api/medicines/${medicine.id}/batches`, { number: f.get('number'), expiresOn: f.get('expires'), quantity: Number(f.get('quantity')) }), 'Stock updated')) onClose()
      }}>
        <Field label="Batch number"><input name="number" required maxLength={50} autoFocus /></Field>
        <div className="grid"><Field label="Expiry date"><input name="expires" type="date" min={dayOf(Date.now())} required /></Field><Field label="Quantity"><input name="quantity" type="number" min={1} required /></Field></div>
      </Form>
    </Dialog>
  )
}
