package dialog

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Parsed holds what rules found in an utterance. Rules are grounded by
// construction and override the LLM for these fields.
type Parsed struct {
	Day    string // nlu day token: today|tomorrow|day_after_tomorrow|monday..|YYYY-MM-DD (year filled by caller)
	Time   string // HH:MM or morning|afternoon|evening
	Intent string // cancel|reschedule|"" (only when keywords are unambiguous)
	FAQ    string // faq id
}

var (
	enWeekdays = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}
	enMonths   = map[string]int{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12}

	reClock    = regexp.MustCompile(`\b(\d{1,2})(?:[:.](\d{2}))?\s*(a\.?m\.?|p\.?m\.?)?(?:\s*o'?clock)?\b`)
	reHalfPast = regexp.MustCompile(`\bhalf past (\d{1,2}|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve)\b`)
	reWordHour = regexp.MustCompile(`\b(one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve)(?: (thirty|fifteen|forty five|forty-five))?\b`)
	reWordAmPm = regexp.MustCompile(`\b(one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve) ?(am|pm|a\.m\.|p\.m\.)`)
	reDayNum   = regexp.MustCompile(`\b(\d{1,2})(?:st|nd|rd|th)?(?: of)? (jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\b|\b(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]* (\d{1,2})(?:st|nd|rd|th)?\b`)
	reTheNth   = regexp.MustCompile(`\bthe (\d{1,2})(?:st|nd|rd|th)\b`)

	enWordNum = map[string]int{"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12}

	// FAQ topics in priority order (review #9): the specific topic wins over
	// the generic "how much"/"open" words ("how much is parking?" -> parking).
	enFAQ = []faqTopic{
		{"parking", []string{"park", "parking"}},
		{"insurance", []string{"insurance", "insured", "claim"}},
		{"payment", []string{"pay", "payment", "upi", "card", "cash", "gpay"}},
		{"doctors", []string{"which doctor", "which doctors", "who are the doctors", "who is the doctor", "what doctors", "doctors do you have"}},
		{"services", []string{"what services", "which services", "services do you", "what treatments", "what do you offer"}},
		{"address", []string{"address", "where are you", "location", "located", "directions"}},
		{"hours", []string{"timings", "timing", "open", "close", "closing", "hours", "what time do you", "clinic time", "clinic hours", "working hours"}},
		{"fees", []string{"fee", "fees", "cost", "price", "charge", "how much"}},
	}
)

type faqTopic struct {
	id  string
	kws []string
}

// ParseEN extracts day, time, unambiguous intents and FAQ topics from English text.
// month/day dates are returned as "MM-DD"; the manager fills the year.
func ParseEN(text string) Parsed {
	t := " " + strings.ToLower(text) + " "
	var p Parsed

	// Day
	switch {
	case strings.Contains(t, "day after tomorrow"):
		p.Day = "day_after_tomorrow"
	case strings.Contains(t, "tomorrow"):
		p.Day = "tomorrow"
	case strings.Contains(t, "today") || strings.Contains(t, "tonight"):
		p.Day = "today"
	default:
		for _, d := range enWeekdays {
			if hasPhrase(t, []string{d}) {
				p.Day = d
				break
			}
		}
		if p.Day == "" {
			if m := reDayNum.FindStringSubmatch(t); m != nil {
				if m[1] != "" {
					p.Day = mmdd(enMonths[m[2]], m[1])
				} else {
					p.Day = mmdd(enMonths[m[3]], m[4])
				}
			} else if m := reTheNth.FindStringSubmatch(t); m != nil {
				p.Day = "DD-" + m[1]
			}
		}
	}

	// Time: explicit clock first, then words, then part of day.
	part := ""
	switch {
	case hasPhrase(t, []string{"morning"}):
		part = "morning"
	case hasPhrase(t, []string{"afternoon"}):
		part = "afternoon"
	case hasPhrase(t, []string{"evening", "night"}):
		part = "evening"
	}
	clean := reTheNth.ReplaceAllString(reDayNum.ReplaceAllString(t, " "), " ") // don't read "the 5th" as 5 o'clock
	if hasPhrase(t, []string{"noon"}) {
		p.Time = "12:00"
	} else if m := reHalfPast.FindStringSubmatch(clean); m != nil {
		p.Time = clock(num(m[1]), 30, "", part)
	} else if m := reClock.FindStringSubmatch(clean); m != nil && looksLikeTime(clean, m) {
		h, _ := strconv.Atoi(m[1])
		mi := 0
		if m[2] != "" {
			mi, _ = strconv.Atoi(m[2])
		}
		p.Time = clock(h, mi, m[3], part)
	} else if m := reWordAmPm.FindStringSubmatch(clean); m != nil {
		p.Time = clock(enWordNum[m[1]], 0, m[2], part)
	} else if m := reWordHour.FindStringSubmatch(clean); m != nil && (part != "" || strings.Contains(clean, "at "+m[1])) {
		mi := 0
		switch m[2] {
		case "thirty":
			mi = 30
		case "fifteen":
			mi = 15
		case "forty five", "forty-five":
			mi = 45
		}
		p.Time = clock(enWordNum[m[1]], mi, "", part)
	}
	if p.Time == "" {
		p.Time = part
	}

	// Unambiguous intents.
	switch {
	case hasPhrase(t, []string{"cancel", "call off"}):
		p.Intent = "cancel"
	case hasPhrase(t, []string{"reschedule", "postpone", "prepone", "move my", "move the", "move her", "move his", "move it", "change my appointment", "shift my", "shift the"}) ||
		(strings.Contains(t, "move") && strings.Contains(t, "appointment")) || (strings.Contains(t, "move") && hasPhrase(t, []string{"cleaning", "consultation", "review"})):
		p.Intent = "reschedule"
	}

	// FAQ topics.
	for _, f := range enFAQ {
		if hasPhrase(t, f.kws) {
			p.FAQ = f.id
			break
		}
	}
	return p
}

func mmdd(month int, day string) string {
	d, _ := strconv.Atoi(day)
	return fmt.Sprintf("%02d-%02d", month, d)
}

func num(s string) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return enWordNum[s]
}

// looksLikeTime avoids reading ages or counts as times: needs am/pm, a colon,
// "o'clock", "at N", or a part of day nearby.
func looksLikeTime(t string, m []string) bool {
	if m[3] != "" || m[2] != "" || strings.Contains(m[0], "clock") {
		return true
	}
	return strings.Contains(t, "at "+m[1]) || hasPhrase(t, []string{"morning", "afternoon", "evening", "night"})
}

// clock builds HH:MM, inferring am/pm for a clinic (1–7 without a marker = pm).
func clock(h, m int, ampm, part string) string {
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return ""
	}
	ampm = strings.ReplaceAll(ampm, ".", "")
	switch {
	case ampm == "pm" && h < 12:
		h += 12
	case ampm == "am" && h == 12:
		h = 0
	case ampm == "" && h < 12 && (part == "afternoon" || part == "evening"):
		h += 12
	case ampm == "" && part == "" && h >= 1 && h <= 7:
		h += 12
	}
	return fmt.Sprintf("%02d:%02d", h, m)
}
