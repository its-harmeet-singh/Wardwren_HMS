import { AlertTriangle, BedDouble, Brush, Check, CheckCircle2, ChevronLeft, ChevronRight, Clock, OctagonAlert, TriangleAlert, Wrench, X, type LucideIcon } from 'lucide-react'
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { ApiError, type BedState, type LabOrder } from './api'

export function useNow(everyMs = 1000) {
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), everyMs)
    return () => clearInterval(id)
  }, [everyMs])
  return now
}

export function duration(ms: number) {
  const s = Math.max(0, Math.floor(ms / 1000))
  if (s < 60) return `${s} s`
  const m = Math.floor(s / 60)
  return m < 60 ? `${m} min` : `${Math.floor(m / 60)} h ${m % 60} min`
}

// Times are shown on the hospital's clock, which can differ from the browser's
// (a server in Docker usually runs on UTC).
let ahead = 0
export const setHospitalClock = (utcOffsetMinutes: number) => { ahead = (utcOffsetMinutes + new Date().getTimezoneOffset()) * 60_000 }
const local = (at: number) => new Date(at + ahead)

export const clock = (at: number) => local(at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
export const dateTime = (at: number) => local(at).toLocaleString([], { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
export const longDate = (day: string) => { const [y = 0, m = 1, d = 1] = day.split('-').map(Number); return new Date(y, m - 1, d).toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' }) }

/** The moment of a wall-clock time on a day given as YYYY-MM-DD. */
export const momentOf = (day: string, hour: number, minute: number) => { const [y = 0, m = 1, d = 1] = day.split('-').map(Number); return new Date(y, m - 1, d, hour, minute).getTime() - ahead }
export const addDays = (day: string, n: number) => { const [y = 0, m = 1, d = 1] = day.split('-').map(Number); return ymd(new Date(y, m - 1, d + n)) }

/** The hospital's calendar day, as YYYY-MM-DD. */
export const dayOf = (at: number) => ymd(local(at))
const ymd = (d: Date) => {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

const dollars = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' })
export const money = (cents: number) => dollars.format(cents / 100)
/** Reads an amount typed in a form, in cents. */
export const cents = (v: FormDataEntryValue | null) => Math.round(Number(v) * 100)

export function age(dob: string) {
  if (!dob) return 'Age unknown'
  const [y = 0, m = 0, d = 0] = dob.split('-').map(Number)
  const t = new Date()
  const years = t.getFullYear() - y - (t.getMonth() + 1 < m || (t.getMonth() + 1 === m && t.getDate() < d) ? 1 : 0)
  return `${years} years`
}

let showToast = (_: string) => {}
export function Toaster() {
  const [text, setText] = useState('')
  useEffect(() => {
    let id: number | undefined
    showToast = (t) => { setText(t); clearTimeout(id); id = window.setTimeout(() => setText(''), 3500) }
    return () => { clearTimeout(id); showToast = () => {} }
  }, [])
  return <div className="toast" role="status" aria-atomic="true">{text && <><Check size={18} aria-hidden />{text}</>}</div>
}

/** Runs a change, tracking progress and any refusal. Confirms success if given words for it. */
export function useAction() {
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState({ error: '', code: '' })
  async function run(fn: () => Promise<unknown>, done?: string) {
    setBusy(true)
    setFailure({ error: '', code: '' })
    try {
      await fn()
      if (done) showToast(done)
      return true
    } catch (e) {
      setFailure({ error: (e as Error).message, code: e instanceof ApiError ? e.code : '' })
      return false
    } finally {
      setBusy(false)
    }
  }
  return { busy, ...failure, run }
}

export function ErrorNote({ children, focus }: { children?: ReactNode; focus?: boolean }) {
  const ref = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (focus && children) ref.current?.focus() }, [focus, children])
  return children ? <p className="error" role="alert" tabIndex={-1} ref={ref}><OctagonAlert size={18} aria-hidden /><span>{children}</span></p> : null
}

export const Notice = ({ children }: { children: ReactNode }) => <div className="notice"><TriangleAlert size={18} aria-hidden /><div>{children}</div></div>

export function Page({ title, about, actions, children }: { title: string; about?: ReactNode; actions?: ReactNode; children: ReactNode }) {
  useEffect(() => { document.title = `${title} · Wardwren` }, [title])
  return (
    <>
      <header className="page-head"><div><h1>{title}</h1>{about && <p>{about}</p>}</div><div className="actions">{actions}</div></header>
      {children}
    </>
  )
}

export function Panel({ title, aside, flush, children }: { title: ReactNode; aside?: ReactNode; flush?: boolean; children: ReactNode }) {
  return <section className="panel"><header><h2>{title}</h2>{aside}</header>{flush ? children : <div className="body">{children}</div>}</section>
}

export function Table({ head, children }: { head: string[]; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null)
  // Phones show rows as cards, where each cell carries its own column name.
  useEffect(() => {
    ref.current?.querySelectorAll('tbody tr').forEach((tr) => [...tr.children].forEach((td, i) => td.setAttribute('data-label', head[i] ?? '')))
  })
  return (
    <div className="table" ref={ref} tabIndex={0} role="region" aria-label={`Table: ${head.filter(Boolean).join(", ")}`}><table>
      <thead><tr>{head.map((h, i) => <th key={i} scope="col">{h || <span className="sr">Actions</span>}</th>)}</tr></thead>
      <tbody>{children}</tbody>
    </table></div>
  )
}

export function Segments<T extends string>({ label, value, options, onChange }: { label: string; value: T; options: [T, string][]; onChange: (v: T) => void }) {
  return (
    <div className="segments" role="group" aria-label={label}>
      {options.map(([v, text]) => <button key={v} type="button" aria-pressed={v === value} onClick={() => onChange(v)}>{text}</button>)}
    </div>
  )
}

/** Steps through days or weeks; "Today" returns to the current one. */
export function DayPicker({ day, step = 1, onChange }: { day: string; step?: number; onChange: (day: string) => void }) {
  const unit = step === 7 ? 'week' : 'day'
  return (
    <>
      <button className="secondary icon" aria-label={`Previous ${unit}`} onClick={() => onChange(addDays(day, -step))}><ChevronLeft size={18} aria-hidden /></button>
      <input type="date" aria-label={step === 7 ? 'Week of' : 'Day'} required value={day} onChange={(e) => e.target.value && onChange(e.target.value)} />
      <button className="secondary icon" aria-label={`Next ${unit}`} onClick={() => onChange(addDays(day, step))}><ChevronRight size={18} aria-hidden /></button>
      <button className="secondary" onClick={() => onChange(dayOf(Date.now()))}>Today</button>
    </>
  )
}

/** Shows loading and error states; keeps old data on screen if a reload fails. */
export function Loaded<T>({ from, children }: { from: { data?: T; error?: string }; children: (data: T) => ReactNode }) {
  return (
    <>
      <ErrorNote>{from.error}</ErrorNote>
      {from.data !== undefined ? children(from.data) : !from.error && <div className="skeleton" role="status" aria-label="Loading"><i /><i /><i /><i /></div>}
    </>
  )
}

export const Empty = ({ children }: { children: ReactNode }) => <p className="empty">{children}</p>

/** A side panel for details and forms. The page behind stays in view. */
export function Dialog({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = ref.current
    d?.showModal?.()
    return () => d?.close?.()
  }, [])
  return (
    <dialog ref={ref} aria-label={title} onCancel={(e) => { e.preventDefault(); onClose() }}>
      <header><h2>{title}</h2><button type="button" className="quiet icon" onClick={onClose} aria-label="Close"><X size={20} aria-hidden /></button></header>
      <div className="body">{children}</div>
    </dialog>
  )
}

type Action = ReturnType<typeof useAction>

export function Form({ submit, onSubmit, action, children }: { submit: string; onSubmit: (form: FormData) => void; action: Action; children: ReactNode }) {
  return (
    <form onSubmit={(e: FormEvent<HTMLFormElement>) => { e.preventDefault(); onSubmit(new FormData(e.currentTarget)) }}>
      {children}
      <ErrorNote focus>{action.error}</ErrorNote>
      <button disabled={action.busy}>{submit}</button>
    </form>
  )
}

export const Field = ({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) => (
  <label className="field"><span>{label}</span>{children}{hint && <small>{hint}</small>}</label>
)

/** For actions that cannot be undone: the first click asks, the second acts. */
export function ConfirmButton({ label, confirm, keep, busy, onConfirm }: { label: string; confirm: string; keep: string; busy: boolean; onConfirm: () => void }) {
  const [asking, setAsking] = useState(false)
  if (!asking) return <button type="button" className="secondary" onClick={() => setAsking(true)}>{label}</button>
  return (
    <span className="actions" role="group" aria-label={confirm}>
      <button type="button" className="danger" autoFocus disabled={busy} onClick={onConfirm}>{confirm}</button>
      <button type="button" className="secondary" onClick={() => setAsking(false)}>{keep}</button>
    </span>
  )
}

export function Severity({ level }: { level: number }) {
  if (level === 0) return <span className="tag ok"><Check size={14} aria-hidden />Stable</span>
  return level === 1 ? <span className="tag warn"><TriangleAlert size={14} aria-hidden />Urgent</span> : <span className="tag critical"><OctagonAlert size={14} aria-hidden />Critical</span>
}

const triageNames = ['Awaiting triage', 'Immediate', 'Very urgent', 'Urgent', 'Standard', 'Non-urgent']
export const TriageTag = ({ level }: { level: number }) => (
  <span className={`tag triage-${level}`}>{level > 0 && `${level} · `}{triageNames[level]}</span>
)

export const bedStates: Record<BedState, { name: string; icon: LucideIcon }> = {
  free: { name: 'Free', icon: CheckCircle2 }, reserved: { name: 'Reserved', icon: Clock }, occupied: { name: 'Occupied', icon: BedDouble },
  cleaning: { name: 'Cleaning', icon: Brush }, out_of_service: { name: 'Out of service', icon: Wrench },
}

export const Allergies = ({ text }: { text: string }) => (text ? <span className="tag allergy"><AlertTriangle size={14} aria-hidden />Allergy: {text}</span> : null)

export function LabFlag({ order }: { order: LabOrder }) {
  switch (order.flag) {
    case 'critical': return <span className="tag critical"><OctagonAlert size={14} aria-hidden />Critical</span>
    case 'high': return <span className="tag warn">↑ High</span>
    case 'low': return <span className="tag warn">↓ Low</span>
    case 'normal': return <span className="tag ok"><Check size={14} aria-hidden />Normal</span>
    default: return <span className="tag info">{order.state === 'collected' ? 'In the lab' : 'Waiting for sample'}</span>
  }
}
