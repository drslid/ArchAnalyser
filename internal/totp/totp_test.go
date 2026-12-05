package totp

import (
	"testing"
	"time"
)

// RFC 6238 test vector (SHA-1): secret "12345678901234567890", T=59 -> 94287082 (8 digits) -> 287082.
func TestRFCVector(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	got, err := code(secret, 59/30)
	if err != nil {
		t.Fatal(err)
	}
	if got != "287082" {
		t.Fatalf("got %s", got)
	}
	if !Verify(secret, "287 082", time.Unix(59, 0)) {
		t.Fatal("verify failed")
	}
	if Verify(secret, "287082", time.Unix(59+120, 0)) {
		t.Fatal("old code accepted")
	}
}
