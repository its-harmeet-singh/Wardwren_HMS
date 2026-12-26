import { useCallback, useEffect, useMemo, useState, type ReactElement } from 'react'
import { NavLink, Navigate, Route, Routes } from 'react-router-dom'
import { ApiError, get, onSignedOut, post, type Profile } from './api'
import { AlertBanner } from './AlertBanner'
import { LiveProvider, useLiveStatus } from './live'
import { SessionContext, useSession } from './session'
import { ErrorNote, useAction } from './ui'
import { Alerts } from './pages/Alerts'
import { Audit } from './pages/Audit'
import { Beds } from './pages/Beds'
import { Dashboard } from './pages/Dashboard'
import { Display } from './pages/Display'
import { Emergency } from './pages/Emergency'
import { ChangePassword, Login } from './pages/Login'
import { Monitor, PatientVitals } from './pages/Monitor'
import { PatientPage, Patients } from './pages/Patients'
import { Queue } from './pages/Queue'
import { StaffPage } from './pages/Staff'

const screens: { path: string; name: string; need: string; page: ReactElement }[] = [
  { path: '/dashboard', name: 'Dashboard', need: 'dashboard.view', page: <Dashboard /> },
  { path: '/emergency', name: 'Emergency', need: 'emergency.view', page: <Emergency /> },
  { path: '/queue', name: 'Outpatients', need: 'queue.view', page: <Queue /> },
  { path: '/patients', name: 'Patients', need: 'patient.read', page: <Patients /> },
  { path: '/beds', name: 'Beds', need: 'bed.view', page: <Beds /> },
  { path: '/monitor', name: 'Vitals', need: 'vitals.view', page: <Monitor /> },
  { path: '/alerts', name: 'Alerts', need: 'alert.view', page: <Alerts /> },
  { path: '/staff', name: 'Staff and wards', need: 'staff.manage', page: <StaffPage /> },
  { path: '/audit', name: 'Audit log', need: 'audit.view', page: <Audit /> },
]

export function App() {
  return (
    <Routes>
      <Route path="/display" element={<LiveProvider path="/api/display/events"><Display /></LiveProvider>} />
      <Route path="*" element={<SignedInApp />} />
    </Routes>
  )
}

function SignedInApp() {
  const [me, setMe] = useState<Profile | null>()
  const [error, setError] = useState('')
  const refresh = useCallback(async () => {
    try {
      setMe(await get<Profile>('/api/me'))
      setError('')
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) setMe(null)
      else setError((e as Error).message)
    }
  }, [])
  useEffect(() => {
    onSignedOut(() => setMe(null))
    void refresh()
  }, [refresh])
  const session = useMemo(() => (me ? { me, refresh } : null), [me, refresh])

  if (me === undefined) return <main className="centre">{error ? <><ErrorNote>{error}</ErrorNote><button onClick={refresh}>Try again</button></> : 'Loading…'}</main>
  if (!session) return <Login onDone={setMe} />
  return (
    <SessionContext value={session}>
      {session.me.mustChangePassword ? <ChangePassword /> : <LiveProvider key={session.me.id} path="/api/events"><Layout /></LiveProvider>}
    </SessionContext>
  )
}

function Layout() {
  const { me, can, refresh } = useSession()
  const action = useAction()
  const mine = screens.filter((s) => can(s.need))
  return (
    <div className="layout">
      <nav aria-label="Main">
        <div className="brand"><img src="/icon.svg" alt="" width="28" height="28" /> HMS</div>
        {mine.map((s) => <NavLink key={s.path} to={s.path}>{s.name}</NavLink>)}
        <a href="/display" target="_blank" rel="noreferrer">Waiting-room screen ↗</a>
      </nav>
      <div className="content">
        <div className="topbar">
          <LiveBadge />
          <span className="spacer" />
          <ErrorNote>{action.error}</ErrorNote>
          <span>{me.name} <span className="muted">({me.role})</span></span>
          <button className={me.onDuty ? 'duty on' : 'duty'} aria-pressed={me.onDuty} disabled={action.busy}
            onClick={() => action.run(async () => { await post('/api/me/duty', { onDuty: !me.onDuty }); await refresh() })}>
            {me.onDuty ? '● On duty' : '○ Off duty'}
          </button>
          <button className="quiet" onClick={() => action.run(async () => { await post('/api/logout'); await refresh() })}>Sign out</button>
        </div>
        {can('alert.view') && <AlertBanner />}
        <main>
          <Routes>
            {mine.map((s) => <Route key={s.path} path={s.path} element={s.page} />)}
            {can('patient.read') && <Route path="/patients/:id" element={<PatientPage />} />}
            {can('vitals.view') && <Route path="/monitor/:id" element={<PatientVitals />} />}
            <Route path="*" element={<Navigate to={mine[0]?.path ?? '/'} replace />} />
          </Routes>
        </main>
      </div>
    </div>
  )
}

export function LiveBadge() {
  const status = useLiveStatus()
  return (
    <span className={`live ${status}`} role="status">
      {status === 'live' ? '● Live' : status === 'connecting' ? '○ Connecting…' : '○ Reconnecting… information may be out of date'}
    </span>
  )
}
