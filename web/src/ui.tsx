import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import type { BedState } from './api'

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

export const clock = (at: number) => new Date(at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })

export function age(dob: string) {
  if (!dob) return 'Age unknown'
  const [y = 0, m = 0, d = 0] = dob.split('-').map(Number)
  const t = new Date()
  const years = t.getFullYear() - y - (t.getMonth() + 1 < m || (t.getMonth() + 1 === m && t.getDate() < d) ? 1 : 0)
  return `${years} years`
}

/** Runs a change and keeps track of its progress and any refusal. */
export function useAction() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function run(fn: () => Promise<unknown>) {
    setBusy(true)
    setError('')
    try {
      await fn()
      return true
    } catch (e) {
      setError((e as Error).message)
      return false
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, run }
}

export const ErrorNote = ({ children }: { children?: ReactNode }) => (children ? <p className="error" role="alert">{children}</p> : null)

export function Page({ title, actions, children }: { title: string; actions?: ReactNode; children: ReactNode }) {
  useEffect(() => { document.title = `${title} · HMS` }, [title])
  return (
    <>
      <header className="page-head"><h1>{title}</h1><div className="actions">{actions}</div></header>
      {children}
    </>
  )
}

export function Panel({ title, aside, children }: { title: string; aside?: ReactNode; children: ReactNode }) {
  return <section className="panel"><header><h2>{title}</h2>{aside}</header>{children}</section>
}

/** Shows loading and error states; keeps old data on screen if a reload fails. */
export function Loaded<T>({ from, children }: { from: { data?: T; error?: string }; children: (data: T) => ReactNode }) {
  return (
    <>
      <ErrorNote>{from.error}</ErrorNote>
      {from.data === undefined ? !from.error && <p className="muted">Loading…</p> : children(from.data)}
    </>
  )
}

export const Empty = ({ children }: { children: ReactNode }) => <p className="empty">{children}</p>

export function Dialog({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = ref.current
    d?.showModal?.()
    return () => d?.close?.()
  }, [])
  return (
    <dialog ref={ref} aria-label={title} onCancel={(e) => { e.preventDefault(); onClose() }}>
      <header><h2>{title}</h2><button type="button" className="quiet" onClick={onClose} aria-label="Close">✕</button></header>
      {children}
    </dialog>
  )
}

export function Form({ submit, onSubmit, action, children }: {
  submit: string; onSubmit: (form: FormData) => void; action: { busy: boolean; error: string }; children: ReactNode
}) {
  return (
    <form onSubmit={(e: FormEvent<HTMLFormElement>) => { e.preventDefault(); onSubmit(new FormData(e.currentTarget)) }}>
      {children}
      <ErrorNote>{action.error}</ErrorNote>
      <button disabled={action.busy}>{submit}</button>
    </form>
  )
}

export const Field = ({ label, children }: { label: string; children: ReactNode }) => <label className="field"><span>{label}</span>{children}</label>

export function Severity({ level }: { level: number }) {
  if (level === 0) return <span className="tag ok">Stable</span>
  return level === 1 ? <span className="tag urgent">▲ Urgent</span> : <span className="tag critical">⬥ Critical</span>
}

const triageNames = ['Awaiting triage', 'Immediate', 'Very urgent', 'Urgent', 'Standard', 'Non-urgent']
export const TriageTag = ({ level }: { level: number }) => (
  <span className={`tag triage-${level}`}>{level > 0 && `${level} · `}{triageNames[level]}</span>
)

export const bedStates: Record<BedState, string> = {
  free: 'Free', reserved: 'Reserved', occupied: 'Occupied', cleaning: 'Cleaning', out_of_service: 'Out of service',
}

export const Allergies = ({ text }: { text: string }) => (text ? <span className="tag allergy">⚠ Allergy: {text}</span> : null)
