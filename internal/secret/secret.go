// Package secret encrypts values stored at rest (AWS keys, SMTP and AI credentials, TOTP secrets).
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const prefix = "enc:v1:"

// Box seals and opens values with AES-256-GCM.
type Box struct{ aead cipher.AEAD }

// Load reads the master key from ARCHANALYSER_SECRET_KEY (base64, 32 bytes) or from
// <dataDir>/secret.key, creating that file (0600) on first start.
func Load(dataDir string) (*Box, bool, error) {
	var key []byte
	created := false
	if v := os.Getenv("ARCHANALYSER_SECRET_KEY"); v != "" {
		k, err := base64.StdEncoding.DecodeString(v)
		if err != nil || len(k) != 32 {
			return nil, false, errors.New("ARCHANALYSER_SECRET_KEY must be 32 bytes in base64")
		}
		key = k
	} else {
		path := filepath.Join(dataDir, "secret.key")
		b, err := os.ReadFile(path)
		switch {
		case err == nil:
			k, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
			if err != nil || len(k) != 32 {
				return nil, false, errors.New(path + " is not a valid key")
			}
			key = k
		case os.IsNotExist(err):
			key = make([]byte, 32)
			if _, err := rand.Read(key); err != nil {
				return nil, false, err
			}
			if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(key)+"\n"), 0o600); err != nil {
				return nil, false, err
			}
			created = true
		default:
			return nil, false, err
		}
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, false, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, false, err
	}
	return &Box{aead: aead}, created, nil
}

// Seal encrypts a value ("" stays "").
func (b *Box) Seal(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := b.aead.Seal(nonce, nonce, []byte(plain), nil)
	return prefix + base64.StdEncoding.EncodeToString(out), nil
}

// Open decrypts a sealed value; unsealed values are returned unchanged.
func (b *Box) Open(sealed string) (string, error) {
	if !strings.HasPrefix(sealed, prefix) {
		return sealed, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(sealed, prefix))
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", errors.New("corrupted secret")
	}
	plain, err := b.aead.Open(nil, raw[:b.aead.NonceSize()], raw[b.aead.NonceSize():], nil)
	if err != nil {
		return "", errors.New("cannot decrypt secret (wrong master key?)")
	}
	return string(plain), nil
}

// Token returns a random URL-safe token of n bytes.
func Token(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// Hash returns the SHA-256 of a token, used to store tokens without keeping them.
func Hash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// codeAlphabet is Crockford's base 32: no I, L, O or U, so a code read aloud or retyped stays unambiguous.
const codeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// Code returns a random code of 12 symbols (60 bits) written XXXX-XXXX-XXXX, short enough to type.
func Code() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	for i := range b {
		b[i] = codeAlphabet[b[i]&31]
	}
	return string(b[0:4]) + "-" + string(b[4:8]) + "-" + string(b[8:12])
}

// NormalizeCode turns what a person typed into the canonical code: case, spaces and dashes do not matter, O reads as 0, I and L as 1.
func NormalizeCode(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		switch {
		case r == 'O':
			b.WriteByte('0')
		case r == 'I' || r == 'L':
			b.WriteByte('1')
		case r >= '0' && r <= '9' || r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		}
	}
	if c := b.String(); len(c) == 12 {
		return c[0:4] + "-" + c[4:8] + "-" + c[8:12]
	}
	return b.String()
}
