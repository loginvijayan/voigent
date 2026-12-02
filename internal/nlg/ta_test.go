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
		at(17, 30): "சாயங்காலம் அஞ்சரை மணிக்கு",
		at(17, 15): "சாயங்காலம் அஞ்சே கால் மணிக்கு",
		at(19, 45): "ராத்திரி ஏழே முக்கால் மணிக்கு",
		at(13, 0):  "மதியம் ஒன்று மணிக்கு",
	}
	for in, want := range cases {
		if got := TimeTA(in); got != want {
			t.Errorf("TimeTA(%s) = %q want %q", in.Format("15:04"), got, want)
		}
	}
}

func TestDayTA(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC) // Wednesday
	cases := map[int]string{0: "இன்னைக்கு", 1: "நாளைக்கு", 2: "நாளன்னைக்கு", 2 + 1: "சனிக்கிழமை"}
	for add, want := range cases {
		if got := DayTA(now.AddDate(0, 0, add), now); got != want {
			t.Errorf("DayTA(+%d) = %q want %q", add, got, want)
		}
	}
	if got := DayTA(now.AddDate(0, 0, 13), now); got != "செவ்வாய்க்கிழமை, டிசம்பர் பதினைந்து தேதி" {
		t.Errorf("far date = %q", got)
	}
}
