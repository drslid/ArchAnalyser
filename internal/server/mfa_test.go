package server

import (
	"testing"
	"time"

	"archanalyser/internal/totp"
)

// mfaAdmin creates the first administrator with two-step verification and returns the TOTP secret.
func mfaAdmin(t *testing.T, srv *Server, base string) string {
	t.Helper()
	token, err := srv.SetupCode()
	if err != nil {
		t.Fatal(err)
	}
	c := newClient(t, base)
	if code := c.do("POST", "/api/setup", map[string]string{"token": token, "email": "admin@example.com", "password": "correct horse battery"}, nil); code != 200 {
		t.Fatalf("setup: %d", code)
	}
	c.refreshCSRF()
	var enroll struct{ Secret string }
	c.do("POST", "/api/auth/mfa/enroll", nil, &enroll)
	otp, _ := totp.Code(enroll.Secret, time.Now())
	if code := c.do("POST", "/api/auth/mfa/confirm", map[string]string{"code": otp}, nil); code != 200 {
		t.Fatalf("mfa: %d", code)
	}
	return enroll.Secret
}

// pendingLogin signs in with the password only and returns the client waiting for its second factor.
func pendingLogin(t *testing.T, base string) *client {
	t.Helper()
	c := newClient(t, base)
	var st struct{ Stage string }
	if code := c.do("POST", "/api/auth/login", map[string]string{"email": "admin@example.com", "password": "correct horse battery"}, &st); code != 200 || st.Stage != "mfa" {
		t.Fatalf("login: %d %q", code, st.Stage)
	}
	c.refreshCSRF()
	return c
}

func TestMFAWrongCodesLockTheAccount(t *testing.T) {
	srv, ts := setup(t)
	mfaAdmin(t, srv, ts.URL)

	// signing in again gives no new guesses: failures count against the account, not the session
	for i := 0; i < 5; i++ {
		c := pendingLogin(t, ts.URL)
		if code := c.do("POST", "/api/auth/mfa", map[string]string{"code": "000000"}, nil); code != 401 {
			t.Fatalf("wrong code %d: %d", i, code)
		}
	}
	var e struct{ Code string }
	c := newClient(t, ts.URL)
	if code := c.do("POST", "/api/auth/login", map[string]string{"email": "admin@example.com", "password": "correct horse battery"}, &e); code != 401 || e.Code != "locked" {
		t.Fatalf("account not locked after 5 wrong codes: %d %q", code, e.Code)
	}
}

func TestMFACodeCannotBeReplayed(t *testing.T) {
	srv, ts := setup(t)
	secret := mfaAdmin(t, srv, ts.URL)

	// the code of the next period is accepted once; the same code, even in a new session, is refused
	otp, _ := totp.Code(secret, time.Now().Add(30*time.Second))
	first := pendingLogin(t, ts.URL)
	if code := first.do("POST", "/api/auth/mfa", map[string]string{"code": otp}, nil); code != 200 {
		t.Fatalf("first use refused: %d", code)
	}
	second := pendingLogin(t, ts.URL)
	if code := second.do("POST", "/api/auth/mfa", map[string]string{"code": otp}, nil); code != 401 {
		t.Fatalf("replayed code accepted: %d", code)
	}
}
