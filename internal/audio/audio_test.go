package audio

import "testing"

func TestMulawRoundTrip(t *testing.T) {
	if MulawEncode(0) != 0xFF {
		t.Fatalf("silence encodes to %#x, want 0xFF", MulawEncode(0))
	}
	for _, s := range []int16{0, 1, -1, 100, -100, 1000, -1000, 8000, -8000, 32000, -32000, 32767, -32768} {
		got := MulawDecode(MulawEncode(s))
		diff := int(got) - int(s)
		if diff < 0 {
			diff = -diff
		}
		// µ-law quantisation error grows with magnitude (~3%); allow a floor for small values.
		limit := int(float64(abs(int(s)))*0.04) + 16
		if diff > limit {
			t.Errorf("round trip %d -> %d (diff %d > %d)", s, got, diff, limit)
		}
	}
}

func TestEnergyVAD(t *testing.T) {
	v := EnergyVAD{Threshold: 500, MinSpeechMs: 60}
	loud := make([]int16, FrameSamples)
	for i := range loud {
		loud[i] = 4000
	}
	quiet := make([]int16, FrameSamples)
	if v.Speaking(loud, 20) || v.Speaking(loud, 20) {
		t.Fatal("speech detected before MinSpeechMs")
	}
	if !v.Speaking(loud, 20) {
		t.Fatal("sustained speech not detected")
	}
	if v.Speaking(quiet, 20) {
		t.Fatal("silence detected as speech")
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
