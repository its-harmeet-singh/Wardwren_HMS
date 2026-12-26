package api

import (
	"slices"
	"strconv"
	"time"

	"hms/internal/auth"
	"hms/internal/store"
	"hms/internal/vitals"
)

type profileView struct {
	store.Staff
	Permissions []auth.Permission `json:"permissions"`
	UTCOffset   int               `json:"utcOffset"` // minutes; the interface shows the hospital's time
}

func profile(s store.Staff) profileView {
	_, offset := time.Now().Zone()
	return profileView{s, auth.PermissionsOf(s.Role), offset / 60}
}

type created struct {
	ID int64 `json:"id"`
}

type nothing struct{}

// withBody adapts an operation that takes a JSON body and returns only an error.
func withBody[T any](fn func(*server, *request, T) error) func(*server, *request) (any, error) {
	return func(s *server, r *request) (any, error) {
		var in T
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		return nil, fn(s, r, in)
	}
}

// creating adapts an operation that takes a JSON body and returns a new ID.
func creating[T any](fn func(*server, *request, T) (int64, error)) func(*server, *request) (any, error) {
	return func(s *server, r *request) (any, error) {
		var in T
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		id, err := fn(s, r, in)
		return created{id}, err
	}
}

type bedChoice struct {
	BedID int64 `json:"bedId"`
}

