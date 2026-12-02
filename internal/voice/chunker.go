package voice

import "strings"

// Chunker splits streamed LLM text into speakable sentences so TTS can start
// on the first sentence while the rest is still being generated.
type Chunker struct {
	buf    strings.Builder
	MinLen int // don't emit fragments shorter than this (except on Flush)
}

// sentence terminators: Latin, Devanagari danda (।), and newlines.
const terminators = ".?!।\n"

// Push adds text and returns any complete sentences.
func (c *Chunker) Push(delta string) []string {
	var out []string
	for _, r := range delta {
		c.buf.WriteRune(r)
		if strings.ContainsRune(terminators, r) {
			s := strings.TrimSpace(c.buf.String())
			if len([]rune(s)) >= c.MinLen {
				out = append(out, s)
				c.buf.Reset()
			}
		}
	}
	return out
}

// Flush returns the remaining text.
func (c *Chunker) Flush() string {
	s := strings.TrimSpace(c.buf.String())
	c.buf.Reset()
	return s
}
