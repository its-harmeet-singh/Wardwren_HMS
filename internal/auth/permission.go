// Package auth holds roles, permissions, passwords and sign-in limits.
package auth

import "slices"

type Role string

const (
	Admin      Role = "admin"
	Reception  Role = "reception"
	Nurse      Role = "nurse"
	Doctor     Role = "doctor"
	Lab        Role = "lab"
	Pharmacist Role = "pharmacist"
	Billing    Role = "billing"
)

var Roles = []Role{Admin, Reception, Nurse, Doctor, Lab, Pharmacist, Billing}

type Permission string

const (
	StaffManage      Permission = "staff.manage"
	WardManage       Permission = "ward.manage"
	DashboardView    Permission = "dashboard.view"
	AuditView        Permission = "audit.view"
	PatientRead      Permission = "patient.read"
	PatientWrite     Permission = "patient.write"
	QueueView        Permission = "queue.view"
	QueueIssue       Permission = "queue.issue"
	QueueCall        Permission = "queue.call"
	EmergencyView    Permission = "emergency.view"
	EmergencyArrive  Permission = "emergency.arrive"
	Triage           Permission = "emergency.triage"
	EmergencyClose   Permission = "emergency.close"
	BedView          Permission = "bed.view"
	BedAssign        Permission = "bed.assign"
	AdmissionView    Permission = "admission.view"
	AdmissionRequest Permission = "admission.request" // also discharge
	VitalsView       Permission = "vitals.view"
	VitalsRecord     Permission = "vitals.record"
	AlertView        Permission = "alert.view"
	AlertAck         Permission = "alert.ack"
	VisitView        Permission = "appointment.view"
	VisitManage      Permission = "appointment.manage"
	ChartView        Permission = "chart.view"
	NoteConsult      Permission = "note.consult"
	NoteNursing      Permission = "note.nursing"
	MedicineView     Permission = "medicine.view"
	Prescribe        Permission = "prescription.write"
	Dispense         Permission = "prescription.dispense"
	StockManage      Permission = "stock.manage"
	DoseView         Permission = "dose.view"
	DoseGive         Permission = "dose.give"
	LabView          Permission = "lab.view"
	LabOrder         Permission = "lab.order" // also review results
	LabCollect       Permission = "lab.collect"
	LabResult        Permission = "lab.result"
	TheatreView      Permission = "theatre.view"
	TheatreSchedule  Permission = "theatre.schedule" // also cancel
	TheatreRun       Permission = "theatre.run"
	InsuranceEdit    Permission = "insurance.edit"
	BillingManage    Permission = "billing.manage"
	PriceManage      Permission = "price.manage"
	ShiftManage      Permission = "shift.manage"
	ReportView       Permission = "report.view"
)

var granted = map[Permission][]Role{
	StaffManage:      {Admin},
	WardManage:       {Admin},
	DashboardView:    {Admin},
	AuditView:        {Admin},
	PatientRead:      {Reception, Nurse, Doctor},
	PatientWrite:     {Reception},
	QueueView:        {Reception, Nurse, Doctor},
	QueueIssue:       {Reception},
	QueueCall:        {Doctor},
	EmergencyView:    {Reception, Nurse, Doctor},
	EmergencyArrive:  {Reception, Nurse},
	Triage:           {Nurse},
	EmergencyClose:   {Nurse, Doctor},
	BedView:          {Admin, Reception, Nurse, Doctor},
	BedAssign:        {Nurse},
	AdmissionView:    {Nurse, Doctor},
	AdmissionRequest: {Doctor},
	VitalsView:       {Nurse, Doctor},
	VitalsRecord:     {Nurse},
	AlertView:        {Nurse, Doctor},
	AlertAck:         {Nurse, Doctor},
	VisitView:        {Reception, Doctor},
	VisitManage:      {Reception},
	ChartView:        {Nurse, Doctor},
	NoteConsult:      {Doctor},
	NoteNursing:      {Nurse},
	MedicineView:     {Doctor, Pharmacist},
	Prescribe:        {Doctor},
	Dispense:         {Pharmacist},
	StockManage:      {Pharmacist},
	DoseView:         {Nurse, Doctor},
	DoseGive:         {Nurse},
	LabView:          {Nurse, Doctor, Lab},
	LabOrder:         {Doctor},
	LabCollect:       {Nurse, Lab},
	LabResult:        {Lab},
	TheatreView:      {Nurse, Doctor},
	TheatreSchedule:  {Doctor},
	TheatreRun:       {Nurse, Doctor},
	InsuranceEdit:    {Reception, Billing},
	BillingManage:    {Billing},
	PriceManage:      {Admin}, // whoever sends the bills does not set the prices
	ShiftManage:      {Admin},
	ReportView:       {Admin},
}

func Can(r Role, p Permission) bool { return slices.Contains(granted[p], r) }

// PermissionsOf lists what a role may do, so the interface can hide the rest.
// The server still checks every request.
func PermissionsOf(r Role) []Permission {
	out := []Permission{}
	for p := range granted {
		if Can(r, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}
