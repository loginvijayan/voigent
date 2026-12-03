package dialog

import (
	"strings"
	"time"
	"unicode"
)

// Phrases renders every spoken reply for one language (D-024). Implemented by
// nlg.EN today; nlg.TA plugs in without touching the manager.
type Phrases interface {
	AskHowHelp() string
	AskService(services []string) string
	AskDay() string
	Offer(day string, times []string, doctor string) string
	NoneThatDay(day, next string, times []string) string
	NoneSoon() string
	TimeTaken(t string, times []string) string
	AskPatient() string
	SlotFree(day, t, doctor string) string // "Yes, 9 tomorrow with Dr. Priya is free."
	AskPick(times []string) string         // short re-ask of offered times
	ReadBack(service, doctor, day, t, patient string) string
	Booked(day, t string) string
	WhatToChange() string
	NoAppointments() string
	YourAppointments(items []string) string
	WhichAppointment(items []string) string
	ConfirmCancel(desc string) string
	Cancelled() string
	ConfirmReschedule(from, service, doctor, day, t string) string
	Rescheduled(day, t string) string
	RescheduleWhen() string
	FAQ(answer string) string
	AskMessage() string
	MessageTaken() string
	Emergency(number string) string
	NotUnderstood() string
	Technical() string
	Goodbye() string
	OfferCallback() string       // can't help: offer a staff callback (asked, not assumed)
	AnonymousNotAllowed() string // withheld number: can't look up or change bookings
	AnythingElse() string
	DoingNow() string   // grace window: "Booking that now…"
	NotDoneYet() string // grace aborted: "Okay, I haven't done that yet."
	AskYesNo() string   // after speech overlapped a read-back
}

// Formatter speaks times and dates in one language.
type Formatter struct {
	Time func(t time.Time) string
	Day  func(d, now time.Time) string
}

// Lang bundles everything language-specific the manager needs.
type Lang struct {
	Code      string
	Phrases   Phrases
	Format    Formatter
	Yes       []string // whole-word affirmatives
	No        []string
	Emergency []string // substrings checked before the LLM runs
	Ordinals  map[string]int
	// Grounding (anti-hallucination): a slot value is accepted only if the
	// caller's words contain one of these cues.
	DayCues  []string
	TimeCues []string
	// Parse extracts dates, times, unambiguous intents and FAQ topics by rule.
	Parse func(text string) Parsed
	// Normalize cleans recogniser output first (Tanglish loanwords back to English).
	Normalize func(text string) string
	// NamePrefixes are stripped from an answer to "what's the patient's name?".
	NamePrefixes []string
	// NameSuffixes are case endings stripped from a name ("மீனாவுக்கு" -> "மீனா").
	NameSuffixes [][2]string
	// Front-desk behaviour (founder test 2026-12-02).
	Closings     []string // "no thanks", "that's all": end the call when nothing is pending
	MessageCues  []string // the caller explicitly wants a message/callback/human
	Availability []string // "when are you free", "next available"
	NameCues     []string // "the name is…", "பேரு…": allows a name change at a read-back
	// Turn-taking cues (D-027 R2/R5).
	Hard        []string // always a real barge-in, at any length
	Backchannel []string // short acknowledgements that don't interrupt
	Fillers     []string // hesitation at the end of a partial: wait longer
}

// nameFrom extracts a name from a short answer ("it's for my daughter Meena" -> "Meena").
func (l *Lang) nameFrom(text string) string {
	w := words(text)
	for changed := true; changed && len(w) > 0; {
		changed = false
		for _, p := range l.NamePrefixes {
			pw := words(p)
			if len(pw) <= len(w) && strings.Join(w[:len(pw)], " ") == strings.Join(pw, " ") {
				w, changed = w[len(pw):], true
				break
			}
		}
	}
	// Drop trailing filler words ("தான்").
	for len(w) > 0 && (w[len(w)-1] == "தான்" || w[len(w)-1] == "please") {
		w = w[:len(w)-1]
	}
	if len(w) == 0 || len(w) > 3 {
		return ""
	}
	last := w[len(w)-1]
	for _, s := range l.NameSuffixes {
		if strings.HasSuffix(last, s[0]) && len(last) > len(s[0]) {
			w[len(w)-1] = strings.TrimSuffix(last, s[0]) + s[1]
			break
		}
	}
	for i, x := range w { // capitalise Latin names only (rune-safe)
		r := []rune(x)
		if len(r) > 0 && r[0] < 128 {
			r[0] = unicode.ToUpper(r[0])
		}
		w[i] = string(r)
	}
	return strings.Join(w, " ")
}

// English keyword lists. Tamil lists come with the D-024 template set.
var EnglishKeywords = struct{ Yes, No, Emergency []string }{
	Yes: []string{"yes", "yeah", "yep", "yup", "correct", "right", "sure", "ok", "okay", "please do", "go ahead", "confirm", "that's right", "book it", "perfect", "fine"},
	No:  []string{"no", "nope", "not", "wrong", "don't", "change", "wait"},
	Emergency: []string{"bleeding", "can't breathe", "cannot breathe", "unconscious", "fainted", "accident",
		"chest pain", "severe pain", "swelling in my throat", "emergency", "heavy bleeding", "seizure"},
}

