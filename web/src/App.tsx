import {
  Activity, BarChart3, BedDouble, CalendarClock, CalendarRange, Receipt, Scissors, Tags, BellRing, CalendarDays, ClipboardList, FlaskConical, LayoutDashboard, LogOut, Menu, MonitorUp, Pill, ScrollText,
  Siren, Syringe, TestTubes, UserCog, Users, Wifi, WifiOff, type LucideIcon,
} from 'lucide-react'
import { useCallback, useEffect, useMemo, useState, type ReactElement } from 'react'
import { NavLink, Navigate, Route, Routes, useLocation, useNavigate } from 'react-router-dom'
import { ApiError, get, onSignedOut, post, type Profile } from './api'
import { AlertBanner, ResultBanner } from './AlertBanner'
import { LiveProvider, useLiveStatus } from './live'
import { PatientPicker } from './PatientPicker'
import { SessionContext, useSession } from './session'
import { ErrorNote, Toaster, setHospitalClock, useAction } from './ui'
import { Alerts } from './pages/Alerts'
import { Appointments } from './pages/Appointments'
import { Audit } from './pages/Audit'
import { Beds } from './pages/Beds'
import { Dashboard } from './pages/Dashboard'
import { Display } from './pages/Display'
import { Emergency } from './pages/Emergency'
import { AccountPage, Billing, InvoicePage } from './pages/Billing'
import { SummaryPage } from './pages/Discharge'
import { LabPage, Results } from './pages/Lab'
import { ChangePassword, Login } from './pages/Login'
import { MedicationRound } from './pages/MedicationRound'
import { Monitor, PatientVitals } from './pages/Monitor'
import { PatientPage } from './pages/Patient'
import { Patients } from './pages/Patients'
import { Pharmacy } from './pages/Pharmacy'
import { Prices } from './pages/Prices'
import { Queue } from './pages/Queue'
import { Reports } from './pages/Reports'
import { MyShifts, Shifts } from './pages/Shifts'
import { Theatre } from './pages/Theatre'
import { StaffPage } from './pages/Staff'

interface Screen { path: string; name: string; need: string; icon: LucideIcon; page: ReactElement }
const groups: { name: string; screens: Screen[] }[] = [
  { name: 'Overview', screens: [
    { path: '/dashboard', name: 'Dashboard', need: 'dashboard.view', icon: LayoutDashboard, page: <Dashboard /> },
    { path: '/reports', name: 'Reports', need: 'report.view', icon: BarChart3, page: <Reports /> },
  ] },
  { name: 'Front desk', screens: [
    { path: '/appointments', name: 'Appointments', need: 'appointment.view', icon: CalendarDays, page: <Appointments /> },
    { path: '/queue', name: 'Outpatients', need: 'queue.view', icon: ClipboardList, page: <Queue /> },
    { path: '/patients', name: 'Patients', need: 'patient.read', icon: Users, page: <Patients /> },
  ] },
  { name: 'Care', screens: [
    { path: '/emergency', name: 'Emergency', need: 'emergency.view', icon: Siren, page: <Emergency /> },
    { path: '/beds', name: 'Beds', need: 'bed.view', icon: BedDouble, page: <Beds /> },
    { path: '/monitor', name: 'Vitals', need: 'vitals.view', icon: Activity, page: <Monitor /> },
    { path: '/round', name: 'Medication round', need: 'dose.view', icon: Syringe, page: <MedicationRound /> },
    { path: '/alerts', name: 'Alerts', need: 'alert.view', icon: BellRing, page: <Alerts /> },
    { path: '/theatre', name: 'Theatres', need: 'theatre.view', icon: Scissors, page: <Theatre /> },
  ] },
  { name: 'Services', screens: [
    { path: '/results', name: 'My results', need: 'lab.order', icon: TestTubes, page: <Results /> },
    { path: '/lab', name: 'Laboratory', need: 'lab.view', icon: FlaskConical, page: <LabPage /> },
    { path: '/pharmacy', name: 'Pharmacy', need: 'prescription.dispense', icon: Pill, page: <Pharmacy /> },
    { path: '/billing', name: 'Billing', need: 'billing.manage', icon: Receipt, page: <Billing /> },
  ] },
  { name: 'Administration', screens: [
    { path: '/shifts', name: 'Shift plan', need: 'shift.manage', icon: CalendarRange, page: <Shifts /> },
    { path: '/prices', name: 'Prices', need: 'price.manage', icon: Tags, page: <Prices /> },
    { path: '/staff', name: 'Staff and wards', need: 'staff.manage', icon: UserCog, page: <StaffPage /> },
    { path: '/audit', name: 'Audit log', need: 'audit.view', icon: ScrollText, page: <Audit /> },
  ] },
]
/** Where each role starts work. */
const home: Record<Profile['role'], string> = { admin: '/dashboard', reception: '/appointments', nurse: '/beds', doctor: '/queue', lab: '/lab', pharmacist: '/pharmacy', billing: '/billing' }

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
  const go = useNavigate()
  const signedIn = useCallback((p: Profile) => { setHospitalClock(p.utcOffset); setMe(p) }, [])
  const refresh = useCallback(async () => {
    try {
      signedIn(await get<Profile>('/api/me'))
      setError('')
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) setMe(null)
      else setError((e as Error).message)
    }
  }, [signedIn])
  useEffect(() => {
    onSignedOut(() => setMe(null))
    void refresh()
  }, [refresh])
  const session = useMemo(() => (me ? { me, refresh } : null), [me, refresh])

  if (me === undefined) return <main className="centre">{error ? <><ErrorNote>{error}</ErrorNote><button onClick={refresh}>Try again</button></> : 'Loading…'}</main>
  if (!session) return <Login onDone={(p) => { go(home[p.role], { replace: true }); signedIn(p) }} />
  return (
    <SessionContext value={session}>
      {session.me.mustChangePassword ? <ChangePassword /> : <LiveProvider key={session.me.id} path="/api/events"><Layout /></LiveProvider>}
    </SessionContext>
  )
}

