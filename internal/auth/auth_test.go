package auth

import (
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "correct horse") || CheckPassword(h, "wrong") || CheckPassword("garbage", "x") {
		t.Fatal("password check is wrong")
	}
	if h2, _ := HashPassword("correct horse"); h2 == h {
		t.Fatal("hash is not salted")
	}
}

func TestLimiter(t *testing.T) {
	now := time.Unix(0, 0)
	l := NewLimiter(3, time.Minute, func() time.Time { return now })
	for range 3 {
		if !l.Allow("a") {
			t.Fatal("blocked too early")
		}
		l.Fail("a")
	}
	if l.Allow("a") || !l.Allow("b") {
		t.Fatal("limit applied wrongly")
	}
	now = now.Add(time.Minute)
	if !l.Allow("a") {
		t.Fatal("still blocked after the window")
	}
}

func TestAdminHasNoClinicalAccess(t *testing.T) {
	for _, p := range []Permission{PatientRead, PatientWrite, Triage, BedAssign, AdmissionRequest, VitalsView, VitalsRecord, AlertAck} {
		if Can(Admin, p) {
			t.Errorf("admin can %s", p)
		}
	}
	if Can("nobody", BedView) || !Can(Admin, AuditView) {
		t.Error("role table is wrong")
	}
}
