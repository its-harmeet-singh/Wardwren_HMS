// Package api serves the JSON API, the live connection and the web app.
package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"hms/internal/auth"
	"hms/internal/live"
	"hms/internal/store"
)

const cookieName = "hms_session"

// DemoLogin is shown on the sign-in page in demo mode only.
type DemoLogin struct {
	Username string    `json:"username"`
	Password string    `json:"password"`
	Role     auth.Role `json:"role"`
}

type Config struct {
	Store         *store.Store
	Hub           *live.Hub
	Web           fs.FS // built React app
	Demo          []DemoLogin
	SecureCookies bool
	Now           func() time.Time
}

type server struct {
	Config
	attempts *auth.Limiter
}

// request is a signed-in, permitted request.
type request struct {
	*http.Request
	staff store.Staff
}

func (r *request) id() int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

func (r *request) decode(v any) error {
	d := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return &store.Error{Kind: store.Invalid, Msg: "The request could not be understood"}
	}
	return nil
}

// route needs exactly one permission; "" means any signed-in member of staff.
type route struct {
	method, path string
	need         auth.Permission
	handle       func(*server, *request) (any, error)
}

func New(cfg Config) http.Handler {
	s := &server{Config: cfg, attempts: auth.NewLimiter(5, 5*time.Minute, cfg.Now)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("GET /api/demo", func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusOK, append([]DemoLogin{}, s.Demo...))
	})
	mux.HandleFunc("GET /api/display", func(w http.ResponseWriter, r *http.Request) {
		rows, err := s.Store.Display(r.Context())
		respond(w, r, rows, err)
	})
	mux.HandleFunc("GET /api/display/events", s.displayEvents)
	mux.HandleFunc("GET /api/events", s.staffEvents)
	for _, rt := range routes {
		mux.HandleFunc(rt.method+" "+rt.path, s.guard(rt))
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { replyError(w, http.StatusNotFound, "Not found") })
	mux.HandleFunc("/", s.app)

	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		replyError(w, http.StatusForbidden, "Cross-site request refused")
	}))
	return secureHeaders(csrf.Handler(mux))
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// signedIn returns the member of staff behind a request, or replies with 401.
func (s *server) signedIn(w http.ResponseWriter, r *http.Request) (store.Staff, string, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		replyError(w, http.StatusUnauthorized, "Please sign in")
		return store.Staff{}, "", false
	}
	staff, err := s.Store.SessionStaff(r.Context(), c.Value)
	var known *store.Error
	switch {
	case errors.As(err, &known):
		replyError(w, http.StatusUnauthorized, "Please sign in")
		return staff, "", false
	case err != nil:
		respond(w, r, nil, err)
		return staff, "", false
	}
	return staff, c.Value, true
}

func (s *server) guard(rt route) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		staff, _, ok := s.signedIn(w, r)
		if !ok {
			return
		}
		if rt.need != "" && !auth.Can(staff.Role, rt.need) {
			replyError(w, http.StatusForbidden, "Your role does not allow this")
			return
		}
		if staff.MustChange && rt.need != "" {
			replyError(w, http.StatusForbidden, "Change your password first")
			return
		}
		body, err := rt.handle(s, &request{r, staff})
		if err == nil && rt.path == "/api/logout" {
			s.setCookie(w, "", -1)
		}
		respond(w, r, body, err)
	}
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := (&request{Request: r}).decode(&in); err != nil {
		respond(w, r, nil, err)
		return
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	key := strings.ToLower(strings.TrimSpace(in.Username)) + "|" + host
	if len(key) > 200 || len(in.Password) > auth.MaxPasswordLength {
		replyError(w, http.StatusUnauthorized, "Wrong username or password")
		return
	}
	if !s.attempts.Allow(key) {
		replyError(w, http.StatusTooManyRequests, "Too many attempts. Try again in a few minutes.")
		return
	}
	staff, err := s.Store.Authenticate(r.Context(), strings.TrimSpace(in.Username), in.Password)
	if err != nil {
		var known *store.Error
		if errors.As(err, &known) {
			s.attempts.Fail(key)
			replyError(w, http.StatusUnauthorized, known.Msg)
			return
		}
		respond(w, r, nil, err)
		return
	}
	s.attempts.Reset(key)
	token, err := s.Store.CreateSession(r.Context(), staff.ID)
	if err == nil {
		s.setCookie(w, token, 0)
	}
	respond(w, r, profile(staff), err)
}

func (s *server) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.SecureCookies, SameSite: http.SameSiteStrictMode})
}

// app serves the React build. Unknown paths get index.html so that links into
// the app work after a refresh.
func (s *server) app(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if info, err := fs.Stat(s.Web, name); err == nil && !info.IsDir() {
		if strings.HasPrefix(name, "assets/") { // file names change with their content
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeFileFS(w, r, s.Web, name)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, s.Web, "index.html")
}

func respond(w http.ResponseWriter, r *http.Request, body any, err error) {
	var known *store.Error
	switch {
	case err == nil && body == nil:
		w.WriteHeader(http.StatusNoContent)
	case err == nil:
		reply(w, http.StatusOK, body)
	case errors.As(err, &known):
		status := map[store.Kind]int{store.NotFound: http.StatusNotFound, store.Conflict: http.StatusConflict,
			store.Invalid: http.StatusUnprocessableEntity, store.Forbidden: http.StatusForbidden}[known.Kind]
		reply(w, status, map[string]string{"error": known.Msg, "code": known.Code})
	default:
		if r.Context().Err() == nil { // otherwise the browser simply went away
			slog.Error("request failed", "method", r.Method, "route", r.Pattern, "err", err)
		}
		replyError(w, http.StatusInternalServerError, "Something went wrong. Please try again.")
	}
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Debug("response not delivered", "err", err)
	}
}

func replyError(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}
