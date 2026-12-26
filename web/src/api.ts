export type Role = 'admin' | 'reception' | 'nurse' | 'doctor' | 'lab' | 'pharmacist' | 'billing'

export interface Staff {
  id: number; username: string; name: string; role: Role; wardId: number
  onDuty: boolean; active: boolean; mustChangePassword: boolean
}
export interface Profile extends Staff { permissions: string[]; utcOffset: number }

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
  patientId: number; patient: string; mrn: string; doctorId: number; doctor: string; issuedAt: number; bookedWith: string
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
  theatres: { name: string; until: number; next: number }[]
  appointments: number; labPending: number; toDispense: number; lowStock: number; overdueDoses: number
}
export interface AuditEntry { id: number; at: number; actor: string; action: string; entity: string; entityId: number; detail: string }

export interface Doctor { id: number; name: string }
export interface Appointment {
  id: number; patientId: number; patient: string; mrn: string; doctorId: number; doctor: string; department: string
  startsAt: number; reason: string; state: 'booked' | 'arrived' | 'completed' | 'missed'
}
export interface Note { id: number; kind: 'consultation' | 'nursing'; author: string; writtenAt: number; complaint: string; findings: string; diagnosis: string; plan: string }
export interface Prescription {
  id: number; patientId: number; patient: string; mrn: string; allergies: string; inpatient: boolean; bed: string; medicine: string; doctor: string
  state: 'ordered' | 'dispensed' | 'finished' | 'stopped'; orderedAt: number; quantity: number
  medicineId: number; unitsPerDose: number; timesPerDay: number; days: number; instructions: string; overrideReason: string
  dosesGiven: number; dosesTotal: number
}
export interface Medicine {
  id: number; name: string; strength: string; form: string; allergens: string; reorderLevel: number; stock: number
  batches: { id: number; number: string; expiresOn: string; quantity: number; expired: boolean }[]
}
export interface Dose {
  id: number; patientId: number; patient: string; allergies: string; wardId: number; bed: string; medicine: string; unitsPerDose: number
  instructions: string; overrideReason: string; dueAt: number; state: 'due' | 'given' | 'withheld'; recordedAt: number; recordedBy: string; reason: string
}
export interface LabTest { id: number; name: string; sample: string; unit: string; low: number; high: number; criticalLow: number | null; criticalHigh: number | null }
export interface LabOrder {
  id: number; label: string; patientId: number; patient: string; mrn: string; bed: string; test: LabTest; doctor: string; urgent: boolean
  state: 'ordered' | 'collected' | 'resulted'; orderedAt: number; collectedAt: number; resultedAt: number
  value: number | null; flag: '' | 'normal' | 'low' | 'high' | 'critical'; comment: string; seen: boolean
}
export interface Stay { admissionId: number; ward: string; reason: string; admittedAt: number; dischargedAt: number; diagnosis: string }
export interface Chart { notes: Note[]; prescriptions: Prescription[]; lab: LabOrder[]; stays: Stay[]; operations: Operation[] }

export interface Named { id: number; name: string }
export interface Procedure extends Named { minutes: number }
export interface Operation {
  id: number; patientId: number; patient: string; mrn: string; allergies: string; theatreId: number; theatre: string; surgeonId: number; surgeon: string
  procedure: string; startsAt: number; endsAt: number; state: 'scheduled' | 'in_theatre' | 'recovery' | 'done' | 'cancelled'
  startedAt: number; finishedAt: number; cancelReason: string
}
export interface Summary {
  patientId: number; patient: string; mrn: string; dob: string; sex: string; allergies: string; ward: string; reason: string; admittedAt: number; dischargedAt: number
  doctor: string; diagnosis: string; treatment: string; instructions: string; followUpOn: string; medicines: string[]; operations: string[]
}

/** Amounts of money are in cents. */
export type Category = 'consultation' | 'emergency' | 'ward' | 'medicine' | 'lab' | 'operation'
export interface Account { patientId: number; patient: string; mrn: string; admitted: boolean; items: number; total: number; since: number }
export interface Charge { id: number; category: Category; description: string; quantity: number; unitPrice: number; chargedAt: number }
export interface Insurance { insurer: string; policyNumber: string; coverPercent: number }
export interface Claim { id: number; insurer: string; policyNumber: string; amount: number; approved: number; state: 'submitted' | 'approved' | 'rejected' | 'paid'; reason: string; submittedAt: number }
export interface Invoice {
  id: number; number: string; patientId: number; patient: string; mrn: string; issuedAt: number; total: number; paid: number; patientDue: number; claim: Claim | null
}
export interface InvoiceDetail extends Invoice { charges: Charge[]; payments: { amount: number; method: string; paidAt: number; by: string }[]; insurance: Insurance }
export interface Price { kind: 'fee' | 'ward' | 'procedure' | 'lab' | 'medicine'; id: number; name: string; amount: number }

export type Period = 'early' | 'late' | 'night'
export interface Shift { staffId: number; day: string; period: Period }
export interface Roster { staff: { id: number; name: string; role: Role }[]; shifts: Shift[] }
export interface DayCount { day: string; outpatients: number; emergency: number; admissions: number; operations: number; billed: number }
export interface Report {
  days: DayCount[]; discharges: number; averageStay: number; noShows: number; emergencyWait: number; emergencyOnTarget: number; emergencySeen: number
  cancelled: number; labTurnaround: number; collected: number; outstanding: number
  occupancy: { name: string; value: number }[]; income: { name: Category; value: number }[]
}

export class ApiError extends Error {
  constructor(readonly status: number, message: string, readonly code = '') { super(message) }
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
    throw new ApiError(res.status, data.error ?? 'Something went wrong', data.code)
  }
  return data as T
}

export const get = <T,>(path: string) => call<T>('GET', path)
export const post = <T = void,>(path: string, body: unknown = {}) => call<T>('POST', path, body)
export const put = (path: string, body: unknown) => call<void>('PUT', path, body)
