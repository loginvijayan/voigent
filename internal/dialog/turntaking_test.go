package dialog

import (
	"testing"
	"time"
)

func TestEndSilence(t *testing.T) {
	l := English(1)
	cases := []struct {
		h       EndHint
		partial string
		want    time.Duration
	}{
		{HintQuick, "the first one", 350 * time.Millisecond},
		{HintQuick, "four pm", 350 * time.Millisecond},
		{HintQuick, "let me think", 800 * time.Millisecond},
		{HintConfirm, "yes", 800 * time.Millisecond},  // never quick at a commit
		{HintNormal, "meena", 800 * time.Millisecond}, // names never quick
		{HintNormal, "it's for my uh", time.Second},   // hesitation
		{HintNormal, "அது வந்து", time.Second},
	}
	for _, c := range cases {
		if got := l.EndSilence(c.h, c.partial); got != c.want {
			t.Errorf("EndSilence(%v, %q) = %v want %v", c.h, c.partial, got, c.want)
		}
	}
}

func TestClassifyOverlap(t *testing.T) {
	l := English(1)
	ms := time.Millisecond
	cases := []struct {
		partial string
		dur     time.Duration
		ended   bool
		want    Overlap
	}{
		{"no", 200 * ms, false, OverlapBargeIn}, // hard word, any length
		{"இல்லை", 300 * ms, false, OverlapBargeIn},
		{"wait", 150 * ms, true, OverlapBargeIn},
		{"hmm", 300 * ms, true, OverlapBackchannel},
		{"ok ok", 500 * ms, true, OverlapBackchannel},
		{"சரி", 400 * ms, true, OverlapBackchannel},
		{"", 250 * ms, true, OverlapBackchannel}, // noise blip
		{"actually friday", 500 * ms, true, OverlapBargeIn},
		{"i want to", 700 * ms, false, OverlapBargeIn}, // long speech
		{"ye", 300 * ms, false, OverlapPending},
		{"", 800 * ms, false, OverlapPending}, // "hmm": no words yet, under 1.0 s
		{"", 1100 * ms, false, OverlapBargeIn},
		{"okay", 800 * ms, false, OverlapPending},
		{"hum", 750 * ms, true, OverlapBackchannel}, // how the streaming model spells "hmm"
	}
	for _, c := range cases {
		if got := l.ClassifyOverlap(c.partial, c.dur, c.ended); got != c.want {
			t.Errorf("ClassifyOverlap(%q, %v, %v) = %v want %v", c.partial, c.dur, c.ended, got, c.want)
		}
	}
}
