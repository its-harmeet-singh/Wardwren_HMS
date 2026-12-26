// Package auth holds roles, permissions, passwords and sign-in limits.
package auth

import "slices"

type Role string

const (
	Admin     Role = "admin"
	Reception Role = "reception"
	Nurse     Role = "nurse"
	Doctor    Role = "doctor"
)

var Roles = []Role{Admin, Reception, Nurse, Doctor}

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
