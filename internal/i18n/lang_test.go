package i18n

import "testing"

func TestDetectScript(t *testing.T) {
	cases := map[string]Lang{
		"I want to book an appointment":   English,
		"நாளைக்கு ஒரு appointment வேணும்": Tamil,
		"मुझे कल का appointment चाहिए":    Hindi,
		"naalaikku oru appointment venum": English, // romanised Tamil
		"":                                English,
	}
	for in, want := range cases {
		if got := DetectScript(in); got != want {
			t.Errorf("DetectScript(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestParse(t *testing.T) {
	for _, s := range []string{"ta", "Tamil", "ta-IN"} {
		if l, ok := Parse(s); !ok || l != Tamil {
			t.Errorf("Parse(%q) = %s, %v", s, l, ok)
		}
	}
	if _, ok := Parse("fr"); ok {
		t.Error("Parse(fr) should fail")
	}
}
