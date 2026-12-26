package store

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"hms/internal/queue"
)

const maxReportDays = 92

type DayCount struct {
	Day         string `json:"day"`
	Outpatients int    `json:"outpatients"`
	Emergency   int    `json:"emergency"`
	Admissions  int    `json:"admissions"`
	Operations  int    `json:"operations"`
	Billed      int64  `json:"billed"`
}

type Share struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

// Report describes a period without naming any patient.
type Report struct {
	Days              []DayCount `json:"days"`
	Discharges        int        `json:"discharges"`
	AverageStay       int64      `json:"averageStay"` // milliseconds
	NoShows           int        `json:"noShows"`
	EmergencyWait     int64      `json:"emergencyWait"`     // median from arrival to treated or admitted, milliseconds
	EmergencyOnTarget int        `json:"emergencyOnTarget"` // of EmergencySeen
	EmergencySeen     int        `json:"emergencySeen"`
	Cancelled         int        `json:"cancelled"`     // operations
	LabTurnaround     int64      `json:"labTurnaround"` // median, milliseconds
	Collected         int64      `json:"collected"`
	Outstanding       int64      `json:"outstanding"` // all unpaid invoices, whenever issued
	Occupancy         []Share    `json:"occupancy"`   // percent of bed time in use, by ward
	Income            []Share    `json:"income"`      // cents invoiced, by category
}

func median(v []int64) int64 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	return (v[(len(v)-1)/2] + v[len(v)/2]) / 2
}

// Report covers the days from and to, both included.
func (s *Store) Report(ctx context.Context, from, to string) (Report, error) {
	r := Report{Days: []DayCount{}, Occupancy: []Share{}, Income: []Share{}}
	start, err := s.dayStart(from)
	if err != nil {
		return r, err
	}
	last, err := s.dayStart(to)
	if err != nil {
		return r, err
	}
	if last.Before(start) || last.After(start.AddDate(0, 0, maxReportDays-1)) {
		return r, fail(Invalid, "Choose a period of up to %d days", maxReportDays)
	}
	index := map[string]int{}
	for d := start; !d.After(last); d = d.AddDate(0, 0, 1) {
		index[d.Format(time.DateOnly)] = len(r.Days)
		r.Days = append(r.Days, DayCount{Day: d.Format(time.DateOnly)})
	}
	a, b := ms(start), ms(last.AddDate(0, 0, 1))
	day := func(at int64) *DayCount {
		return &r.Days[index[time.UnixMilli(at).In(start.Location()).Format(time.DateOnly)]]
	}

	type row struct {
		at, end, n int64
		state      string
	}
	each := func(fn func(row), query string) error {
		rows, err := list(ctx, s.db, func(q *sql.Rows, v *row) error { return q.Scan(&v.at, &v.end, &v.n, &v.state) }, query, a, b)
		for _, v := range rows {
			fn(v)
		}
		return err
	}
	var stay, waits, lab []int64
	for _, part := range []struct {
		fn    func(row)
		query string
	}{
		{func(v row) {
			if v.state == "no_show" {
				r.NoShows++
			} else {
				day(v.at).Outpatients++
			}
		}, `SELECT issued_at,0,0,state FROM tokens WHERE issued_at>=? AND issued_at<?`},
		{func(v row) {
			day(v.at).Emergency++
			target, triaged := queue.TargetWait(int(v.n))
			if v.state != "admitted" && v.state != "treated" || !triaged {
				return
			}
			waits = append(waits, v.end-v.at)
			r.EmergencySeen++
			if v.end-v.at <= max(target, time.Minute).Milliseconds() {
				r.EmergencyOnTarget++
			}
		}, `SELECT arrived_at,COALESCE(closed_at,0),COALESCE(level,0),state FROM emergency WHERE arrived_at>=? AND arrived_at<?`},
		{func(v row) { day(v.at).Admissions++ }, `SELECT admitted_at,0,0,'' FROM admissions WHERE admitted_at>=? AND admitted_at<?`},
		{func(v row) { r.Discharges++; stay = append(stay, v.n) }, `SELECT discharged_at,0,discharged_at-admitted_at,'' FROM admissions WHERE discharged_at>=? AND discharged_at<?`},
		{func(v row) {
			if v.state == "cancelled" {
				r.Cancelled++
			} else if v.state != "scheduled" {
				day(v.at).Operations++
			}
		}, `SELECT starts_at,0,0,state FROM operations WHERE starts_at>=? AND starts_at<?`},
		{func(v row) { lab = append(lab, v.n) }, `SELECT resulted_at,0,resulted_at-ordered_at,'' FROM lab_orders WHERE resulted_at>=? AND resulted_at<?`},
		{func(v row) { day(v.at).Billed += v.n }, `SELECT issued_at,0,total,'' FROM invoices WHERE issued_at>=? AND issued_at<?`},
		{func(v row) { r.Collected += v.n }, `SELECT paid_at,0,amount,'' FROM payments WHERE paid_at>=? AND paid_at<?`},
	} {
		if err := each(part.fn, part.query); err != nil {
			return r, err
		}
	}
	for _, v := range stay {
		r.AverageStay += v / int64(len(stay))
	}
	r.EmergencyWait, r.LabTurnaround = median(waits), median(lab)
	if err := s.db.QueryRowContext(ctx, `SELECT (SELECT COALESCE(SUM(total),0) FROM invoices)-(SELECT COALESCE(SUM(amount),0) FROM payments)`).Scan(&r.Outstanding); err != nil {
		return r, err
	}
	share := func(q *sql.Rows, v *Share) error { return q.Scan(&v.Name, &v.Value) }
	if r.Income, err = list(ctx, s.db, share, `SELECT c.category,SUM(c.quantity*c.unit_price) AS amount FROM charges c JOIN invoices i ON i.id=c.invoice_id
		WHERE i.issued_at>=? AND i.issued_at<? GROUP BY c.category ORDER BY amount DESC`, a, b); err != nil {
		return r, err
	}
	// Only the part of the period that has already happened counts.
	until := min(b, ms(s.now()))
	if until <= a {
		return r, nil
	}
	r.Occupancy, err = list(ctx, s.db, share, `SELECT w.name, COALESCE(100.0*(SELECT SUM(MIN(COALESCE(discharged_at,?2),?2)-MAX(admitted_at,?1)) FROM admissions
			WHERE ward_id=w.id AND admitted_at<?2 AND COALESCE(discharged_at,?2)>?1)
			/ NULLIF((SELECT COUNT(*) FROM beds WHERE ward_id=w.id AND state<>'out_of_service')*(?2-?1),0),0)
		FROM wards w ORDER BY w.id`, a, until)
	return r, err
}
