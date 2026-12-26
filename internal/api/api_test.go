package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"hms/internal/auth"
	"hms/internal/live"
	"hms/internal/store"
)

const password = "password123"

type hospital struct {
	t    *testing.T
	st   *store.Store
	url  string
	ids  map[auth.Role]int64
	ward int64
}

func open(t *testing.T) *hospital {
	hub := live.NewHub()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"), time.Now, hub.Publish)
	if err != nil {
		t.Fatal(err)
	}
	web := fstest.MapFS{"index.html": {Data: []byte("<title>app</title>")}, "assets/a.js": {Data: []byte("1")}}
	srv := httptest.NewServer(New(Config{Store: st, Hub: hub, Web: web, Now: time.Now}))
	t.Cleanup(func() { hub.Close(); srv.Close(); st.Close() })
	h := &hospital{t: t, st: st, url: srv.URL, ids: map[auth.Role]int64{}}
	for _, r := range auth.Roles {
		if h.ids[r], err = st.CreateStaff(context.Background(), store.System, store.NewStaff{Username: string(r), Name: string(r), Role: r, Password: password}); err != nil {
			t.Fatal(err)
		}
	}
	if h.ward, err = st.CreateWard(context.Background(), store.System, "General", "GEN"); err != nil {
		t.Fatal(err)
	}
	if _, err = st.AddBed(context.Background(), store.System, h.ward); err != nil {
		t.Fatal(err)
	}
	return h
}

type session struct {
	h *hospital
	*http.Client
}

func (h *hospital) visitor() *session {
	jar, _ := cookiejar.New(nil)
	return &session{h, &http.Client{Jar: jar, Timeout: 10 * time.Second}}
}

func (h *hospital) as(r auth.Role) *session {
	h.t.Helper()
	s := h.visitor()
	if code, body := s.do("POST", "/api/login", fmt.Sprintf(`{"username":%q,"password":%q}`, r, password)); code != 200 {
		h.t.Fatalf("sign in as %s: %d %s", r, code, body)
	}
	return s
}

