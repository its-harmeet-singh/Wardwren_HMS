import { useState } from 'react'
import { put, type Price } from '../api'
import { useLive } from '../live'
import { Dialog, Field, Form, Loaded, Page, Segments, Table, cents, money, useAction } from '../ui'

const kinds: [Price['kind'], string][] = [['fee', 'Visits'], ['ward', 'Wards'], ['procedure', 'Operations'], ['lab', 'Lab tests'], ['medicine', 'Medicines']]

export function Prices() {
  const from = useLive<Price[]>('/api/prices', 'billing', 'pharmacy', 'beds')
  const [kind, setKind] = useState<Price['kind']>('fee')
  const [editing, setEditing] = useState<Price | null>(null)
  const action = useAction()
  return (
    <Page title="Prices" about="A new price applies to future charges only" actions={<Segments label="Type" value={kind} options={kinds} onChange={setKind} />}>
      <Loaded from={from}>{(all) => (
        <Table head={['Item', 'Price', '']}>{all.filter((p) => p.kind === kind).map((p) => (
          <tr key={p.id}><td>{p.name}</td><td className="num">{money(p.amount)} {p.amount === 0 && <span className="tag warn">No price set</span>}</td>
            <td className="end"><button className="secondary" onClick={() => setEditing(p)}>Change price</button></td></tr>
        ))}</Table>
      )}</Loaded>
      {editing && (
        <Dialog title={editing.name} onClose={() => setEditing(null)}>
          <Form submit="Save price" action={action} onSubmit={async (f) => {
            if (await action.run(() => put('/api/prices', { ...editing, amount: cents(f.get('amount')) }), 'Price saved')) setEditing(null)
          }}><Field label="Price"><input name="amount" type="number" inputMode="decimal" min={0} step={0.01} required defaultValue={(editing.amount / 100).toFixed(2)} autoFocus /></Field></Form>
        </Dialog>
      )}
    </Page>
  )
}
