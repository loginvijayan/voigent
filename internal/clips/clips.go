// Package clips assembles spoken replies from pre-rendered audio pieces (D-025).
//
// Replies carry slot markers: "Tomorrow, I have ⟦4 in the evening⟧ or ⟦5:45 in
// the evening⟧." Each static piece and each slot value is rendered once by a
// Synth (any TTS), cached on disk keyed by hash(text, voice), and stitched at
// runtime with trimmed silence and short crossfades. Only unseen values (e.g.
// a new patient name) are synthesised live.
package clips

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

// Marker delimiters for slot values.
const (
	Open  = "⟦"
	Close = "⟧"
)

// Slot wraps a slot value so it is rendered and cached as its own piece.
func Slot(s string) string { return Open + s + Close }

// Strip removes markers (for display and text mode).
func Strip(s string) string {
	return strings.NewReplacer(Open, "", Close, "").Replace(s)
}

// Split returns the pieces of a marked reply in order.
func Split(s string) []string {
	var out []string
	for s != "" {
		i := strings.Index(s, Open)
		if i < 0 {
			out = append(out, s)
			break
		}
		if i > 0 {
			out = append(out, s[:i])
		}
		s = s[i+len(Open):]
		j := strings.Index(s, Close)
		if j < 0 {
			out = append(out, s)
			break
		}
		out = append(out, s[:j])
		s = s[j+len(Close):]
	}
	return out
}

// Synth renders text to mono int16 PCM at Rate.
type Synth func(text string) []int16

// Cache stores rendered pieces in memory and on disk.
type Cache struct {
	Dir   string // e.g. models/clips/en-kokoro-3
	Voice string // part of the key, e.g. "kokoro-v1.0-sid3"
	Rate  int
	Synth Synth

	mu     sync.Mutex
	mem    map[string][]int16
	Hits   int
	Misses int
}

func (c *Cache) key(text string) string {
	h := sha256.Sum256([]byte(c.Voice + "\x00" + text))
	return hex.EncodeToString(h[:12])
}

// Get returns the audio for one piece, rendering and storing it on a miss.
func (c *Cache) Get(text string) []int16 {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if !hasLetters(text) { // punctuation-only piece: a short pause
		return silence(c.Rate, pauseFor(text))
	}
	k := c.key(text)
	c.mu.Lock()
	if c.mem == nil {
		c.mem = map[string][]int16{}
	}
	if pcm, ok := c.mem[k]; ok {
		c.Hits++
		c.mu.Unlock()
		return pcm
	}
	c.mu.Unlock()

	path := filepath.Join(c.Dir, k+".pcm")
	pcm, err := readPCM(path)
	if err != nil {
		pcm = trim(c.Synth(text), c.Rate)
		_ = os.MkdirAll(c.Dir, 0o755)
		_ = writePCM(path, pcm)
		c.mu.Lock()
		c.Misses++
		c.mu.Unlock()
	} else {
		c.mu.Lock()
		c.Hits++
		c.mu.Unlock()
	}
	c.mu.Lock()
	c.mem[k] = pcm
	c.mu.Unlock()
	return pcm
}

// Has reports whether a piece is already rendered (memory or disk).
func (c *Cache) Has(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" || !hasLetters(text) {
		return true
	}
	k := c.key(text)
	c.mu.Lock()
	_, ok := c.mem[k]
	c.mu.Unlock()
	if ok {
		return true
	}
	_, err := os.Stat(filepath.Join(c.Dir, k+".pcm"))
	return err == nil
}

// Speak assembles a marked reply into one PCM buffer.
func (c *Cache) Speak(marked string) []int16 {
	var parts [][]int16
	for _, p := range Split(marked) {
		if pcm := c.Get(p); len(pcm) > 0 {
			parts = append(parts, pcm)
		}
	}
	return Join(parts, c.Rate)
}

// Join concatenates pieces with a short gap and 10 ms crossfades.
func Join(parts [][]int16, rate int) []int16 {
	fade := rate / 100 // 10 ms
	gap := silence(rate, 40)
	var out []int16
	for i, p := range parts {
		if i > 0 {
			out = append(out, gap...)
		}
		p = append([]int16(nil), p...)
		for j := 0; j < fade && j < len(p); j++ { // fade in/out to avoid clicks
			g := float64(j) / float64(fade)
			p[j] = int16(float64(p[j]) * g)
			p[len(p)-1-j] = int16(float64(p[len(p)-1-j]) * g)
		}
		out = append(out, p...)
	}
	return out
}

// trim removes leading/trailing near-silence, keeping 30 ms of padding.
func trim(pcm []int16, rate int) []int16 {
	const thr = 300 // ~1% full scale
	pad := rate * 30 / 1000
	s, e := 0, len(pcm)
	for s < e && abs(pcm[s]) < thr {
		s++
	}
	for e > s && abs(pcm[e-1]) < thr {
		e--
	}
	s = max(0, s-pad)
	e = min(len(pcm), e+pad)
	return pcm[s:e]
}

func pauseFor(p string) int {
	if strings.ContainsAny(p, ".?!") {
		return 250
	}
	return 120
}

func silence(rate, ms int) []int16 { return make([]int16, rate*ms/1000) }

func hasLetters(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return true
		}
	}
	return false
}

func abs(v int16) int16 {
	if v < 0 {
		return -v
	}
	return v
}

func readPCM(path string) ([]int16, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[i*2:]))
	}
	return out, nil
}

func writePCM(path string, pcm []int16) error {
	b := make([]byte, len(pcm)*2)
	for i, v := range pcm {
		binary.LittleEndian.PutUint16(b[i*2:], uint16(v))
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