func (s *session) do(method, path, body string) (int, string) {
	s.h.t.Helper()
	req, _ := http.NewRequest(method, s.h.url+path, strings.NewReader(body))
	res, err := s.Do(req)
	if err != nil {
		s.h.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// need sends a request that must succeed and returns the "id" in its reply.
func (s *session) need(method, path, body string) int64 {
	s.h.t.Helper()
	code, text := s.do(method, path, body)
	if code >= 300 {
		s.h.t.Fatalf("%s %s: %d %s", method, path, code, text)
	}
	var out struct{ ID int64 }
	_ = json.Unmarshal([]byte(text), &out)
	return out.ID
}

// listen opens the live connection and forwards topics; the channel closes
// when the server ends the connection.
func (s *session) listen(path string) <-chan string {
	s.h.t.Helper()
	res, err := (&http.Client{Jar: s.Jar}).Get(s.h.url + path)
	if err != nil || res.StatusCode != 200 {
		s.h.t.Fatalf("live connection: %v %v", res, err)
	}
	s.h.t.Cleanup(func() { res.Body.Close() })
	lines := bufio.NewScanner(res.Body)
	lines.Scan() // the greeting proves the subscription is in place
	out := make(chan string, 100)
	go func() {
		defer close(out)
		for lines.Scan() {
			if topic, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				out <- topic
			}
		}
	}()
	return out
}

func waitFor(t *testing.T, ch <-chan string, topic string) {
	t.Helper()
	limit := time.After(time.Second)
	for {
		select {
		case got, open := <-ch:
			if !open {
				t.Fatal("connection ended")
			}
			if got == topic {
				return
			}
		case <-limit:
			t.Fatalf("no %q within one second", topic)
		}
	}
}

func TestEveryRouteAgainstEveryRole(t *testing.T) {
	h := open(t)
	nobody := h.visitor()
	sessions := map[auth.Role]*session{}
	for _, r := range auth.Roles {
		sessions[r] = h.as(r)
	}
	for _, rt := range routes {
		path := strings.Replace(rt.path, "{id}", "999999", 1)
		if code, _ := nobody.do(rt.method, path, "{}"); code != 401 {
			t.Errorf("%s %s without signing in: %d", rt.method, rt.path, code)
		}
		if rt.path == "/api/logout" {
			continue
		}
		for role, s := range sessions {
			code, _ := s.do(rt.method, path, "{}")
			if allowed := rt.need == "" || auth.Can(role, rt.need); allowed == (code == 403) || code == 401 || code >= 500 {
				t.Errorf("%s %s as %s: %d, allowed=%v", rt.method, rt.path, role, code, allowed)
			}
		}
	}
	if code, _ := nobody.do("GET", "/api/events", ""); code != 401 {
		t.Errorf("live connection without signing in: %d", code)
	}
}

func TestWholeJourneyReachesAnotherSessionLive(t *testing.T) {
	h := open(t)
	reception, nurse, doctor, admin := h.as(auth.Reception), h.as(auth.Nurse), h.as(auth.Doctor), h.as(auth.Admin)
	live := admin.listen("/api/events")
	p := reception.need("POST", "/api/patients", `{"name":"Asha","sex":"female","dob":"1980-02-03"}`)
	waitFor(t, live, "patients")
	e := reception.need("POST", "/api/emergency", fmt.Sprintf(`{"patientId":%d,"complaint":"chest pain"}`, p))
	waitFor(t, live, "emergency")
	nurse.need("POST", fmt.Sprintf("/api/emergency/%d/triage", e), `{"level":2}`)
	waitFor(t, live, "emergency")
	a := doctor.need("POST", "/api/admissions", fmt.Sprintf(`{"patientId":%d,"wardId":%d,"reason":"observe"}`, p, h.ward))
	nurse.need("POST", fmt.Sprintf("/api/admissions/%d/reserve", a), `{"bedId":1}`)
	nurse.need("POST", fmt.Sprintf("/api/admissions/%d/arrive", a), `{}`)
	waitFor(t, live, "beds")
	nurse.need("POST", "/api/me/duty", `{"onDuty":true}`)

	ill := `{"respRate":26,"spo2":90,"onOxygen":true,"systolic":95,"diastolic":60,"pulse":120,"consciousness":"alert","temperature":38.5}`
	nurse.need("POST", fmt.Sprintf("/api/admissions/%d/vitals", a), ill)
	waitFor(t, live, "alerts")
	var alerts []alertView
	_, text := nurse.do("GET", "/api/alerts", "")
	if json.Unmarshal([]byte(text), &alerts); len(alerts) != 1 || !alerts[0].ForMe {
		t.Fatalf("nurse sees %s", text)
	}
	_, text = doctor.do("GET", "/api/alerts", "")
	if json.Unmarshal([]byte(text), &alerts); alerts[0].ForMe {
		t.Fatal("alert went to doctors straight away")
	}
	nurse.need("POST", fmt.Sprintf("/api/alerts/%d/ack", alerts[0].ID), `{}`)
	doctor.need("POST", fmt.Sprintf("/api/admissions/%d/discharge", a), `{"diagnosis":"x","treatment":"x","instructions":"x"}`)
	if _, text = admin.do("GET", "/api/dashboard", ""); strings.Contains(text, "Asha") {
		t.Fatal("dashboard names a patient")
	}
	if _, text = reception.do("GET", "/api/beds", ""); strings.Contains(text, "Asha") {
		t.Fatal("reception sees who is in a bed")
	}
}

func TestMissingVitalIsRejected(t *testing.T) {
	h := open(t)
	code, _ := h.as(auth.Nurse).do("POST", "/api/admissions/1/vitals", `{"spo2":98,"systolic":120,"diastolic":80,"pulse":70,"consciousness":"alert","temperature":37}`)
	if code != 422 {
		t.Fatalf("got %d", code)
	}
}

func TestDeactivationEndsTheLiveConnection(t *testing.T) {
	h := open(t)
	nurse := h.as(auth.Nurse)
	live := nurse.listen("/api/events")
	h.as(auth.Admin).need("PUT", fmt.Sprintf("/api/staff/%d", h.ids[auth.Nurse]), `{"role":"nurse","wardId":0,"active":false,"password":""}`)
	limit := time.After(2 * time.Second)
	for open := true; open; {
		select {
		case _, open = <-live:
		case <-limit:
			t.Fatal("still connected")
		}
	}
	if code, _ := nurse.do("GET", "/api/beds", ""); code != 401 {
		t.Fatalf("still signed in: %d", code)
	}
}

func TestWaitingRoomScreenHasNoNames(t *testing.T) {
	h := open(t)
	rec, screen := h.as(auth.Reception), h.visitor()
	live := screen.listen("/api/display/events")
	p := rec.need("POST", "/api/patients", `{"name":"Asha","sex":"female"}`)
	rec.need("POST", "/api/tokens", fmt.Sprintf(`{"patientId":%d,"departmentId":1}`, p))
	if got := <-live; got != "queue" {
		t.Fatalf("public screen was told about %q", got)
	}
	h.as(auth.Doctor).need("POST", "/api/tokens/next", `{"departmentId":1}`)
	if _, text := screen.do("GET", "/api/display", ""); !strings.Contains(text, "G-001") || strings.Contains(text, "Asha") {
		t.Fatal(text)
	}
}

func TestSignInLimitAndForcedPasswordChange(t *testing.T) {
	h := open(t)
	admin := h.as(auth.Admin)
	admin.need("POST", "/api/staff", `{"username":"new","name":"New","role":"nurse","wardId":0,"password":"temporary123"}`)
	s := h.visitor()
	s.need("POST", "/api/login", `{"username":"new","password":"temporary123"}`)
	if code, _ := s.do("GET", "/api/beds", ""); code != 403 {
		t.Fatalf("temporary password gives access: %d", code)
	}
	s.need("POST", "/api/me/password", `{"current":"temporary123","next":"my own password"}`)
	s.need("GET", "/api/beds", "")

	for range 5 {
		h.visitor().do("POST", "/api/login", `{"username":"doctor","password":"wrong"}`)
	}
	if code, _ := h.visitor().do("POST", "/api/login", `{"username":"doctor","password":"`+password+`"}`); code != 429 {
		t.Fatalf("not limited: %d", code)
	}
}

func TestCrossSiteRequestIsRefused(t *testing.T) {
	h := open(t)
	req, _ := http.NewRequest("POST", h.url+"/api/me/duty", strings.NewReader(`{"onDuty":true}`))
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := h.as(auth.Nurse).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("got %d", res.StatusCode)
	}
}

func TestAppLinksSurviveRefresh(t *testing.T) {
	h := open(t)
	if code, text := h.visitor().do("GET", "/patients/3", ""); code != 200 || !strings.Contains(text, "app") {
		t.Fatalf("%d %s", code, text)
	}
	if code, _ := h.visitor().do("GET", "/api/nope", ""); code != 404 {
		t.Fatalf("unknown API path: %d", code)
	}
}
