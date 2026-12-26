import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { post, put, type Account, type Charge, type Claim, type Insurance, type Invoice, type InvoiceDetail } from '../api'
import { useLive } from '../live'
import { Dialog, Empty, ErrorNote, Field, Form, Loaded, Notice, Page, Panel, Segments, Table, cents, dateTime, dayOf, money, useAction } from '../ui'
import { Letterhead, PrintButton } from './Discharge'

export const categories = { consultation: 'Consultations', emergency: 'Emergency care', ward: 'Ward stays', medicine: 'Medicines', lab: 'Lab tests', operation: 'Operations' }

const claimStates: Record<Claim['state'], [string, string]> = {
  submitted: ['info', 'Claim submitted'], approved: ['warn', 'Claim approved, awaiting money'], rejected: ['bad', 'Claim rejected'], paid: ['ok', 'Claim paid'],
}
const ClaimTag = ({ claim }: { claim: Claim }) => <span className={`tag ${claimStates[claim.state][0]}`}>{claimStates[claim.state][1]}</span>

export function Billing() {
  const accounts = useLive<Account[]>('/api/billing/accounts', 'billing', 'beds')
  const invoices = useLive<Invoice[]>('/api/billing/invoices', 'billing')
  const [view, setView] = useState<'accounts' | 'unpaid' | 'paid'>('accounts')
  const ready = accounts.data?.filter((a) => !a.admitted) ?? []
  const unpaid = invoices.data?.filter((i) => i.paid < i.total) ?? []
  const paid = invoices.data?.filter((i) => i.paid >= i.total) ?? []
  const owed = unpaid.reduce((n, i) => n + i.total - i.paid, 0)
  return (
    <Page title="Billing" about={`${ready.length} ready to invoice, ${money(owed)} still to be paid`} actions={
      <Segments label="View" value={view} onChange={setView} options={[['accounts', `Not invoiced (${accounts.data?.length ?? 0})`], ['unpaid', `Unpaid (${unpaid.length})`], ['paid', 'Paid']]} />
    }>
      {view === 'accounts' ? (
        <Loaded from={accounts}>{(list) => list.length === 0 ? <Empty>Nothing to invoice. Charges appear here as care is given.</Empty> : (
          <Table head={['Patient', 'Hospital ID', 'Status', 'Items', 'Total', '']}>{list.map((a) => (
            <tr key={a.patientId}><td><strong>{a.patient}</strong></td><td className="num">{a.mrn}</td>
              <td>{a.admitted ? <span className="tag info">Still on a ward</span> : <span className="tag ok">Ready to invoice</span>}</td>
              <td className="num">{a.items}</td><td className="num">{money(a.total)}</td>
              <td className="end"><Link className="button secondary" to={`/billing/accounts/${a.patientId}`}>Open charges</Link></td></tr>
          ))}</Table>
        )}</Loaded>
      ) : (
        <Loaded from={invoices}>{() => {
          const list = view === 'unpaid' ? unpaid : paid
          return list.length === 0 ? <Empty>{view === 'unpaid' ? 'Every invoice has been paid.' : 'No paid invoices yet.'}</Empty> : (
            <Table head={['Invoice', 'Patient', 'Issued', 'Total', 'Still to pay', 'Insurance', '']}>{list.map((i) => (
              <tr key={i.id}><td className="num"><strong>{i.number}</strong></td><td>{i.patient}</td><td className="num">{dayOf(i.issuedAt)}</td>
                <td className="num">{money(i.total)}</td><td className="num">{money(i.total - i.paid)}</td><td>{i.claim ? <ClaimTag claim={i.claim} /> : '–'}</td>
                <td className="end"><Link className="button secondary" to={`/billing/invoices/${i.id}`}>Open invoice</Link></td></tr>
            ))}</Table>
          )
        }}</Loaded>
      )}
    </Page>
  )
}

