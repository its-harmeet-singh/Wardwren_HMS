package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"hms/internal/auth"
)

const sessionLength = 12 * time.Hour

type Staff struct {
	ID         int64     `json:"id"`
	Username   string    `json:"username"`
	Name       string    `json:"name"`
	Role       auth.Role `json:"role"`
	WardID     int64     `json:"wardId"` // 0 covers every ward
	OnDuty     bool      `json:"onDuty"`
	Active     bool      `json:"active"`
	MustChange bool      `json:"mustChangePassword"`
}

func (s Staff) Actor() Actor { return Actor{ID: s.ID, Name: s.Name} }

const staffColumns = `s.id, s.username, s.name, s.role, COALESCE(s.ward_id,0), s.on_duty, s.active, s.must_change`

func (s *Staff) fields() []any {
	return []any{&s.ID, &s.Username, &s.Name, &s.Role, &s.WardID, &s.OnDuty, &s.Active, &s.MustChange}
}

type NewStaff struct {
	Username   string    `json:"username"`
	Name       string    `json:"name"`
	Role       auth.Role `json:"role"`
	WardID     int64     `json:"wardId"`
	Password   string    `json:"password"`
	MustChange bool      `json:"-"`
	OnDuty     bool      `json:"-"`
}

func checkPassword(p string) error {
	if len(p) < auth.MinPasswordLength || len(p) > auth.MaxPasswordLength {
		return fail(Invalid, "Password must be %d to %d characters", auth.MinPasswordLength, auth.MaxPasswordLength)
	}
	return nil
}

func (s *Store) CreateStaff(ctx context.Context, by Actor, n NewStaff) (int64, error) {
	n.Username, n.Name = strings.TrimSpace(n.Username), strings.TrimSpace(n.Name)
	if n.Username == "" || n.Name == "" || len(n.Username) > 50 || len(n.Name) > 200 {
		return 0, fail(Invalid, "Username and name are required")
	}
	if !slices.Contains(auth.Roles, n.Role) {
		return 0, fail(Invalid, "Choose a valid role")
	}
	if err := checkPassword(n.Password); err != nil {
		return 0, err
	}
	hash, err := auth.HashPassword(n.Password)
	if err != nil {
		return 0, err
	}
	var id int64
	err = s.write(ctx, by, func(c *change) error {
		if taken, err := c.exists(`SELECT 1 FROM staff WHERE username=?`, n.Username); err != nil {
			return err
		} else if taken {
			return fail(Conflict, "That username is already in use")
		}
		if err := c.checkWard(n.WardID); err != nil {
			return err
		}
		id, err = c.insert(`INSERT INTO staff(username,name,role,ward_id,password_hash,must_change,on_duty,created_at) VALUES(?,?,?,?,?,?,?,?)`,
			n.Username, n.Name, n.Role, nullID(n.WardID), hash, n.MustChange, n.OnDuty, ms(c.now))
		if err != nil {
			return err
		}
		c.touch(TopicStaff)
		return c.audit("staff.create", "staff", id, n.Username+" as "+string(n.Role))
	})
	return id, err
}

func (c *change) checkWard(id int64) error {
	if id == 0 {
		return nil
	}
	if found, err := c.exists(`SELECT 1 FROM wards WHERE id=?`, id); err != nil {
		return err
	} else if !found {
		return fail(Invalid, "Choose a valid ward")
	}
	return nil
}

type StaffUpdate struct {
	Role     auth.Role `json:"role"`
	WardID   int64     `json:"wardId"`
	Active   bool      `json:"active"`
	Password string    `json:"password"` // empty keeps the current one
}

func (s *Store) UpdateStaff(ctx context.Context, by Actor, id int64, u StaffUpdate) error {
	if !slices.Contains(auth.Roles, u.Role) {
		return fail(Invalid, "Choose a valid role")
	}
	if id == by.ID {
		return fail(Invalid, "You cannot change your own account here")
	}
	var hash string
	if u.Password != "" {
		if err := checkPassword(u.Password); err != nil {
			return err
		}
		var err error
		if hash, err = auth.HashPassword(u.Password); err != nil {
			return err
		}
	}
	return s.write(ctx, by, func(c *change) error {
		if err := c.checkWard(u.WardID); err != nil {
			return err
		}
		err := c.expect(fail(NotFound, "Staff member not found"),
			`UPDATE staff SET role=?, ward_id=?, active=?, on_duty=on_duty AND ? WHERE id=?`, u.Role, nullID(u.WardID), u.Active, u.Active, id)
		if err != nil {
			return err
		}
		detail := "role " + string(u.Role)
		if hash != "" {
			detail += ", password reset"
			if err := c.exec(`UPDATE staff SET password_hash=?, must_change=1 WHERE id=?`, hash, id); err != nil {
				return err
			}
		}
		if !u.Active {
			detail += ", deactivated"
			if err := c.exec(`DELETE FROM shifts WHERE staff_id=? AND day>=?`, id, c.now.Format(time.DateOnly)); err != nil {
				return err
			}
			c.touch(TopicShifts)
		}
		if !u.Active || hash != "" {
			if err := c.exec(`DELETE FROM sessions WHERE staff_id=?`, id); err != nil {
				return err
			}
		}
		c.touch(TopicStaff)
		return c.audit("staff.update", "staff", id, detail)
	})
}

