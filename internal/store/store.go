// Package store runs the hospital's operations against SQLite. Every change
// happens in one transaction that also writes its audit entry; the topics it
// touched are announced only after it commits.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Topics announced to browsers.
const (
	TopicPatients  = "patients"
	TopicQueue     = "queue"
	TopicEmergency = "emergency"
	TopicBeds      = "beds"
	TopicVitals    = "vitals"
	TopicAlerts    = "alerts"
	TopicStaff     = "staff"
	TopicVisits    = "appointments"
	TopicChart     = "chart"
	TopicPharmacy  = "pharmacy"
	TopicDoses     = "doses"
	TopicLab       = "lab"
	TopicTheatre   = "theatre"
	TopicBilling   = "billing"
	TopicShifts    = "shifts"
)

type Kind int

const (
	NotFound Kind = iota + 1
	Conflict
	Invalid
	Forbidden
)

// Error is a failure that is safe to show to the user.
type Error struct {
	Kind Kind
	Msg  string
	Code string // set when the interface can offer a way forward
}

func (e *Error) Error() string { return e.Msg }

func fail(k Kind, format string, args ...any) error {
	return &Error{Kind: k, Msg: fmt.Sprintf(format, args...)}
}

// Actor is whoever makes a change. ID 0 means the system itself.
type Actor struct {
	ID   int64
	Name string
}

var System = Actor{Name: "System"}

type Store struct {
	db       *sql.DB
	now      func() time.Time
	announce func(topic string)
	levels   map[int64]int // last escalation level seen per alert; used only by Tick
}

// Open opens or creates the database and applies any new migrations.
// announce may be nil.
func Open(path string, now func() time.Time, announce func(topic string)) (*Store, error) {
	db, err := openDB(path)
	if err != nil {
		return nil, err
	}
	if announce == nil {
		announce = func(string) {}
	}
	ctx := context.Background()
	s := &Store{db: db, now: now, announce: announce, levels: map[int64]int{}}
	if err := s.migrate(ctx, migrationCount); err != nil {
		db.Close()
		return nil, fmt.Errorf("open database: %w", err)
	}
	return s, nil
}

func openDB(path string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	q := url.Values{"_txlock": {"immediate"}, "_pragma": {"busy_timeout(10000)", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(NORMAL)"}}
	return sql.Open("sqlite", "file:"+(&url.URL{Path: filepath.ToSlash(abs)}).EscapedPath()+"?"+q.Encode())
}

func (s *Store) Close() error { return s.db.Close() }

const migrationCount = 3

// migrate brings the database up to the given version. Foreign keys are off
// while tables are rebuilt, and everything is checked before it is kept.
func (s *Store) migrate(ctx context.Context, target int) error {
	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}
	defer conn.ExecContext(ctx, `PRAGMA foreign_keys = ON`)
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var done int
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&done); err != nil {
		return err
	}
	if done >= target {
		return nil
	}
	for i := done; i < target; i++ {
		script, err := migrations.ReadFile(files[i])
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(script)); err != nil {
			return fmt.Errorf("%s: %w", files[i], err)
		}
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, target)); err != nil {
		return err
	}
	broken, err := list(ctx, tx, func(r *sql.Rows, table *string) error {
		var row, parent, key any
		return r.Scan(table, &row, &parent, &key)
	}, `PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	if len(broken) > 0 {
		return fmt.Errorf("upgrade would leave broken links in %v", broken)
	}
	return tx.Commit()
}

// change is one transaction in progress.
type change struct {
	*sql.Tx
	ctx    context.Context
	actor  Actor
	now    time.Time
	topics map[string]bool
}

func (s *Store) write(ctx context.Context, actor Actor, fn func(*change) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	c := &change{Tx: tx, ctx: ctx, actor: actor, now: s.now(), topics: map[string]bool{}}
	if err := fn(c); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for t := range c.topics {
		s.announce(t)
	}
	return nil
}

func (c *change) touch(topics ...string) {
	for _, t := range topics {
		c.topics[t] = true
	}
}

// audit records who did what. detail must not contain clinical details.
func (c *change) audit(action, entity string, id int64, detail string) error {
	_, err := c.ExecContext(c.ctx, `INSERT INTO audit(at,actor_id,actor_name,action,entity,entity_id,detail) VALUES(?,?,?,?,?,?,?)`,
		ms(c.now), nullID(c.actor.ID), c.actor.Name, action, entity, nullID(id), detail)
	return err
}

func (c *change) insert(query string, args ...any) (int64, error) {
	var id int64
	err := c.QueryRowContext(c.ctx, query+` RETURNING id`, args...).Scan(&id)
	return id, err
}

func (c *change) exec(query string, args ...any) error {
	_, err := c.ExecContext(c.ctx, query, args...)
	return err
}

// expect runs an update that must change exactly one row, or fails with otherwise.
func (c *change) expect(otherwise error, query string, args ...any) error {
	res, err := c.ExecContext(c.ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 1 {
		return err
	}
	return otherwise
}

// get reads one row, or fails with missing if there is none.
func (c *change) get(missing error, dest []any, query string, args ...any) error {
	err := c.QueryRowContext(c.ctx, query, args...).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return missing
	}
	return err
}

func (c *change) exists(query string, args ...any) (bool, error) {
	var found bool
	err := c.QueryRowContext(c.ctx, `SELECT EXISTS(`+query+`)`, args...).Scan(&found)
	return found, err
}

type querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func list[T any](ctx context.Context, q querier, scan func(*sql.Rows, *T) error, query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{} // never nil, so it becomes [] rather than null in JSON
	for rows.Next() {
		var v T
		if err := scan(rows, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func ms(t time.Time) int64 { return t.UnixMilli() }

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}
