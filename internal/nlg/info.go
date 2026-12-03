package nlg

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/voigent/voigent/internal/booking"
)

// Front-desk answers computed from clinic data (hours, fees, doctors, services).

var weekOrder = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
var enDay = map[string]string{"mon": "Monday", "tue": "Tuesday", "wed": "Wednesday", "thu": "Thursday", "fri": "Friday", "sat": "Saturday", "sun": "Sunday"}
var taDay = map[string]string{"mon": "திங்க", "tue": "செவ்வாய்", "wed": "புதன்", "thu": "வியாழன்", "fri": "வெள்ளி", "sat": "சனி", "sun": "ஞாயிறு"}

type dayGroup struct {
	from, to string
	windows  []booking.Window
}

func groupDays(b *booking.Business) []dayGroup {
	var out []dayGroup
	key := func(ws []booking.Window) string {
		var p []string
		for _, w := range ws {
			p = append(p, w.Start+"-"+w.End)
		}
		return strings.Join(p, ",")
	}
	for _, d := range weekOrder {
		ws := b.Hours[d]
		if n := len(out); n > 0 && key(out[n-1].windows) == key(ws) {
			out[n-1].to = d
			continue
		}
		out = append(out, dayGroup{from: d, to: d, windows: ws})
	}
	return out
}

func clockAt(hhmm string) time.Time {
	t, _ := time.Parse("15:04", hhmm)
	return time.Date(2000, 1, 1, t.Hour(), t.Minute(), 0, 0, time.UTC)
}

// HoursEN: "We're open Monday to Friday, 9 in the morning to 1 in the afternoon and 4 to 8 in the evening; ..."
func HoursEN(b *booking.Business) string {
	var parts []string
	for _, g := range groupDays(b) {
		days := enDay[g.from]
		if g.to != g.from {
			days += " to " + enDay[g.to]
		}
		if len(g.windows) == 0 {
			parts = append(parts, "closed on "+days)
			continue
		}
		var ws []string
		for _, w := range g.windows {
			ws = append(ws, Time(clockAt(w.Start))+" to "+Time(clockAt(w.End)))
		}
		parts = append(parts, days+", "+List(ws, "and"))
	}
	return "We're open " + strings.Join(parts, "; ") + "."
}

// HoursTA: Tamil opening hours.
func HoursTA(b *booking.Business) string {
	var parts []string
	for _, g := range groupDays(b) {
		days := taDay[g.from]
		if g.to != g.from {
			days += " முதல் " + taDay[g.to] + " வரை"
		}
		if len(g.windows) == 0 {
			parts = append(parts, days+" விடுமுறை")
			continue
		}
		var ws []string
		for _, w := range g.windows {
			ws = append(ws, bareTA(clockAt(w.Start))+" முதல் "+bareTA(clockAt(w.End))+" வரை")
		}
		parts = append(parts, days+", "+strings.Join(ws, ", "))
	}
	return "கிளினிக் நேரம்: " + strings.Join(parts, ". ") + "."
}

func bareTA(t time.Time) string { return strings.TrimSuffix(TimeTA(t), " "+taT().Words.At) }

func rupees(price string) (int, bool) {
	f := strings.Fields(price)
	if len(f) == 0 {
		return 0, false
	}
	n, err := strconv.Atoi(f[0])
	return n, err == nil
}

// FeesEN: "A dental consultation is 500 rupees, ..."
func FeesEN(b *booking.Business) string {
	var parts []string
	for _, s := range b.Services {
		if s.Price != "" {
			parts = append(parts, fmt.Sprintf("%s is %s", strings.ToLower(s.Name), s.Price))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return capFirst(List(parts, "and")) + "."
}

// FeesTA: Tamil fees with spoken numbers.
func FeesTA(b *booking.Business) string {
	var parts []string
	for _, s := range b.Services {
		n, ok := rupees(s.Price)
		if !ok || s.NameTA == "" {
			return ""
		}
		parts = append(parts, s.NameTA+" "+TARupees(n))
	}
	return strings.Join(parts, ", ") + "."
}

// DoctorsEN / DoctorsTA / ServicesEN / ServicesTA.
func DoctorsEN(b *booking.Business) string {
	var p []string
	for _, s := range b.Staff {
		p = append(p, fmt.Sprintf("%s, our %s", s.Name, strings.ToLower(s.Role)))
	}
	return "We have " + List(p, "and") + "."
}
func DoctorsTA(b *booking.Business) string {
	var p []string
	for _, s := range b.Staff {
		if s.NameTA == "" {
			return ""
		}
		p = append(p, s.NameTA)
	}
	return "எங்களிடம் " + strings.Join(p, ", ") + " இருக்கிறார்கள்."
}
func ServicesEN(b *booking.Business) string {
	var p []string
	for _, s := range b.Services {
		p = append(p, strings.ToLower(s.Name))
	}
	return "We offer " + List(p, "and") + "."
}
func ServicesTA(b *booking.Business) string {
	var p []string
	for _, s := range b.Services {
		if s.NameTA == "" {
			return ""
		}
		p = append(p, s.NameTA)
	}
	return "நாங்கள் " + strings.Join(p, ", ") + " செய்கிறோம்."
}

var taHundreds = []string{"", "நூறு", "இருநூறு", "முந்நூறு", "நானூறு", "ஐநூறு", "அறுநூறு", "எழுநூறு", "எண்ணூறு", "தொள்ளாயிரம்"}
var taHundredsPrefix = []string{"", "நூற்றி", "இருநூற்றி", "முந்நூற்றி", "நானூற்றி", "ஐநூற்றி", "அறுநூற்றி", "எழுநூற்றி", "எண்ணூற்றி", "தொள்ளாயிரத்து"}
var taThousands = []string{"", "ஆயிரம்", "இரண்டாயிரம்", "மூவாயிரம்", "நான்காயிரம்", "ஐந்தாயிரம்", "ஆறாயிரம்", "ஏழாயிரம்", "எட்டாயிரம்", "ஒன்பதாயிரம்"}
var taThousandsPrefix = []string{"", "ஆயிரத்து", "இரண்டாயிரத்து", "மூவாயிரத்து", "நான்காயிரத்து", "ஐந்தாயிரத்து", "ஆறாயிரத்து", "ஏழாயிரத்து", "எட்டாயிரத்து", "ஒன்பதாயிரத்து"}

// TARupees speaks an amount up to 9,999: 1500 -> "ஆயிரத்து ஐநூறு ரூபாய்".
func TARupees(n int) string {
	if n <= 0 || n > 9999 {
		return fmt.Sprintf("%d ரூபாய்", n)
	}
	th, h, rest := n/1000, n%1000/100, n%100
	var p []string
	if th > 0 {
		if h == 0 && rest == 0 {
			p = append(p, taThousands[th])
		} else {
			p = append(p, taThousandsPrefix[th])
		}
	}
	if h > 0 {
		if rest == 0 {
			p = append(p, taHundreds[h])
		} else {
			p = append(p, taHundredsPrefix[h])
		}
	}
	if rest > 0 {
		p = append(p, taNumber(rest%60)) // prices are in hundreds in practice
	}
	return strings.Join(p, " ") + " ரூபாய்"
}
