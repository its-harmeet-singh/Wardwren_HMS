export type Role = 'admin' | 'reception' | 'nurse' | 'doctor'

export interface Staff {
  id: number; username: string; name: string; role: Role; wardId: number
  onDuty: boolean; active: boolean; mustChangePassword: boolean
}
export interface Profile extends Staff { permissions: string[] }

export interface PatientInput {
  name: string; dob: string; sex: string; phone: string; address: string; bloodGroup: string
  allergies: string; emergencyContact: string; provisional: boolean
}
export interface Patient extends PatientInput {
  id: number; mrn: string; createdAt: number
  admissionId: number; admissionState: string; ward: string; bed: string
}
export interface Department { id: number; name: string; code: string }
export interface Token {
  id: number; number: number; label: string; departmentId: number; state: 'waiting' | 'called' | 'in_consultation'
  patientId: number; patient: string; mrn: string; doctorId: number; doctor: string; issuedAt: number
}
export interface DisplayRow { department: string; serving: string[]; waiting: number }
export interface Emergency {
  id: number; patientId: number; patient: string; mrn: string; allergies: string; complaint: string
  level: number; arrivedAt: number; dueAt: number; admission: string
}
export interface Ward { id: number; name: string; code: string }
export type BedState = 'free' | 'reserved' | 'occupied' | 'cleaning' | 'out_of_service'
export interface Bed {
  id: number; code: string; wardId: number; state: BedState
  admissionId?: number; patientId?: number; patient?: string; reservedUntil?: number
}
export interface Admission {
  id: number; state: 'requested' | 'reserved' | 'active'; patientId: number; patient: string; mrn: string
  allergies: string; wardId: number; ward: string; bed: string; reason: string
  requestedAt: number; reservedUntil: number; admittedAt: number
}
export interface Reading {
  respRate: number; spo2: number; onOxygen: boolean; systolic: number; diastolic: number
  pulse: number; consciousness: string; temperature: number
}
export interface Vitals extends Reading { id: number; takenAt: number; source: string; by: string; score: number; severity: number }
export interface Monitor extends Vitals { admissionId: number; patientId: number; patient: string; wardId: number; bed: string }
export interface Alert {
  id: number; admissionId: number; patientId: number; patient: string; ward: string; bed: string
  severity: number; status: 'open' | 'acknowledged'; score: number; raisedAt: number
  acknowledgedBy: string; level: number; forMe: boolean
}
export interface Dashboard {
  wards: { name: string; occupied: number; total: number }[]
  waiting: number; oldestWaiting: number
  emergencyLevels: number[]; oldestEmergency: number; emergencyDue: number[]
  alerts: { id: number; bed: string; severity: number; score: number; raisedAt: number; acknowledgedBy: string; level: number }[]
  onDuty: Partial<Record<Role, number>>
  admittedToday: number; dischargedToday: number
}
export interface AuditEntry { id: number; at: number; actor: string; action: string; entity: string; entityId: number; detail: string }

export class ApiError extends Error {
  constructor(readonly status: number, message: string) { super(message) }
}

let whenSignedOut = () => {}
export const onSignedOut = (fn: () => void) => { whenSignedOut = fn }

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, { method, body: body === undefined ? undefined : JSON.stringify(body) })
  } catch {
    throw new ApiError(0, 'Cannot reach the server')
  }
  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    if (res.status === 401 && path !== '/api/login') whenSignedOut()
    throw new ApiError(res.status, data.error ?? 'Something went wrong')
  }
  return data as T
}

export const get = <T,>(path: string) => call<T>('GET', path)
export const post = <T = void,>(path: string, body: unknown = {}) => call<T>('POST', path, body)
export const put = (path: string, body: unknown) => call<void>('PUT', path, body)
