package clips

import (
	"reflect"
	"testing"
)

func TestSplitStrip(t *testing.T) {
	s := "Tomorrow, I have " + Slot("4 in the evening") + " or " + Slot("5:45 in the evening") + "."
	want := []string{"Tomorrow, I have ", "4 in the evening", " or ", "5:45 in the evening", "."}
	if got := Split(s); !reflect.DeepEqual(got, want) {
		t.Fatalf("Split = %q", got)
	}
	if Strip(s) != "Tomorrow, I have 4 in the evening or 5:45 in the evening." {
		t.Fatalf("Strip = %q", Strip(s))
	}
}

func TestCacheRendersOnceAndPersists(t *testing.T) {
	dir := t.TempDir()
	calls := 0
	synth := func(text string) []int16 {
		calls++
		pcm := make([]int16, 2400)
		for i := 600; i < 1800; i++ {
			pcm[i] = 5000
		}
		return pcm
	}
	c := &Cache{Dir: dir, Voice: "v1", Rate: 24000, Synth: synth}
	reply := "Hello " + Slot("Meena") + "."
	a := c.Speak(reply)
	b := c.Speak(reply)
	if calls != 2 { // "Hello" and "Meena"; "." is a pause, not synthesised
		t.Fatalf("synth calls = %d, want 2", calls)
	}
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("lengths %d %d", len(a), len(b))
	}
	// A fresh cache (new process) loads from disk without synthesising.
	c2 := &Cache{Dir: dir, Voice: "v1", Rate: 24000, Synth: func(string) []int16 { t.Fatal("should not synth"); return nil }}
	if got := c2.Speak(reply); len(got) != len(a) {
		t.Fatalf("disk cache length %d want %d", len(got), len(a))
	}
	// Different voice -> different key -> re-render.
	c3 := &Cache{Dir: dir, Voice: "v2", Rate: 24000, Synth: synth}
	c3.Speak(reply)
	if calls != 4 {
		t.Fatalf("voice change should re-render; calls = %d", calls)
	}
}

func TestTrimKeepsPadding(t *testing.T) {
	pcm := make([]int16, 24000)
	for i := 10000; i < 12000; i++ {
		pcm[i] = 8000
	}
	got := trim(pcm, 24000)
	if len(got) != 2000+2*720 {
		t.Fatalf("trimmed len = %d", len(got))
	}
}
