package dialog

import (
	"strconv"
	"strings"
)

// Tamil rule parser (D-024/D-027): colloquial and formal Tamil plus the
// English words callers mix in. Times need "மணி" next to the hour word (or a
// half/quarter form like "அஞ்சரை") so "ஒரு appointment" isn't read as 1 o'clock.

var taHourForms = map[string]int{
	"ஒன்று": 1, "ஒரு": 1, "ஒண்ணு": 1, "ரெண்டு": 2, "இரண்டு": 2, "மூணு": 3, "மூன்று": 3, "நாலு": 4, "நான்கு": 4,
	"அஞ்சு": 5, "ஐந்து": 5, "ஆறு": 6, "ஏழு": 7, "எட்டு": 8, "ஒன்பது": 9, "பத்து": 10,
	"பதினொன்று": 11, "பதினோரு": 11, "பன்னிரண்டு": 12,
}

var (
	taDayWords = []struct {
		token string
		forms []string
	}{
		{"day_after_tomorrow", []string{"நாளன்னைக்கு", "நாளை மறுநாள்", "நாளைக்கு மறுநாள்"}},
		{"tomorrow", []string{"நாளைக்கு", "நாளை", "நாளக்கு", "துமாரோ", "டுமாரோ", "டுமாரா"}},
		{"today", []string{"இன்னைக்கு", "இன்றைக்கு", "இன்று", "டுடே"}},
		{"monday", []string{"திங்கள்", "திங்க", "மண்டே"}},
		{"tuesday", []string{"செவ்வாய்", "ட்யூஸ்டே", "டியூஸ்டே"}},
		{"wednesday", []string{"புதன்", "வெட்னஸ்டே", "வென்ஸ்டே"}},
		{"thursday", []string{"வியாழன்", "வியாழ", "தர்ஸ்டே", "தஸ்டே"}},
		{"friday", []string{"வெள்ளி", "ஃப்ரைடே", "பிரைடே", "ப்ரைடே"}},
		{"saturday", []string{"சனி", "சாட்டர்டே", "சேட்டர்டே"}},
		{"sunday", []string{"ஞாயிறு", "ஞாயிற்று", "சண்டே"}},
	}
	taParts = []struct {
		part  string
		forms []string
	}{
		{"morning", []string{"காலை", "காலைல", "காலையில", "மார்னிங்"}},
		{"afternoon", []string{"மதியம்", "மத்தியானம்", "ஆஃப்டர்நூன்"}},
		{"evening", []string{"சாயங்காலம்", "சாயந்திரம்", "சாயந்தரம்", "சாயந்தாளம்", "மாலை", "ஈவினிங்", "ராத்திரி", "இரவு"}},
	}
	taFAQ = []faqTopic{ // priority order, as enFAQ
		{"parking", []string{"பார்க்கிங்", "வண்டி நிறுத்த", "வண்டி"}},
		{"insurance", []string{"இன்ஷூரன்ஸ்", "காப்பீடு"}},
		{"payment", []string{"யுபிஐ", "கார்டு", "கேஷ்", "பேமென்ட்", "ஜிபே", "பணம் எப்படி"}},
		{"doctors", []string{"டாக்டர் யாரு", "எந்த டாக்டர்", "டாக்டர்ஸ் யாரு"}},
		{"services", []string{"என்ன சேவை", "என்ன ட்ரீட்மென்ட்", "என்னென்ன பண்றீங்க"}},
		{"address", []string{"அட்ரஸ்", "முகவரி", "எங்க இருக்கு", "லொகேஷன்"}},
		{"hours", []string{"டைமிங்", "திறந்திருக்கு", "எப்போ திறப்பீங்க", "எத்தனை மணிக்கு திறப்பீங்க", "clinic time", "கிளினிக் டைம்"}},
		{"fees", []string{"ஃபீஸ்", "கட்டணம்", "எவ்வளவு", "சார்ஜ்"}},
	}
)

