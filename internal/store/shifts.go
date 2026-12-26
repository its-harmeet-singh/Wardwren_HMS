package store

import (
	"context"
	"database/sql"
	"time"

	"hms/internal/auth"
	"hms/internal/roster"
)

type Shift struct {
	StaffID int64         `json:"staffId"`
	Day     string        `json:"day"`
	Period  roster.Period `json:"period"`
}

type RosterRow struct {
	ID   int64     `json:"id"`
	Name string    `json:"name"`
	Role auth.Role `json:"role"`
}

type Roster struct {
	Staff  []RosterRow `json:"staff"`
	Shifts []Shift     `json:"shifts"`
}

// Roster shows seven days of shifts for all active staff.
func (s *Store) Roster(ctx context.Context, from string) (Roster, error) {
	var out Roster
	start, err := s.dayStart(from)
	if err != nil {
		return out, err
	}
	if out.Staff, err = list(ctx, s.db, func(r *sql.Rows, v *RosterRow) error { return r.Scan(&v.ID, &v.Name, &v.Role) },
		`SELECT id,name,role FROM staff WHERE active=1 ORDER BY CASE role WHEN 'doctor' THEN 0 WHEN 'nurse' THEN 1 ELSE 2 END,role,name`); err != nil {
		return out, err
	}
	out.Shifts, err = s.shifts(ctx, `day>=? AND day<?`, start.Format(time.DateOnly), start.AddDate(0, 0, 7).Format(time.DateOnly))
	return out, err
}

func (s *Store) shifts(ctx context.Context, where string, args ...any) ([]Shift, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Shift) error { return r.Scan(&v.StaffID, &v.Day, &v.Period) },
		`SELECT staff_id,day,period FROM shifts WHERE `+where+` ORDER BY day`, args...)
}

// MyShifts lists a person's shifts for the next four weeks.
func (s *Store) MyShifts(ctx context.Context, staffID int64) ([]Shift, error) {
	return s.shifts(ctx, `staff_id=? AND day>=? AND day<?`, staffID, s.today(), s.now().AddDate(0, 0, 28).Format(time.DateOnly))
}

// SetShift plans one person's day. An empty period gives them the day off.
func (s *Store) SetShift(ctx context.Context, by Actor, in Shift) error {
	day, err := time.Parse(time.DateOnly, in.Day)
	if err != nil || in.Period != "" && !roster.Valid(in.Period) {
		return fail(Invalid, "Choose a day and a shift")
	}
	if in.Day < s.today() {
		return fail(Invalid, "Past shifts cannot be changed")
	}
	return s.write(ctx, by, func(c *change) error {
		var name string
		if err := c.get(fail(NotFound, "Staff member not found"), []any{&name}, `SELECT name FROM staff WHERE id=? AND active=1`, in.StaffID); err != nil {
			return err
		}
		if err := c.exec(`DELETE FROM shifts WHERE staff_id=? AND day=?`, in.StaffID, in.Day); err != nil {
			return err
		}
		if in.Period != "" {
			before, after := day.AddDate(0, 0, -1).Format(time.DateOnly), day.AddDate(0, 0, 1).Format(time.DateOnly)
			near, err := list(ctx, c, func(r *sql.Rows, v *Shift) error { return r.Scan(&v.Day, &v.Period) },
				`SELECT day,period FROM shifts WHERE staff_id=? AND day IN (?,?)`, in.StaffID, before, after)
			if err != nil {
				return err
			}
			for _, n := range near {
				if n.Day == before && !roster.Rested(n.Period, in.Period) || n.Day == after && !roster.Rested(in.Period, n.Period) {
					return fail(Conflict, "%s needs %d hours of rest: this is too close to the %s shift on %s", name, roster.MinRest, n.Period, n.Day)
				}
			}
			if err := c.exec(`INSERT INTO shifts(staff_id,day,period) VALUES(?,?,?)`, in.StaffID, in.Day, in.Period); err != nil {
				return err
			}
		}
		c.touch(TopicShifts)
		return c.audit("shift.set", "staff", in.StaffID, in.Day+" "+string(in.Period))
	})
}