var routes = slices.Concat(clinicalRoutes, operationsRoutes, []route{
	{"GET", "/api/me", "", func(s *server, r *request) (any, error) { return profile(r.staff), nil }},
	{"POST", "/api/me/duty", "", withBody(func(s *server, r *request, in struct {
		OnDuty bool `json:"onDuty"`
	}) error {
		return s.Store.SetDuty(r.Context(), r.staff.Actor(), in.OnDuty)
	})},
	{"POST", "/api/me/password", "", withBody(func(s *server, r *request, in struct {
		Current string `json:"current"`
		Next    string `json:"next"`
	}) error {
		c, err := r.Cookie(cookieName)
		if err != nil {
			return err
		}
		return s.Store.ChangePassword(r.Context(), r.staff.Actor(), c.Value, in.Current, in.Next)
	})},
	{"POST", "/api/logout", "", func(s *server, r *request) (any, error) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			return nil, err
		}
		return nil, s.Store.EndSession(r.Context(), r.staff.Actor(), c.Value)
	}},

	{"GET", "/api/dashboard", auth.DashboardView, func(s *server, r *request) (any, error) { return s.Store.Dashboard(r.Context()) }},
	{"GET", "/api/audit", auth.AuditView, func(s *server, r *request) (any, error) {
		before, _ := strconv.ParseInt(r.FormValue("before"), 10, 64)
		return s.Store.Audit(r.Context(), before)
	}},
	{"GET", "/api/staff", auth.StaffManage, func(s *server, r *request) (any, error) { return s.Store.StaffList(r.Context()) }},
	{"POST", "/api/staff", auth.StaffManage, creating(func(s *server, r *request, in store.NewStaff) (int64, error) {
		in.MustChange = true
		return s.Store.CreateStaff(r.Context(), r.staff.Actor(), in)
	})},
	{"PUT", "/api/staff/{id}", auth.StaffManage, withBody(func(s *server, r *request, in store.StaffUpdate) error {
		return s.Store.UpdateStaff(r.Context(), r.staff.Actor(), r.id(), in)
	})},

	{"GET", "/api/patients", auth.PatientRead, func(s *server, r *request) (any, error) {
		return s.Store.SearchPatients(r.Context(), r.FormValue("q"))
	}},
	{"GET", "/api/patients/similar", auth.PatientRead, func(s *server, r *request) (any, error) {
		return s.Store.SimilarPatients(r.Context(), r.FormValue("name"), r.FormValue("dob"))
	}},
	{"POST", "/api/patients", auth.PatientWrite, creating(func(s *server, r *request, in store.PatientInput) (int64, error) {
		return s.Store.CreatePatient(r.Context(), r.staff.Actor(), in)
	})},
	{"GET", "/api/patients/{id}", auth.PatientRead, func(s *server, r *request) (any, error) {
		p, err := s.Store.Patient(r.Context(), r.id())
		if err != nil {
			return nil, err
		}
		return p, s.Store.LogPatientView(r.Context(), r.staff.Actor(), p.ID)
	}},
	{"PUT", "/api/patients/{id}", auth.PatientWrite, withBody(func(s *server, r *request, in store.PatientInput) error {
		return s.Store.UpdatePatient(r.Context(), r.staff.Actor(), r.id(), in)
	})},

	{"GET", "/api/departments", auth.QueueView, func(s *server, r *request) (any, error) { return s.Store.Departments(r.Context()) }},
	{"GET", "/api/tokens", auth.QueueView, func(s *server, r *request) (any, error) { return s.Store.Tokens(r.Context()) }},
	{"POST", "/api/tokens", auth.QueueIssue, func(s *server, r *request) (any, error) {
		var in struct {
			PatientID    int64 `json:"patientId"`
			DepartmentID int64 `json:"departmentId"`
		}
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		return s.Store.IssueToken(r.Context(), r.staff.Actor(), in.PatientID, in.DepartmentID)
	}},
	{"POST", "/api/tokens/next", auth.QueueCall, creating(func(s *server, r *request, in struct {
		DepartmentID int64 `json:"departmentId"`
	}) (int64, error) {
		return s.Store.CallNext(r.Context(), r.staff.Actor(), in.DepartmentID)
	})},
	{"POST", "/api/tokens/{id}/state", auth.QueueCall, withBody(func(s *server, r *request, in struct {
		State string `json:"state"`
	}) error {
		return s.Store.MoveToken(r.Context(), r.staff.Actor(), r.id(), in.State)
	})},

	{"GET", "/api/emergency", auth.EmergencyView, func(s *server, r *request) (any, error) { return s.Store.Emergency(r.Context()) }},
	{"POST", "/api/emergency", auth.EmergencyArrive, creating(func(s *server, r *request, in struct {
		PatientID int64  `json:"patientId"`
		Complaint string `json:"complaint"`
	}) (int64, error) {
		return s.Store.EmergencyArrive(r.Context(), r.staff.Actor(), in.PatientID, in.Complaint)
	})},
	{"POST", "/api/emergency/{id}/triage", auth.Triage, withBody(func(s *server, r *request, in struct {
		Level int `json:"level"`
	}) error {
		return s.Store.Triage(r.Context(), r.staff.Actor(), r.id(), in.Level)
	})},
	{"POST", "/api/emergency/{id}/close", auth.EmergencyClose, withBody(func(s *server, r *request, in struct {
		Outcome string `json:"outcome"`
	}) error {
		return s.Store.CloseEmergency(r.Context(), r.staff.Actor(), r.id(), in.Outcome)
	})},

	{"GET", "/api/wards", auth.BedView, func(s *server, r *request) (any, error) { return s.Store.Wards(r.Context()) }},
	{"POST", "/api/wards", auth.WardManage, creating(func(s *server, r *request, in struct {
		Name string `json:"name"`
		Code string `json:"code"`
	}) (int64, error) {
		return s.Store.CreateWard(r.Context(), r.staff.Actor(), in.Name, in.Code)
	})},
	{"GET", "/api/beds", auth.BedView, func(s *server, r *request) (any, error) {
		return s.Store.Beds(r.Context(), auth.Can(r.staff.Role, auth.AdmissionView))
	}},
	{"POST", "/api/beds", auth.WardManage, creating(func(s *server, r *request, in struct {
		WardID int64 `json:"wardId"`
	}) (int64, error) {
		return s.Store.AddBed(r.Context(), r.staff.Actor(), in.WardID)
	})},
	{"POST", "/api/beds/{id}/service", auth.WardManage, withBody(func(s *server, r *request, in struct {
		InService bool `json:"inService"`
	}) error {
		return s.Store.SetBedService(r.Context(), r.staff.Actor(), r.id(), in.InService)
	})},
	{"POST", "/api/beds/{id}/clean", auth.BedAssign, withBody(func(s *server, r *request, _ nothing) error {
		return s.Store.MarkClean(r.Context(), r.staff.Actor(), r.id())
	})},

	{"GET", "/api/admissions", auth.AdmissionView, func(s *server, r *request) (any, error) { return s.Store.Admissions(r.Context()) }},
	{"POST", "/api/admissions", auth.AdmissionRequest, creating(func(s *server, r *request, in struct {
		PatientID int64  `json:"patientId"`
		WardID    int64  `json:"wardId"`
		Reason    string `json:"reason"`
	}) (int64, error) {
		return s.Store.RequestAdmission(r.Context(), r.staff.Actor(), in.PatientID, in.WardID, in.Reason)
	})},
	{"POST", "/api/admissions/{id}/reserve", auth.BedAssign, withBody(func(s *server, r *request, in bedChoice) error {
		return s.Store.ReserveBed(r.Context(), r.staff.Actor(), r.id(), in.BedID)
	})},
	{"POST", "/api/admissions/{id}/arrive", auth.BedAssign, withBody(func(s *server, r *request, _ nothing) error {
		return s.Store.ConfirmArrival(r.Context(), r.staff.Actor(), r.id())
	})},
	{"POST", "/api/admissions/{id}/transfer", auth.BedAssign, withBody(func(s *server, r *request, in bedChoice) error {
		return s.Store.Transfer(r.Context(), r.staff.Actor(), r.id(), in.BedID)
	})},
	{"POST", "/api/admissions/{id}/discharge", auth.AdmissionRequest, withBody(func(s *server, r *request, in store.SummaryInput) error {
		return s.Store.Discharge(r.Context(), r.staff.Actor(), r.id(), in)
	})},
	{"POST", "/api/admissions/{id}/cancel", auth.AdmissionRequest, withBody(func(s *server, r *request, _ nothing) error {
		return s.Store.CancelAdmission(r.Context(), r.staff.Actor(), r.id())
	})},
	{"GET", "/api/admissions/{id}/vitals", auth.VitalsView, func(s *server, r *request) (any, error) {
		patient, err := s.Store.AdmissionPatient(r.Context(), r.id())
		if err != nil {
			return nil, err
		}
		if err := s.Store.LogPatientView(r.Context(), r.staff.Actor(), patient); err != nil {
			return nil, err
		}
		return s.Store.VitalsHistory(r.Context(), r.id())
	}},
	{"POST", "/api/admissions/{id}/vitals", auth.VitalsRecord, withBody(func(s *server, r *request, in vitals.Reading) error {
		return s.Store.RecordVitals(r.Context(), r.staff.Actor(), r.id(), "nurse", in)
	})},
	{"GET", "/api/monitor", auth.VitalsView, func(s *server, r *request) (any, error) { return s.Store.Monitor(r.Context()) }},

	{"GET", "/api/alerts", auth.AlertView, func(s *server, r *request) (any, error) { return alertsFor(s, r) }},
	{"POST", "/api/alerts/{id}/ack", auth.AlertAck, withBody(func(s *server, r *request, _ nothing) error {
		return s.Store.Acknowledge(r.Context(), r.staff.Actor(), r.id())
	})},
})

type alertView struct {
	store.AlertView
	ForMe bool `json:"forMe"` // this person is expected to respond
}

// alertsFor marks the alerts sent to this person: on-duty nurses of the ward
// straight away, on-duty doctors once it has escalated.
func alertsFor(s *server, r *request) ([]alertView, error) {
	alerts, err := s.Store.Alerts(r.Context())
	out := []alertView{}
	for _, a := range alerts {
		mine := r.staff.WardID == 0 || r.staff.WardID == a.WardID
		reached := r.staff.Role == auth.Nurse || a.Level >= 1
		if r.staff.Role == auth.Doctor {
			mine = true
		}
		out = append(out, alertView{a, a.Status == "open" && r.staff.OnDuty && mine && reached})
	}
	return out, err
}
