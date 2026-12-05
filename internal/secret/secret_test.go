package secret

import "testing"

func TestNormalizeCode(t *testing.T) {
	code := Code()
	if NormalizeCode(code) != code {
		t.Fatalf("a generated code must already be canonical: %q", code)
	}
	for in, want := range map[string]string{
		"abcd efgh jkmn":   "ABCD-EFGH-JKMN",
		"o1il-OIL0-2345":   "0111-0110-2345",
		" 7z9q-x2v4-h8m6 ": "7Z9Q-X2V4-H8M6",
		"short":            "SH0RT",
	} {
		if got := NormalizeCode(in); got != want {
			t.Errorf("NormalizeCode(%q) = %q, want %q", in, got, want)
		}
	}
}