export function AccountPage() {
  const id = Number(useParams().id)
  const go = useNavigate()
  const accounts = useLive<Account[]>('/api/billing/accounts', 'billing', 'beds')
  const charges = useLive<Charge[]>(`/api/billing/accounts/${id}`, 'billing')
  const [removing, setRemoving] = useState<Charge | null>(null)
  const action = useAction()
  const account = accounts.data?.find((a) => a.patientId === id)
  return (
    <Page title={account?.patient ?? 'Charges'} about={account && <span className="num">{account.mrn}</span>} actions={account && (
      <button disabled={action.busy || account.admitted} onClick={() => action.run(async () => {
        const { id: invoice } = await post<{ id: number }>(`/api/billing/accounts/${id}/invoice`)
        go(`/billing/invoices/${invoice}`)
      }, 'Invoice issued')}>Issue invoice for {money(account.total)}</button>
    )}>
      <ErrorNote>{action.error}</ErrorNote>
      {account?.admitted && <Notice>This patient is still on a ward. The invoice can be issued after discharge, when the nights are added.</Notice>}
      <Loaded from={charges}>{(list) => list.length === 0 ? <Empty>Nothing left to invoice. <Link to="/billing">Back to billing</Link></Empty> : (
        <Table head={['Date', 'Type', 'Item', 'Quantity', 'Each', 'Amount', '']}>{list.map((c) => (
          <tr key={c.id}><td className="num">{dateTime(c.chargedAt)}</td><td>{categories[c.category]}</td><td><strong>{c.description}</strong></td><td className="num">{c.quantity}</td>
            <td className="num">{money(c.unitPrice)}</td><td className="num">{money(c.quantity * c.unitPrice)}{c.unitPrice === 0 && <> <span className="tag warn">No price set</span></>}</td>
            <td className="end"><button className="quiet" onClick={() => setRemoving(c)}>Remove</button></td></tr>
        ))}</Table>
      )}</Loaded>
      <InsurancePanel patientId={id} />
      {removing && <RemoveForm charge={removing} onClose={() => setRemoving(null)} />}
    </Page>
  )
}

function RemoveForm({ charge, onClose }: { charge: Charge; onClose: () => void }) {
  const action = useAction()
  return (
    <Dialog title="Remove charge" onClose={onClose}>
      <p><strong>{charge.description}</strong>, {money(charge.quantity * charge.unitPrice)}</p>
      <Form submit="Remove this charge" action={action} onSubmit={async (f) => {
        if (await action.run(() => post(`/api/billing/charges/${charge.id}/remove`, { reason: f.get('reason') }), 'Charge removed')) onClose()
      }}><Field label="Reason" hint="Kept in the audit log"><input name="reason" required maxLength={500} autoFocus /></Field></Form>
    </Dialog>
  )
}

export function InsurancePanel({ patientId }: { patientId: number }) {
  const from = useLive<Insurance>(`/api/patients/${patientId}/insurance`, 'billing')
  const [editing, setEditing] = useState(false)
  const action = useAction()
  return (
    <Panel title="Insurance" aside={<button className="secondary" onClick={() => setEditing(true)}>{from.data?.insurer ? 'Change' : 'Add insurance'}</button>}>
      <Loaded from={from}>{(i) => i.insurer ? (
        <dl><dt>Insurer</dt><dd>{i.insurer}</dd><dt>Policy number</dt><dd className="num">{i.policyNumber}</dd><dt>Covers</dt><dd>{i.coverPercent}%</dd></dl>
      ) : <span className="muted">No insurance on record.</span>}</Loaded>
      {editing && (
        <Dialog title="Insurance" onClose={() => setEditing(false)}>
          <Form submit="Save insurance" action={action} onSubmit={async (f) => {
            if (await action.run(() => put(`/api/patients/${patientId}/insurance`, { insurer: f.get('insurer'), policyNumber: f.get('policy'), coverPercent: Number(f.get('cover')) }), 'Insurance saved')) setEditing(false)
          }}>
            <Field label="Insurer" hint="Leave empty if the patient is not insured"><input name="insurer" maxLength={200} defaultValue={from.data?.insurer} autoFocus /></Field>
            <Field label="Policy number"><input name="policy" maxLength={100} defaultValue={from.data?.policyNumber} /></Field>
            <Field label="Covers (%)"><input name="cover" type="number" min={1} max={100} defaultValue={from.data?.coverPercent || 80} /></Field>
          </Form>
        </Dialog>
      )}
    </Panel>
  )
}

const methods: Record<string, string> = { cash: 'Cash', card: 'Card', transfer: 'Bank transfer', insurer: 'Insurer' }

