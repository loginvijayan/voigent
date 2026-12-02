// Package i18n holds the languages VoiGent supports and light helpers for them.
package i18n

import (
	"strings"
	"unicode"
)

// Lang is a BCP-47 language tag for a supported language.
type Lang string

const (
	English Lang = "en-IN"
	Tamil   Lang = "ta-IN"
	Hindi   Lang = "hi-IN"
)

// Supported lists the MVP languages in priority order. English is the default.
var Supported = []Lang{English, Tamil, Hindi}

// Name returns the English display name of the language.
func (l Lang) Name() string {
	switch l {
	case Tamil:
		return "Tamil"
	case Hindi:
		return "Hindi"
	default:
		return "English"
	}
}

// Parse accepts a tag ("ta-IN", "ta") or a name ("tamil") and returns the Lang.
func Parse(s string) (Lang, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "en", "en-in", "english":
		return English, true
	case "ta", "ta-in", "tamil":
		return Tamil, true
	case "hi", "hi-in", "hindi":
		return Hindi, true
	}
	return "", false
}

var (
	tamilScript      = &unicode.RangeTable{R16: []unicode.Range16{{Lo: 0x0B80, Hi: 0x0BFF, Stride: 1}}}
	devanagariScript = &unicode.RangeTable{R16: []unicode.Range16{{Lo: 0x0900, Hi: 0x097F, Stride: 1}}}
)

// DetectScript guesses the language from the script of the text. Romanised
// Tamil/Hindi ("Tanglish", "Hinglish") is reported as English; the speech
// provider's language ID should be preferred when available.
func DetectScript(text string) Lang {
	var ta, hi int
	for _, r := range text {
		switch {
		case unicode.Is(tamilScript, r):
			ta++
		case unicode.Is(devanagariScript, r):
			hi++
		}
	}
	switch {
	case ta == 0 && hi == 0:
		return English
	case ta >= hi:
		return Tamil
	default:
		return Hindi
	}
}
