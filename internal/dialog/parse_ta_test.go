package dialog

import "testing"

func TestParseTA(t *testing.T) {
	cases := []struct {
		in   string
		want Parsed
	}{
		{"நாளைக்கு சாயங்காலம் பல் சுத்தம் பண்ணணும்", Parsed{Day: "tomorrow", Time: "evening"}},
		{"வெள்ளிக்கிழமை காலை பத்து மணிக்கு", Parsed{Day: "friday", Time: "10:00"}},
		{"சாயங்காலம் அஞ்சரை மணிக்கு", Parsed{Time: "17:30"}},
		{"அஞ்சரை", Parsed{Time: "17:30"}},
		{"ஒரு appointment வேணும்", Parsed{}}, // "ஒரு" is not 1 o'clock
		{"நாளைக்கு 4 மணிக்கு", Parsed{Day: "tomorrow", Time: "16:00"}},
		{"naalaikku tomorrow evening 5 pm", Parsed{Day: "tomorrow", Time: "17:00"}},
		{"என் அப்பாயின்ட்மென்ட் கேன்சல் பண்ணுங்க", Parsed{Intent: "cancel"}},
		{"அப்பாயின்ட்மென்ட் வெள்ளிக்கு மாத்தணும்", Parsed{Day: "friday", Intent: "reschedule"}},
		{"பார்க்கிங் இருக்கா?", Parsed{FAQ: "parking"}},
		// founder's recordings via kili (2026-12-03)
		{"எங்காலம் அஞ்சிர மணிக்கு ok-தான்.", Parsed{Time: "17:30"}},
		{"clinic time என்னன்னு சொல்றீங்களே, கொஞ்சம்?", Parsed{FAQ: "hours"}},
		{"ஆறரை மணிக்கு", Parsed{Time: "18:30"}}, // exact forms still exact
		// callers echo the agent's polite wording (D-030)
		{"நாளை மாலை ஐந்தரை மணிக்கு", Parsed{Day: "tomorrow", Time: "17:30"}},
		{"இன்று இரவு", Parsed{Day: "today", Time: "evening"}},
		{"நாளை மறுநாள் காலை", Parsed{Day: "day_after_tomorrow", Time: "morning"}},
		{"ஏழரை மணிக்கு", Parsed{Time: "19:30"}},
		{"நாளைக்குச் சாயந்தாளம் பல் சுத்தம் பண்ணணும்", Parsed{Day: "tomorrow", Time: "evening"}}, // STT output, live run
	}
	for _, c := range cases {
		if got := ParseTA(c.in); got != c.want {
			t.Errorf("ParseTA(%q)\n got  %+v\n want %+v", c.in, got, c.want)
		}
	}
}

func TestTamilNameAndKeywords(t *testing.T) {
	l := Tamil(1)
	for in, want := range map[string]string{
		"மீனா": "மீனா", "என் பொண்ணு மீனாவுக்கு": "மீனா", "பேஷண்ட் ரவி தான்": "ரவி", "அருணுக்கு": "அருண்",
	} {
		if got := l.nameFrom(in); got != want {
			t.Errorf("nameFrom(%q) = %q want %q", in, got, want)
		}
	}
	if !l.isYes("ஆமா புக் பண்ணுங்க") || l.isYes("இல்ல") || !l.isNo("வேண்டாம்") {
		t.Error("yes/no detection")
	}
	for _, e := range []string{"பல் எடுத்த இடத்துல ரத்தம் நிக்கல", "எங்க அப்பாவுக்கு நெஞ்சு வழலி", "அவருக்கு மயக்கமா இருக்கு"} {
		if !l.isEmergency(e) {
			t.Errorf("emergency not detected: %q", e) // includes a live STT error
		}
	}
	for _, e := range []string{"நாளைக்கு அப்பாயின்ட்மென்ட் வேணும்", "பல் வலிக்குது"} {
		if l.isEmergency(e) {
			t.Errorf("false emergency: %q", e)
		}
	}
	if !English(1).isEmergency("he is bleding heavily") {
		t.Error("English typo-tolerant emergency")
	}
	if l.ordinal("முதல் நேரம்") != 1 || l.ordinal("ரெண்டாவது") != 2 {
		t.Error("ordinals")
	}
	if !l.isBackchannel("சரி சரி") || l.ClassifyOverlap("இல்ல", 0, false) != OverlapBargeIn {
		t.Error("backchannel / hard barge-in")
	}
}