// ParseTA extracts day, time, unambiguous intents and FAQ topics from Tamil
// (with English words mixed in).
func ParseTA(text string) Parsed {
	w := words(text)
	joined := " " + strings.Join(w, " ") + " "
	has := func(f string) bool {
		f = strings.Join(words(f), " ")
		return strings.Contains(joined, " "+f+" ") || strings.Contains(joined, " "+f)
	}
	var p Parsed
	for _, d := range taDayWords {
		for _, f := range d.forms {
			if has(f) {
				p.Day = d.token
				break
			}
		}
		if p.Day != "" {
			break
		}
	}

	part := ""
	for _, pt := range taParts {
		for _, f := range pt.forms {
			if has(f) {
				part = pt.part
			}
		}
	}
	// Hour words: "<hour> மணி", or a half/quarter form ("அஞ்சரை", "அஞ்சே கால்").
	for i, tok := range w {
		next := ""
		if i+1 < len(w) {
			next = w[i+1]
		}
		h, m, ok := taClock(tok, next)
		if !ok {
			if n, err := strconv.Atoi(tok); err == nil && n >= 1 && n <= 12 && strings.HasPrefix(next, "மணி") {
				h, m, ok = n, 0, true
			}
		}
		if ok && (strings.HasPrefix(next, "மணி") || m != 0 || (i+2 < len(w) && strings.HasPrefix(w[i+2], "மணி"))) {
			p.Time = clock(h, m, "", part)
			break
		}
	}
	if p.Time == "" {
		p.Time = part
	}

	switch {
	case has("கேன்சல்") || has("கேன்செல்") || has("ரத்து"):
		p.Intent = "cancel"
	case (has("மாத்த") || has("மாற்ற") || has("தள்ளி")) && (has("அப்பாயின்ட்மென்ட்") || has("புக்கிங்") || has("appointment")):
		p.Intent = "reschedule"
	}
faq:
	for _, f := range taFAQ {
		for _, k := range f.kws {
			if has(k) {
				p.FAQ = f.id
				break faq
			}
		}
	}

	// Code-mixed: fill gaps from the English parser ("tomorrow", "5 pm", "cancel").
	en := ParseEN(text)
	if p.Day == "" {
		p.Day = en.Day
	}
	// Prefer an English clock time ("5 pm") over a bare Tamil part of day.
	if en.Time != "" && (p.Time == "" || (strings.Contains(en.Time, ":") && !strings.Contains(p.Time, ":"))) {
		p.Time = en.Time
	}
	if p.Intent == "" {
		p.Intent = en.Intent
	}
	if p.FAQ == "" {
		p.FAQ = en.FAQ
	}
	return p
}

// taClock reads a Tamil hour token, with "அரை" (half) or "ே கால்"/"ே முக்கால்"
// forms. Exact forms first; then, only before "மணி", a half-hour form up to
// two letters off ("அஞ்சிர" for "அஞ்சரை", founder recording) when exactly one
// hour is the closest (so "ஆறரை"/"ஏழரை" can't be confused).
func taClock(tok, next string) (h, m int, ok bool) {
	if v, ok := taHourForms[tok]; ok {
		return v, 0, true
	}
	for w, v := range taHourForms {
		stem := strings.TrimSuffix(w, "ு")
		switch {
		case tok == stem+"ரை":
			return v, 30, true
		case tok == stem+"ே" && next == "கால்":
			return v, 15, true
		case tok == stem+"ே" && next == "முக்கால்":
			return v, 45, true
		}
	}
	if !strings.HasPrefix(next, "மணி") || len([]rune(tok)) < 4 {
		return 0, 0, false
	}
	best, bestD, tie := 0, 99, false
	for w, v := range taHourForms {
		d := editDistanceN([]rune(tok), []rune(strings.TrimSuffix(w, "ு")+"ரை"), 3) // exact distance, not the length shortcut
		switch {
		case d < bestD:
			best, bestD, tie = v, d, false
		case d == bestD && v != best:
			tie = true
		}
	}
	if bestD <= 2 && !tie {
		return best, 30, true
	}
	return 0, 0, false
}
