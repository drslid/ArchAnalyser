// Package totp implements time-based one-time passwords (RFC 6238, SHA-1, 6 digits, 30 s).
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// NewSecret returns a random base32 secret.
func NewSecret() string {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
}

// URL is the otpauth:// URI shown as a QR code to authenticator apps.
func URL(issuer, account, secret string) string {
	v := url.Values{}
	v.Set("secret", secret)
	v.Set("issuer", issuer)
	v.Set("digits", "6")
	v.Set("period", "30")
	return fmt.Sprintf("otpauth://totp/%s:%s?%s", url.PathEscape(issuer), url.PathEscape(account), v.Encode())
}

func code(secret string, counter uint64) (string, error) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimRight(secret, "=")))
	if err != nil {
		return "", err
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := (binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff) % 1000000
	return fmt.Sprintf("%06d", v), nil
}

// Code returns the code of a secret at a given time.
func Code(secret string, t time.Time) (string, error) { return code(secret, uint64(t.Unix()/30)) }

// Verify accepts the code of the current period and of the adjacent ones (clock drift).
func Verify(secret, input string, now time.Time) bool {
	_, ok := VerifyStep(secret, input, now)
	return ok
}

// VerifyStep is Verify that also returns the 30-second period the code belongs to, so that a caller can
// refuse a code already used (replay).
func VerifyStep(secret, input string, now time.Time) (uint64, bool) {
	input = strings.ReplaceAll(strings.TrimSpace(input), " ", "")
	if len(input) != 6 {
		return 0, false
	}
	counter := uint64(now.Unix() / 30)
	for _, c := range []uint64{counter - 1, counter, counter + 1} {
		if want, err := code(secret, c); err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(input)) == 1 {
			return c, true
		}
	}
	return 0, false
}
