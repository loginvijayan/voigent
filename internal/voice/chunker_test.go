package voice

import (
	"reflect"
	"testing"
)

func TestChunker(t *testing.T) {
	c := Chunker{MinLen: 4}
	var got []string
	for _, d := range []string{"Sure. ", "I have ten", " thirty free. Shall", " I book it? मैं बुक कर दूँ।", " ok"} {
		got = append(got, c.Push(d)...)
	}
	got = append(got, c.Flush())
	want := []string{"Sure.", "I have ten thirty free.", "Shall I book it?", "मैं बुक कर दूँ।", "ok"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestChunkerMinLenMergesShortFragments(t *testing.T) {
	c := Chunker{MinLen: 10}
	got := c.Push("Dr. Priya is free.")
	if len(got) != 1 || got[0] != "Dr. Priya is free." {
		t.Fatalf("got %q", got)
	}
}