// English grounding cues.
var (
	EnglishDayCues = []string{"today", "tomorrow", "day after", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday",
		"mon", "tue", "wed", "thu", "fri", "sat", "sun", "next week", "january", "february", "march", "april", "may", "june", "july",
		"august", "september", "october", "november", "december", "st", "nd", "rd", "th"}
	EnglishTimeCues = []string{"morning", "afternoon", "evening", "noon", "am", "pm", "o'clock", "half past", "quarter"}
)

// EnglishOrdinals map words to 1-based positions in an offered list.
var EnglishOrdinals = map[string]int{"first": 1, "1st": 1, "second": 2, "2nd": 2, "third": 3, "3rd": 3, "last": -1}

// words splits on anything that isn't part of a word. Combining marks
// (Tamil vowel signs ு ா ி, virama ்) are part of words.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.Is(unicode.Mn, r) && !unicode.Is(unicode.Mc, r) && r != '\''
	})
}

// hasPhrase reports whether any phrase occurs as whole words in s.
func hasPhrase(s string, phrases []string) bool {
	padded := " " + strings.Join(words(s), " ") + " "
	for _, p := range phrases {
		if strings.Contains(padded, " "+strings.Join(words(p), " ")+" ") {
			return true
		}
	}
	return false
}

// isYes: an affirmative and no negation, in a short utterance.
func (l *Lang) isYes(s string) bool {
	return len(words(s)) <= 8 && hasPhrase(s, l.Yes) && !hasPhrase(s, l.No)
}

func (l *Lang) isNo(s string) bool {
	return len(words(s)) <= 8 && hasPhrase(s, l.No)
}

// isEmergency: every word of a keyword phrase appears as a word in the text.
// Latin words allow only inflections (bleed -> bleeding, not "accident" ->
// "accidentally", review #10); Tamil words may carry suffixes (ரத்தம் ->
// ரத்தமா is listed explicitly). One character error is tolerated (STT turned
// "நெஞ்சு வலி" into "நெஞ்சு வழலி" in a live run): missing an emergency is far
// worse than a rare false alarm.
func (l *Lang) isEmergency(s string) bool {
	tw := words(s)
	for _, k := range l.Emergency {
		kw := words(k)
		all := len(kw) > 0
		for _, want := range kw {
			found := false
			minLen := 4
			if len(kw) > 1 { // other words of the phrase anchor it: allow short words too
				minLen = 3
			}
			for _, got := range tw {
				if emergencyWord(got, want) || (len([]rune(want)) >= minLen && editDistance([]rune(got), []rune(want)) <= 1) {
					found = true
					break
				}
			}
			if !found {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

func emergencyWord(got, want string) bool {
	if got == want {
		return true
	}
	if r := []rune(want); len(r) > 0 && r[0] < 128 { // Latin: inflections only
		for _, suf := range []string{"s", "es", "ed", "ing"} {
			if got == want+suf {
				return true
			}
		}
		return false
	}
	return strings.HasPrefix(got, want) // Tamil: agglutinated suffixes
}

func editDistance(a, b []rune) int {
	if d := len(a) - len(b); d > 1 || d < -1 {
		return 2
	}
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func (l *Lang) ordinal(s string) int {
	for _, w := range words(s) {
		if n, ok := l.Ordinals[w]; ok {
			return n
		}
	}
	return 0
}

// grounded reports whether text mentions any cue (a word may carry a suffix,
// as Tamil words do: "நாளைக்குச்"), or contains a digit.
func grounded(text string, cues []string, digitsOK bool) bool {
	if digitsOK && strings.ContainsAny(text, "0123456789") {
		return true
	}
	if hasPhrase(text, cues) {
		return true
	}
	for _, w := range words(text) {
		for _, c := range cues {
			if cw := words(c); len(cw) == 1 && len([]rune(cw[0])) >= 3 && strings.HasPrefix(w, cw[0]) {
				return true
			}
		}
	}
	return false
}

// mentionsAny reports whether the text refers to any of the names.
func mentionsAny(text string, names []string) bool {
	for _, n := range names {
		if n != "" && mentions(text, n) {
			return true
		}
	}
	return false
}

// mentions reports whether the text refers to name. Latin: a word of name
// (>= 3 letters) appears, or shares a 5-letter stem ("consult" ~
// "consultation"). Other scripts (Tamil): a word starts with a whole word of
// the name ("சுத்தம்" ~ "சுத்தம்பண்ண"). Rune-based: a byte-prefix comparison
// made unrelated Tamil words "match" in a live run.
func mentions(text, name string) bool {
	tw := words(text)
	for _, w := range words(name) {
		wr := []rune(w)
		if len(wr) < 3 {
			continue
		}
		latin := wr[0] < 128
		for _, t := range tw {
			tr := []rune(t)
			switch {
			case t == w:
				return true
			case latin && len(tr) >= 5 && len(wr) >= 5 && string(tr[:5]) == string(wr[:5]):
				return true
			case !latin && len(tr) > len(wr) && strings.HasPrefix(t, w):
				return true
			}
		}
	}
	return false
}