func (s *Store) StaffList(ctx context.Context) ([]Staff, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *Staff) error { return r.Scan(v.fields()...) },
		`SELECT `+staffColumns+` FROM staff s ORDER BY s.active DESC, s.name`)
}

func (s *Store) HasStaff(ctx context.Context) (found bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM staff)`).Scan(&found)
	return found, err
}

func (s *Store) SetDuty(ctx context.Context, by Actor, on bool) error {
	return s.write(ctx, by, func(c *change) error {
		if err := c.exec(`UPDATE staff SET on_duty=? WHERE id=?`, on, by.ID); err != nil {
			return err
		}
		c.touch(TopicStaff, TopicAlerts)
		action := "staff.off_duty"
		if on {
			action = "staff.on_duty"
		}
		return c.audit(action, "staff", by.ID, "")
	})
}

// noSuchUser keeps sign-in timing the same whether or not the username exists.
var noSuchUser, _ = auth.HashPassword("no such user")

func (s *Store) Authenticate(ctx context.Context, username, password string) (Staff, error) {
	var v Staff
	hash := noSuchUser
	err := s.db.QueryRowContext(ctx, `SELECT `+staffColumns+`, s.password_hash FROM staff s WHERE s.username=? AND s.active=1`, username).
		Scan(append(v.fields(), &hash)...)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Staff{}, err
	}
	if !auth.CheckPassword(hash, password) || v.ID == 0 {
		if err := s.write(ctx, Actor{Name: "Unknown"}, func(c *change) error {
			return c.audit("signin.failed", "staff", v.ID, "")
		}); err != nil {
			return Staff{}, err
		}
		return Staff{}, fail(Forbidden, "Wrong username or password")
	}
	return v, nil
}

func (s *Store) CreateSession(ctx context.Context, staffID int64) (token string, err error) {
	token, hash := auth.NewToken()
	err = s.write(ctx, System, func(c *change) error {
		if err := c.exec(`DELETE FROM sessions WHERE expires_at<=?`, ms(c.now)); err != nil {
			return err
		}
		if err := c.get(fail(NotFound, "Staff member not found"), []any{&c.actor.Name}, `SELECT name FROM staff WHERE id=? AND active=1`, staffID); err != nil {
			return err
		}
		c.actor.ID = staffID
		if err := c.exec(`INSERT INTO sessions(token_hash,staff_id,expires_at) VALUES(?,?,?)`, hash, staffID, ms(c.now.Add(sessionLength))); err != nil {
			return err
		}
		return c.audit("signin", "staff", staffID, "")
	})
	return token, err
}

func (s *Store) SessionStaff(ctx context.Context, token string) (Staff, error) {
	var v Staff
	err := s.db.QueryRowContext(ctx, `SELECT `+staffColumns+` FROM sessions x JOIN staff s ON s.id=x.staff_id
		WHERE x.token_hash=? AND x.expires_at>? AND s.active=1`, auth.HashToken(token), ms(s.now())).Scan(v.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return v, fail(Forbidden, "Please sign in")
	}
	return v, err
}

func (s *Store) EndSession(ctx context.Context, by Actor, token string) error {
	return s.write(ctx, by, func(c *change) error {
		if err := c.exec(`DELETE FROM sessions WHERE token_hash=?`, auth.HashToken(token)); err != nil {
			return err
		}
		return c.audit("signout", "staff", by.ID, "")
	})
}

// ChangePassword also signs the user out everywhere except the current session.
func (s *Store) ChangePassword(ctx context.Context, by Actor, token, current, next string) error {
	if err := checkPassword(next); err != nil {
		return err
	}
	if current == next {
		return fail(Invalid, "Choose a different password")
	}
	hash, err := auth.HashPassword(next)
	if err != nil {
		return err
	}
	var old string
	if err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM staff WHERE id=?`, by.ID).Scan(&old); err != nil {
		return err
	}
	if !auth.CheckPassword(old, current) {
		return fail(Invalid, "Current password is wrong")
	}
	return s.write(ctx, by, func(c *change) error {
		if err := c.exec(`UPDATE staff SET password_hash=?, must_change=0 WHERE id=?`, hash, by.ID); err != nil {
			return err
		}
		if err := c.exec(`DELETE FROM sessions WHERE staff_id=? AND token_hash<>?`, by.ID, auth.HashToken(token)); err != nil {
			return err
		}
		return c.audit("staff.password", "staff", by.ID, "")
	})
}

type AuditEntry struct {
	ID       int64  `json:"id"`
	At       int64  `json:"at"`
	Actor    string `json:"actor"`
	Action   string `json:"action"`
	Entity   string `json:"entity"`
	EntityID int64  `json:"entityId"`
	Detail   string `json:"detail"`
}

// Audit returns the newest 100 entries older than before (0 means the latest).
func (s *Store) Audit(ctx context.Context, before int64) ([]AuditEntry, error) {
	return list(ctx, s.db, func(r *sql.Rows, v *AuditEntry) error {
		return r.Scan(&v.ID, &v.At, &v.Actor, &v.Action, &v.Entity, &v.EntityID, &v.Detail)
	}, `SELECT id,at,actor_name,action,entity,COALESCE(entity_id,0),detail FROM audit WHERE ?1=0 OR id<?1 ORDER BY id DESC LIMIT 100`, before)
}
