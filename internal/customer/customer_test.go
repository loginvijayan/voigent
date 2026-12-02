package customer

import "testing"

func TestIsAnonymous(t *testing.T) {
	for _, p := range []string{"", "anonymous", "Unknown", "private", "+266696687", "Withheld Number"} {
		if !IsAnonymous(p) {
			t.Errorf("%q should be anonymous", p)
		}
	}
	for _, p := range []string{"+919800000001", "04428151234"} {
		if IsAnonymous(p) {
			t.Errorf("%q should not be anonymous", p)
		}
	}
	if AnonymousKey() == AnonymousKey() {
		t.Error("anonymous keys must be unique per conversation")
	}
}
