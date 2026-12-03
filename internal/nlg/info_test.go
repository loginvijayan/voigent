package nlg

import (
	"strings"
	"testing"

	"github.com/voigent/voigent/internal/booking"
)

func biz() *booking.Business {
	b := &booking.Business{ID: "b", Name: "C", Timezone: "Asia/Kolkata",
		Hours: map[string][]booking.Window{"mon": {{Start: "09:00", End: "13:00"}, {Start: "16:00", End: "20:00"}},
			"tue": {{Start: "09:00", End: "13:00"}, {Start: "16:00", End: "20:00"}}, "sat": {{Start: "09:00", End: "14:00"}}},
		Staff:    []booking.Staff{{ID: "p", Name: "Dr. Priya", Role: "Dentist", NameTA: "டாக்டர் பிரியா"}},
		Services: []booking.Service{{ID: "c", Name: "Teeth cleaning", DurationMin: 30, Price: "1500 rupees", NameTA: "பல் சுத்தம்"}}}
	_ = b.Validate()
	return b
}

func TestInfoAnswers(t *testing.T) {
	b := biz()
	h := HoursEN(b)
	for _, want := range []string{"Monday to Tuesday", "9 in the morning to 1 in the afternoon", "closed on Wednesday to Friday", "Saturday"} {
		if !strings.Contains(h, want) {
			t.Errorf("HoursEN missing %q: %s", want, h)
		}
	}
	if got := FeesTA(b); got != "பல் சுத்தம் ஆயிரத்து ஐநூறு ரூபாய்." {
		t.Errorf("FeesTA = %q", got)
	}
	for n, want := range map[int]string{500: "ஐநூறு ரூபாய்", 800: "எண்ணூறு ரூபாய்", 1000: "ஆயிரம் ரூபாய்", 2500: "இரண்டாயிரத்து ஐநூறு ரூபாய்"} {
		if got := TARupees(n); got != want {
			t.Errorf("TARupees(%d) = %q want %q", n, got, want)
		}
	}
	if !strings.Contains(HoursTA(b), "திங்க முதல் செவ்வாய் வரை") {
		t.Errorf("HoursTA = %s", HoursTA(b))
	}
}
