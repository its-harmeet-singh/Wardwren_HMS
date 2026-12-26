package api

import (
	"hms/internal/auth"
	"hms/internal/store"
)

var operationsRoutes = []route{
	{"GET", "/api/theatres", auth.TheatreView, func(s *server, r *request) (any, error) { return s.Store.Theatres(r.Context()) }},
	{"GET", "/api/procedures", auth.TheatreView, func(s *server, r *request) (any, error) { return s.Store.Procedures(r.Context()) }},
	{"GET", "/api/operations", auth.TheatreView, func(s *server, r *request) (any, error) {
		return s.Store.Operations(r.Context(), r.FormValue("day"))
	}},
	{"POST", "/api/operations", auth.TheatreSchedule, creating(func(s *server, r *request, in store.OperationInput) (int64, error) {
		return s.Store.ScheduleOperation(r.Context(), r.staff.Actor(), in)
	})},
	{"POST", "/api/operations/{id}/start", auth.TheatreRun, withBody(func(s *server, r *request, in store.Checklist) error {
		return s.Store.StartOperation(r.Context(), r.staff.Actor(), r.id(), in)
	})},
	{"POST", "/api/operations/{id}/finish", auth.TheatreRun, act(func(s *server, r *request) error {
		return s.Store.FinishOperation(r.Context(), r.staff.Actor(), r.id())
	})},
	{"POST", "/api/operations/{id}/recovered", auth.TheatreRun, act(func(s *server, r *request) error {
		return s.Store.LeaveRecovery(r.Context(), r.staff.Actor(), r.id())
	})},
	{"POST", "/api/operations/{id}/cancel", auth.TheatreSchedule, withBody(func(s *server, r *request, in reason) error {
		return s.Store.CancelOperation(r.Context(), r.staff.Actor(), r.id(), in.Reason)
	})},
	{"GET", "/api/admissions/{id}/summary", auth.ChartView, func(s *server, r *request) (any, error) {
		v, err := s.Store.DischargeSummary(r.Context(), r.id())
		if err != nil {
			return nil, err
		}
		return v, s.Store.LogPatientView(r.Context(), r.staff.Actor(), v.PatientID)
	}},

	{"GET", "/api/patients/{id}/insurance", auth.InsuranceEdit, func(s *server, r *request) (any, error) {
		return s.Store.Insurance(r.Context(), r.id())
	}},
	{"PUT", "/api/patients/{id}/insurance", auth.InsuranceEdit, withBody(func(s *server, r *request, in store.Insurance) error {
		return s.Store.SetInsurance(r.Context(), r.staff.Actor(), r.id(), in)
	})},
	{"GET", "/api/billing/accounts", auth.BillingManage, func(s *server, r *request) (any, error) { return s.Store.Accounts(r.Context()) }},
	{"GET", "/api/billing/accounts/{id}", auth.BillingManage, func(s *server, r *request) (any, error) {
		return s.Store.OpenCharges(r.Context(), r.id())
	}},
	{"POST", "/api/billing/accounts/{id}/invoice", auth.BillingManage, creating(func(s *server, r *request, _ nothing) (int64, error) {
		return s.Store.IssueInvoice(r.Context(), r.staff.Actor(), r.id())
	})},
	{"POST", "/api/billing/charges/{id}/remove", auth.BillingManage, withBody(func(s *server, r *request, in reason) error {
		return s.Store.VoidCharge(r.Context(), r.staff.Actor(), r.id(), in.Reason)
	})},
	{"GET", "/api/billing/invoices", auth.BillingManage, func(s *server, r *request) (any, error) { return s.Store.Invoices(r.Context()) }},
	{"GET", "/api/billing/invoices/{id}", auth.BillingManage, func(s *server, r *request) (any, error) {
		return s.Store.InvoiceDetail(r.Context(), r.id())
	}},
	{"POST", "/api/billing/invoices/{id}/payments", auth.BillingManage, withBody(func(s *server, r *request, in struct {
		Amount int64  `json:"amount"`
		Method string `json:"method"`
	}) error {
		return s.Store.TakePayment(r.Context(), r.staff.Actor(), r.id(), in.Amount, in.Method)
	})},
	{"POST", "/api/billing/invoices/{id}/claim", auth.BillingManage, act(func(s *server, r *request) error {
		return s.Store.SubmitClaim(r.Context(), r.staff.Actor(), r.id())
	})},
	{"POST", "/api/billing/claims/{id}", auth.BillingManage, withBody(func(s *server, r *request, in struct {
		State    string `json:"state"`
		Approved int64  `json:"approved"`
		Reason   string `json:"reason"`
	}) error {
		return s.Store.MoveClaim(r.Context(), r.staff.Actor(), r.id(), in.State, in.Approved, in.Reason)
	})},
	{"GET", "/api/prices", auth.PriceManage, func(s *server, r *request) (any, error) { return s.Store.Prices(r.Context()) }},
	{"PUT", "/api/prices", auth.PriceManage, withBody(func(s *server, r *request, in store.Price) error {
		return s.Store.SetPrice(r.Context(), r.staff.Actor(), in)
	})},

	{"GET", "/api/me/shifts", "", func(s *server, r *request) (any, error) { return s.Store.MyShifts(r.Context(), r.staff.ID) }},
	{"GET", "/api/shifts", auth.ShiftManage, func(s *server, r *request) (any, error) {
		return s.Store.Roster(r.Context(), r.FormValue("from"))
	}},
	{"PUT", "/api/shifts", auth.ShiftManage, withBody(func(s *server, r *request, in store.Shift) error {
		return s.Store.SetShift(r.Context(), r.staff.Actor(), in)
	})},
	{"GET", "/api/reports", auth.ReportView, func(s *server, r *request) (any, error) {
		return s.Store.Report(r.Context(), r.FormValue("from"), r.FormValue("to"))
	}},
}

type reason struct {
	Reason string `json:"reason"`
}
