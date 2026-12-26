package api

import (
	"hms/internal/auth"
	"hms/internal/store"
)

// act adapts an operation on the record named in the path that needs no body.
func act(fn func(*server, *request) error) func(*server, *request) (any, error) {
	return withBody(func(s *server, r *request, _ nothing) error { return fn(s, r) })
}

func addNote(kind string) func(*server, *request) (any, error) {
	return creating(func(s *server, r *request, in store.NoteInput) (int64, error) {
		return s.Store.AddNote(r.Context(), r.staff.Actor(), r.id(), kind, in)
	})
}

var clinicalRoutes = []route{
	{"GET", "/api/doctors", auth.VisitView, func(s *server, r *request) (any, error) { return s.Store.Doctors(r.Context()) }},
	{"GET", "/api/appointments", auth.VisitView, func(s *server, r *request) (any, error) {
		return s.Store.Appointments(r.Context(), r.FormValue("day"))
	}},
	{"POST", "/api/appointments", auth.VisitManage, creating(func(s *server, r *request, in store.Booking) (int64, error) {
		return s.Store.Book(r.Context(), r.staff.Actor(), in)
	})},
	{"POST", "/api/appointments/{id}/checkin", auth.VisitManage, func(s *server, r *request) (any, error) {
		return s.Store.CheckIn(r.Context(), r.staff.Actor(), r.id())
	}},
	{"POST", "/api/appointments/{id}/close", auth.VisitManage, withBody(func(s *server, r *request, in struct {
		State string `json:"state"`
	}) error {
		return s.Store.CloseBooking(r.Context(), r.staff.Actor(), r.id(), in.State)
	})},

	{"GET", "/api/patients/{id}/chart", auth.ChartView, func(s *server, r *request) (any, error) {
		if _, err := s.Store.Patient(r.Context(), r.id()); err != nil {
			return nil, err
		}
		if err := s.Store.LogPatientView(r.Context(), r.staff.Actor(), r.id()); err != nil {
			return nil, err
		}
		return s.Store.Chart(r.Context(), r.id())
	}},
	{"POST", "/api/patients/{id}/consultations", auth.NoteConsult, addNote("consultation")},
	{"POST", "/api/patients/{id}/nursing-notes", auth.NoteNursing, addNote("nursing")},
	{"POST", "/api/patients/{id}/prescriptions", auth.Prescribe, creating(func(s *server, r *request, in store.PrescriptionInput) (int64, error) {
		return s.Store.Prescribe(r.Context(), r.staff.Actor(), r.id(), in)
	})},
	{"POST", "/api/patients/{id}/lab-orders", auth.LabOrder, withBody(func(s *server, r *request, in struct {
		TestIDs []int64 `json:"testIds"`
		Urgent  bool    `json:"urgent"`
	}) error {
		return s.Store.OrderTests(r.Context(), r.staff.Actor(), r.id(), in.TestIDs, in.Urgent)
	})},

	{"GET", "/api/medicines", auth.MedicineView, func(s *server, r *request) (any, error) { return s.Store.Medicines(r.Context()) }},
	{"POST", "/api/medicines", auth.StockManage, creating(func(s *server, r *request, in store.MedicineInput) (int64, error) {
		return s.Store.AddMedicine(r.Context(), r.staff.Actor(), in)
	})},
	{"POST", "/api/medicines/{id}/batches", auth.StockManage, creating(func(s *server, r *request, in store.BatchInput) (int64, error) {
		return s.Store.ReceiveBatch(r.Context(), r.staff.Actor(), r.id(), in)
	})},
	{"GET", "/api/prescriptions", auth.Dispense, func(s *server, r *request) (any, error) { return s.Store.ToDispense(r.Context()) }},
	{"POST", "/api/prescriptions/{id}/dispense", auth.Dispense, act(func(s *server, r *request) error {
		return s.Store.Dispense(r.Context(), r.staff.Actor(), r.id())
	})},
	{"POST", "/api/prescriptions/{id}/stop", auth.Prescribe, act(func(s *server, r *request) error {
		return s.Store.StopPrescription(r.Context(), r.staff.Actor(), r.id())
	})},
	{"GET", "/api/doses", auth.DoseView, func(s *server, r *request) (any, error) { return s.Store.Doses(r.Context()) }},
	{"POST", "/api/doses/{id}", auth.DoseGive, withBody(func(s *server, r *request, in struct {
		Outcome string `json:"outcome"`
		Reason  string `json:"reason"`
	}) error {
		return s.Store.RecordDose(r.Context(), r.staff.Actor(), r.id(), in.Outcome, in.Reason)
	})},

	{"GET", "/api/lab/tests", auth.LabView, func(s *server, r *request) (any, error) { return s.Store.LabTests(r.Context()) }},
	{"GET", "/api/lab/orders", auth.LabView, func(s *server, r *request) (any, error) { return s.Store.LabWork(r.Context()) }},
	{"GET", "/api/lab/unseen", auth.LabOrder, func(s *server, r *request) (any, error) {
		return s.Store.UnseenResults(r.Context(), r.staff.Actor())
	}},
	{"POST", "/api/lab/orders/{id}/collect", auth.LabCollect, act(func(s *server, r *request) error {
		return s.Store.CollectSample(r.Context(), r.staff.Actor(), r.id())
	})},
	{"POST", "/api/lab/orders/{id}/result", auth.LabResult, withBody(func(s *server, r *request, in struct {
		Value   *float64 `json:"value"`
		Comment string   `json:"comment"`
	}) error {
		return s.Store.EnterResult(r.Context(), r.staff.Actor(), r.id(), in.Value, in.Comment)
	})},
	{"POST", "/api/lab/orders/{id}/cancel", auth.LabOrder, act(func(s *server, r *request) error {
		return s.Store.CancelTest(r.Context(), r.staff.Actor(), r.id())
	})},
	{"POST", "/api/lab/orders/{id}/seen", auth.LabOrder, act(func(s *server, r *request) error {
		return s.Store.ReviewResult(r.Context(), r.staff.Actor(), r.id())
	})},
}
