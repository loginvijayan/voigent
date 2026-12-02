package dialog

import "testing"

func TestNormalizeTA(t *testing.T) {
	cases := map[string]string{
		// founder's live session
		"எனக்கு ஒரு அப்பாயின்்மென்ண்ட் புக் பண்ணும்": "எனக்கு ஒரு appointment book பண்ணும்",
		"துமாரோ": "tomorrow",
		"டுமாரோ மார்னிங் டென் ஓ கிளாக்":            "tomorrow morning டென் ஓ கிளாக்",
		"டாக்டர் பிரியா ஃப்ரீயா இருக்காங்களா":      "doctor பிரியா ஃப்ரீயா இருக்காங்களா",
		"அப்பாயின்ட்மென்ட்டுக்கு கேன்சல் பண்ணுங்க": "appointment cancel பண்ணுங்க",
		"நாளைக்கு சாயங்காலம்":                      "நாளைக்கு சாயங்காலம்", // pure Tamil untouched
	}
	for in, want := range cases {
		if got := NormalizeTA(in); got != want {
			t.Errorf("NormalizeTA(%q)\n got  %q\n want %q", in, got, want)
		}
	}
	// After normalising, the rules understand Tanglish.
	if p := ParseTA(NormalizeTA("டுமாரோ ஈவினிங் கிளீனிங் புக் பண்ணணும்")); p.Day != "tomorrow" || p.Time != "evening" {
		t.Errorf("parse after normalise = %+v", p)
	}
	if p := ParseTA(NormalizeTA("என் அப்பாயின்ட்மென்ட் கேன்சல் பண்ணுங்க")); p.Intent != "cancel" {
		t.Errorf("cancel after normalise = %+v", p)
	}
}