function Layout() {
  const { me, can, refresh } = useSession()
  const action = useAction()
  const go = useNavigate()
  const { pathname } = useLocation()
  const [menu, setMenu] = useState(false)
  useEffect(() => { setMenu(false); window.scrollTo(0, 0) }, [pathname])
  const mine = groups.map((g) => ({ ...g, screens: g.screens.filter((s) => can(s.need)) })).filter((g) => g.screens.length > 0)
  return (
    <div className="layout">
      {menu && <button className="shade" aria-label="Close menu" onClick={() => setMenu(false)} />}
      <nav id="menu" aria-label="Main" className={menu ? 'sidebar open' : 'sidebar'} onKeyDown={(e) => e.key === 'Escape' && setMenu(false)}>
        <div className="brand"><img src="/icon.svg" alt="" width="34" height="34" /><span>Wardwren</span></div>
        {mine.map((g) => (
          <div key={g.name}>
            <h2>{g.name}</h2>
            {g.screens.map((s) => <NavLink key={s.path} to={s.path}><s.icon size={18} aria-hidden />{s.name}</NavLink>)}
          </div>
        ))}
        <div className="foot"><NavLink to="/my-shifts"><CalendarClock size={18} aria-hidden />My shifts</NavLink><a href="/display" target="_blank" rel="noreferrer"><MonitorUp size={18} aria-hidden />Waiting-room screen</a></div>
      </nav>
      <div className="content">
        <div className="topbar">
          <button className="menu secondary icon" aria-label="Menu" aria-controls="menu" aria-expanded={menu} onClick={() => setMenu(true)}><Menu size={20} aria-hidden /></button>
          {can('patient.read') && <PatientPicker label="Find a patient" onPick={(p) => go(`/patients/${p.id}`)} />}
          <LiveBadge />
          <span className="spacer" />
          <ErrorNote>{action.error}</ErrorNote>
          <span className="who">{me.name}<small className="cap">{me.role}</small></span>
          <button className={me.onDuty ? 'secondary duty on' : 'secondary duty'} aria-pressed={me.onDuty} disabled={action.busy}
            onClick={() => action.run(async () => { await post('/api/me/duty', { onDuty: !me.onDuty }); await refresh() })}>
            {me.onDuty ? 'On duty' : 'Off duty'}
          </button>
          <button className="quiet icon" aria-label="Sign out" title="Sign out" onClick={() => action.run(async () => { await post('/api/logout'); await refresh() })}><LogOut size={18} aria-hidden /></button>
        </div>
        {can('alert.view') && <AlertBanner />}
        {can('lab.order') && <ResultBanner />}
        <main>
          <Routes>
            {mine.flatMap((g) => g.screens).map((s) => <Route key={s.path} path={s.path} element={s.page} />)}
            {can('patient.read') && <Route path="/patients/:id/:tab?" element={<PatientPage />} />}
            <Route path="/my-shifts" element={<MyShifts />} />
            {can('chart.view') && <Route path="/stays/:id" element={<SummaryPage />} />}
            {can('billing.manage') && <Route path="/billing/accounts/:id" element={<AccountPage />} />}
            {can('billing.manage') && <Route path="/billing/invoices/:id" element={<InvoicePage />} />}
            {can('vitals.view') && <Route path="/monitor/:id" element={<PatientVitals />} />}
            <Route path="*" element={<Navigate to={home[me.role]} replace />} />
          </Routes>
        </main>
      </div>
      <Toaster />
    </div>
  )
}

export function LiveBadge() {
  const status = useLiveStatus()
  return (
    <span className={`live is-${status}`} role="status">
      {status === 'reconnecting' ? <WifiOff size={16} aria-hidden /> : <Wifi size={16} aria-hidden />}
      {status === 'live' ? 'Live' : status === 'connecting' ? 'Connecting…' : 'Reconnecting… information may be out of date'}
    </span>
  )
}