export function InvoicePage() {
  const from = useLive<InvoiceDetail>(`/api/billing/invoices/${useParams().id}`, 'billing')
  const [open, setOpen] = useState<'pay' | 'approve' | 'reject' | null>(null)
  const action = useAction()
  const close = () => setOpen(null)
  const claimTo = (i: InvoiceDetail, body: object, done: string) => action.run(() => post(`/api/billing/claims/${i.claim!.id}`, body), done)
  return (
    <Loaded from={from}>{(i) => {
      const due = i.total - i.paid
      const claimable = i.insurance.insurer && due > 0 && (!i.claim || i.claim.state === 'rejected')
      return (
        <Page title={i.number} about={i.patient} actions={<><Link className="button secondary" to="/billing">Back to billing</Link><PrintButton />{i.patientDue > 0 && <button onClick={() => setOpen('pay')}>Take payment</button>}</>}>
          <ErrorNote>{action.error}</ErrorNote>
          {(i.claim || claimable) && (
            <section className="panel no-print"><header><h2>Insurance claim</h2>{i.claim && <ClaimTag claim={i.claim} />}</header><div className="body line">
              {i.claim ? <span>{i.claim.insurer} <span className="num">{i.claim.policyNumber}</span>: {i.claim.state === 'approved' || i.claim.state === 'paid' ? `${money(i.claim.approved)} approved of ` : ''}{money(i.claim.amount)} claimed{i.claim.reason && `. ${i.claim.reason}`}</span>
                : <span>{i.insurance.insurer} covers {i.insurance.coverPercent}%</span>}
              <span className="actions">
                {claimable && <button disabled={action.busy} onClick={() => action.run(() => post(`/api/billing/invoices/${i.id}/claim`), 'Claim submitted')}>{i.claim ? 'Claim again' : 'Submit claim'}</button>}
                {i.claim?.state === 'submitted' && <><button className="secondary" onClick={() => setOpen('reject')}>Rejected</button><button onClick={() => setOpen('approve')}>Approved</button></>}
                {i.claim?.state === 'approved' && <button disabled={action.busy} onClick={() => claimTo(i, { state: 'paid' }, 'Insurer payment recorded')}>Money received</button>}
              </span>
            </div></section>
          )}
          <article className="document">
            <Letterhead title={`Invoice ${i.number}`}><small>Issued {dayOf(i.issuedAt)}</small></Letterhead>
            <p><strong>{i.patient}</strong> <span className="num">{i.mrn}</span></p>
            <Table head={['Item', 'Quantity', 'Each', 'Amount']}>{i.charges.map((c) => (
              <tr key={c.id}><td>{c.description}</td><td className="num">{c.quantity}</td><td className="num">{money(c.unitPrice)}</td><td className="num amount">{money(c.quantity * c.unitPrice)}</td></tr>
            ))}</Table>
            <dl className="totals">
              <dt>Total</dt><dd className="num">{money(i.total)}</dd>
              {i.payments.map((p, n) => [<dt key={n}>{methods[p.method]}, {dayOf(p.paidAt)}</dt>, <dd key={`a${n}`} className="num">−{money(p.amount)}</dd>])}
              {due > i.patientDue && <><dt>Expected from insurer</dt><dd className="num">−{money(due - i.patientDue)}</dd></>}
              <dt className="due">{i.patientDue > 0 ? 'To pay' : due > 0 ? 'Nothing for the patient to pay' : 'Paid in full'}</dt><dd className="num due">{money(i.patientDue)}</dd>
            </dl>
          </article>
          {open === 'pay' && (
            <Dialog title="Take payment" onClose={close}>
              <Form submit="Record payment" action={action} onSubmit={async (f) => {
                if (await action.run(() => post(`/api/billing/invoices/${i.id}/payments`, { amount: cents(f.get('amount')), method: f.get('method') }), 'Payment recorded')) close()
              }}>
                <Field label="Amount" hint={`Up to ${money(i.patientDue)}`}><input name="amount" type="number" inputMode="decimal" min={0.01} max={i.patientDue / 100} step={0.01} required defaultValue={(i.patientDue / 100).toFixed(2)} autoFocus /></Field>
                <Field label="Paid by"><select name="method"><option value="card">Card</option><option value="cash">Cash</option><option value="transfer">Bank transfer</option></select></Field>
              </Form>
            </Dialog>
          )}
          {open === 'approve' && i.claim && (
            <Dialog title="Claim approved" onClose={close}>
              <Form submit="Save approval" action={action} onSubmit={async (f) => { if (await claimTo(i, { state: 'approved', approved: cents(f.get('amount')) }, 'Approval saved')) close() }}>
                <Field label="Approved amount" hint={`${money(i.claim.amount)} was claimed. The patient pays any difference.`}><input name="amount" type="number" inputMode="decimal" min={0.01} max={i.claim.amount / 100} step={0.01} required defaultValue={(i.claim.amount / 100).toFixed(2)} autoFocus /></Field>
              </Form>
            </Dialog>
          )}
          {open === 'reject' && (
            <Dialog title="Claim rejected" onClose={close}>
              <Form submit="Save rejection" action={action} onSubmit={async (f) => { if (await claimTo(i, { state: 'rejected', reason: f.get('reason') }, 'Rejection saved')) close() }}>
                <Field label="Insurer's reason"><input name="reason" required maxLength={500} autoFocus /></Field>
              </Form>
            </Dialog>
          )}
        </Page>
      )
    }}</Loaded>
  )
}
