package dialog

import "testing"

func TestParseEN(t *testing.T) {
	cases := []struct {
		in   string
		want Parsed
	}{
		{"I'd like a teeth cleaning tomorrow evening", Parsed{Day: "tomorrow", Time: "evening"}},
		{"can I come on Friday at 10 in the morning", Parsed{Day: "friday", Time: "10:00"}},
		{"10 in the morning", Parsed{Time: "10:00"}},
		{"at 4", Parsed{Time: "16:00"}},
		{"5:30 pm please", Parsed{Time: "17:30"}},
		{"four pm", Parsed{Time: "16:00"}},
		{"nine am", Parsed{Time: "09:00"}},
		{"half past five", Parsed{Time: "17:30"}},
		{"five thirty in the evening", Parsed{Time: "17:30"}},
		{"the day after tomorrow at noon", Parsed{Day: "day_after_tomorrow", Time: "12:00"}},
		{"on the 15th of december", Parsed{Day: "12-15"}},
		{"december 5th at 9 am", Parsed{Day: "12-05", Time: "09:00"}},
		{"my son is 7 years old", Parsed{}},
		{"I want to move Meena's cleaning to Friday", Parsed{Day: "friday", Intent: "reschedule"}},
		{"please cancel my appointment", Parsed{Intent: "cancel"}},
		{"Is there parking near the clinic?", Parsed{FAQ: "parking"}},
		{"how much does a cleaning cost", Parsed{FAQ: "fees"}},
	}
	for _, c := range cases {
		if got := ParseEN(c.in); got != c.want {
			t.Errorf("ParseEN(%q)\n got  %+v\n want %+v", c.in, got, c.want)
		}
	}
}
