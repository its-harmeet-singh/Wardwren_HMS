import { ClipboardPlus, FlaskConical, HeartPulse, Pill, Receipt, ShieldCheck, Stethoscope, type LucideIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { get, post, type Profile, type Role } from '../api'
import { useSession } from '../session'
import { Field, Form, useAction } from '../ui'

interface DemoLogin { username: string; password: string; role: Role }
const icons: Record<Role, LucideIcon> = { admin: ShieldCheck, reception: ClipboardPlus, nurse: HeartPulse, doctor: Stethoscope, lab: FlaskConical, pharmacist: Pill, billing: Receipt }

export function Login({ onDone }: { onDone: (me: Profile) => void }) {
  const action = useAction()
  const [demo, setDemo] = useState<DemoLogin[]>([])
  useEffect(() => { document.title = 'Sign in · Wardwren'; get<DemoLogin[]>('/api/demo').then(setDemo, () => {}) }, [])
  const signIn = (username: string, password: string) =>
    action.run(async () => onDone(await post<Profile>('/api/login', { username, password })))
  return (
    <main className="login">
      <div className="card">
        <h1><img src="/icon.svg" alt="" width="38" height="38" />Wardwren</h1>
        <Form submit="Sign in" action={action} onSubmit={(f) => signIn(String(f.get('username')), String(f.get('password')))}>
          <Field label="Username"><input name="username" autoComplete="username" autoCapitalize="none" required autoFocus /></Field>
          <Field label="Password"><input name="password" type="password" autoComplete="current-password" required /></Field>
        </Form>
        {demo.length > 0 && (
          <section className="demo">
            <div><h2>Or try a demo account</h2><small>Open two in different browsers to watch changes arrive live. Every patient is made up.</small></div>
            <div className="roles">
              {demo.map((d) => {
                const Icon = icons[d.role]
                return <button key={d.role} className="secondary" disabled={action.busy} onClick={() => signIn(d.username, d.password)}><Icon size={22} aria-hidden />{d.role}</button>
              })}
            </div>
          </section>
        )}
      </div>
      <small>Hospital management system. Demonstration project. Not for clinical use.</small>
    </main>
  )
}

export function ChangePassword() {
  const { refresh } = useSession()
  const action = useAction()
  return (
    <main className="login">
      <div className="card">
        <h1>Choose your password</h1>
        <p className="muted">You signed in with a temporary password.</p>
        <Form submit="Save password" action={action} onSubmit={(f) => action.run(async () => {
          if (f.get('next') !== f.get('again')) throw new Error('The new passwords do not match')
          await post('/api/me/password', { current: f.get('current'), next: f.get('next') })
          await refresh()
        })}>
          <Field label="Temporary password"><input name="current" type="password" autoComplete="current-password" required /></Field>
          <Field label="New password" hint="At least 10 characters"><input name="next" type="password" autoComplete="new-password" minLength={10} required /></Field>
          <Field label="New password again"><input name="again" type="password" autoComplete="new-password" required /></Field>
        </Form>
      </div>
    </main>
  )
}
