package nlg

import (
	"testing"
	"time"
)

func TestTimeTA(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 12, 3, h, m, 0, 0, time.UTC) }
	cases := map[time.Time]string{
		at(9, 0):   "காலை ஒன்பது மணிக்கு",
		at(10, 30): "காலை பத்தரை மணிக்கு",
		at(17, 30): "மாலை ஐந்தரை மணிக்கு",
		at(17, 15): "மாலை ஐந்தே கால் மணிக்கு",
		at(19, 45): "இரவு ஏழே முக்கால் மணிக்கு",
		at(13, 0):  "மதியம் ஒரு மணிக்கு",
	}
	for in, want := range cases {
		if got := TimeTA(in); got != want {
			t.Errorf("TimeTA(%s) = %q want %q", in.Format("15:04"), got, want)
		}
	}
}

func TestDayTA(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC) // Wednesday
	cases := map[int]string{0: "இன்று", 1: "நாளை", 2: "நாளை மறுநாள்", 2 + 1: "சனிக்கிழமை"}
	for add, want := range cases {
		if got := DayTA(now.AddDate(0, 0, add), now); got != want {
			t.Errorf("DayTA(+%d) = %q want %q", add, got, want)
		}
	}
	if got := DayTA(now.AddDate(0, 0, 13), now); got != "செவ்வாய்க்கிழமை, டிசம்பர் பதினைந்து தேதி" {
		t.Errorf("far date = %q", got)
	}
}

func TestTATemplatesValidation(t *testing.T) {
	if _, err := ParseTATemplates(DefaultTATemplates()); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ key, line, want string }{
		{"booked", "புக் ஆகிவிட்டது.", "must keep {day}"},
		{"goodbye", "நன்றி {name}", "unknown placeholder {name}"},
		{"goodbye", "Thank you!", "write English words in Tamil script (the voice can't read Latin letters)"},
		{"slot_free", "ஆமாம், {day} {time} ஃப்ரீ.", ""}, // {doctor} is optional
	} {
		if got := CheckTALine(c.key, c.line); got != c.want {
			t.Errorf("CheckTALine(%s, %q) = %q want %q", c.key, c.line, got, c.want)
		}
	}
	// Hot swap: a new file changes replies immediately.
	tt, _ := ParseTATemplates(DefaultTATemplates())
	tt.Templates["goodbye"] = []string{"நன்றி, மீண்டும் சந்திப்போம்."}
	UseTATemplates(tt)
	defer func() { d, _ := ParseTATemplates(DefaultTATemplates()); UseTATemplates(d) }()
	if got := NewTA(0).Goodbye(); got != "நன்றி, மீண்டும் சந்திப்போம்." {
		t.Fatalf("hot swap: %q", got)
	}
}
