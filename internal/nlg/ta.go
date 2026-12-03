package nlg

// Tamil replies. The wording comes from the editable templates file
// (ta_templates.go, D-030: neutral polite spoken Tamil); this file only fills
// in the day, time, doctor and lists. Native review is still required before
// any demo (D-024 §13.4).

import (
	"fmt"
	"math/rand"
	"strings"
	"time"
)

// TA renders Tamil replies.
type TA struct{ rnd *rand.Rand }

// NewTA returns a Tamil renderer.
func NewTA(seed int64) *TA { return &TA{rnd: rand.New(rand.NewSource(seed))} }

// TimeTA speaks a clock time: "மாலை ஐந்தரை மணிக்கு".
func TimeTA(t time.Time) string {
	w := taT().Words
	h, m := t.Hour(), t.Minute()
	part := w.Morning
	switch {
	case h >= 12 && h < 16:
		part = w.Afternoon
	case h >= 16 && h < 19:
		part = w.Evening
	case h >= 19:
		part = w.Night
	}
	h12 := h % 12
	if h12 == 0 {
		h12 = 12
	}
	hw := w.Hours[h12-1]
	stem := strings.TrimSuffix(hw, "ு") // ஐந்து -> ஐந்த (+ரை = ஐந்தரை)
	switch m {
	case 0:
	case 30:
		hw = stem + w.Half
	case 15:
		hw = stem + w.QuarterPast
	case 45:
		hw = stem + w.QuarterTo
	default:
		hw = fmt.Sprintf("%s %s நிமிடம்", hw, taNumber(m))
	}
	return part + " " + hw + " " + w.At
}

var taMonth = []string{"", "ஜனவரி", "பிப்ரவரி", "மார்ச்", "ஏப்ரல்", "மே", "ஜூன்", "ஜூலை", "ஆகஸ்ட்", "செப்டம்பர்", "அக்டோபர்", "நவம்பர்", "டிசம்பர்"}

// DayTA speaks a date relative to now: "நாளை", "வெள்ளிக்கிழமை".
func DayTA(d, now time.Time) string {
	w := taT().Words
	dy, dm, dd := d.Date()
	ny, nm, nd := now.Date()
	diff := int(time.Date(dy, dm, dd, 0, 0, 0, 0, time.UTC).Sub(time.Date(ny, nm, nd, 0, 0, 0, 0, time.UTC)).Hours() / 24)
	switch diff {
	case 0:
		return w.Today
	case 1:
		return w.Tomorrow
	case 2:
		return w.DayAfter
	}
	wd := w.Weekdays[int(d.Weekday())]
	if diff < 7 {
		return wd
	}
	return fmt.Sprintf("%s, %s %s தேதி", wd, taMonth[dm], taNumber(dd))
}

var taOnes = []string{"பூஜ்ஜியம்", "ஒன்று", "இரண்டு", "மூன்று", "நான்கு", "ஐந்து", "ஆறு", "ஏழு", "எட்டு", "ஒன்பது", "பத்து",
	"பதினொன்று", "பன்னிரண்டு", "பதிமூன்று", "பதினான்கு", "பதினைந்து", "பதினாறு", "பதினேழு", "பதினெட்டு", "பத்தொன்பது"}
var taTens = map[int]string{20: "இருபது", 30: "முப்பது", 40: "நாற்பது", 50: "ஐம்பது"}
var taTensPrefix = map[int]string{20: "இருபத்தி", 30: "முப்பத்தி", 40: "நாற்பத்தி", 50: "ஐம்பத்தி"}

// taNumber spells 0–59 in Tamil words (dates, minutes).
func taNumber(n int) string {
	if n < 20 {
		return taOnes[n]
	}
	t := n / 10 * 10
	if n%10 == 0 {
		return taTens[t]
	}
	return taTensPrefix[t] + " " + taOnes[n%10]
}

// TASpeakNumber spells a phone/emergency number: 108 -> "நூற்றி எட்டு".
func TASpeakNumber(s string) string {
	if s == "108" {
		return "நூற்றியெட்டு"
	}
	if s == "112" {
		return "நூற்றிப்பன்னிரண்டு"
	}
	var out []string
	for _, r := range s {
		if r >= '0' && r <= '9' {
			out = append(out, taOnes[r-'0'])
		}
	}
	return strings.Join(out, " ")
}

// ListTA joins items as "அ, ஆ அல்லது இ".
func ListTA(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " " + taT().Words.Or + " " + items[len(items)-1]
}

type v = map[string]string

func (e *TA) AskHowHelp() string { return e.render("ask_how_help", nil) }
func (e *TA) AskService(services []string) string {
	return e.render("ask_service", v{"services": ListTA(services)})
}
func (e *TA) AskDay() string { return e.render("ask_day", nil) }
func (e *TA) Offer(day string, times []string, doctor string) string {
	if doctor != "" {
		return e.render("offer_doctor", v{"day": day, "doctor": doctor, "times": ListTA(times)})
	}
	return e.render("offer", v{"day": day, "times": ListTA(times)})
}
func (e *TA) NoneThatDay(day, next string, times []string) string {
	return e.render("none_that_day", v{"day": day, "next": next, "times": ListTA(times)})
}
func (e *TA) NoneSoon() string { return e.render("none_soon", nil) }
func (e *TA) TimeTaken(t string, times []string) string {
	return e.render("time_taken", v{"time": t, "times": ListTA(times)})
}
func (e *TA) SlotFree(day, t, doctor string) string {
	return e.render("slot_free", v{"day": day, "time": t, "doctor": doctor})
}
func (e *TA) AskPick(times []string) string { return e.render("ask_pick", v{"times": ListTA(times)}) }
func (e *TA) AskPatient() string            { return e.render("ask_patient", nil) }
func (e *TA) ReadBack(service, doctor, day, t, patient string) string {
	return e.render("read_back", v{"service": service, "doctor": doctor, "day": day, "time": t, "patient": patient})
}
func (e *TA) Booked(day, t string) string { return e.render("booked", v{"day": day, "time": t}) }
func (e *TA) WhatToChange() string        { return e.render("what_to_change", nil) }
func (e *TA) NoAppointments() string      { return e.render("no_appointments", nil) }
func (e *TA) YourAppointments(items []string) string {
	return e.render("your_appointments", v{"items": ListTA(items)})
}
func (e *TA) WhichAppointment(items []string) string {
	return e.render("which_appointment", v{"items": ListTA(items)})
}
func (e *TA) ConfirmCancel(desc string) string { return e.render("confirm_cancel", v{"desc": desc}) }
func (e *TA) Cancelled() string                { return e.render("cancelled", nil) }
func (e *TA) ConfirmReschedule(from, service, doctor, day, t string) string {
	return e.render("confirm_reschedule", v{"from": from, "service": service, "doctor": doctor, "day": day, "time": t})
}
func (e *TA) Rescheduled(day, t string) string {
	return e.render("rescheduled", v{"day": day, "time": t})
}
func (e *TA) RescheduleWhen() string      { return e.render("reschedule_when", nil) }
func (e *TA) FAQ(answer string) string    { return e.render("faq", v{"answer": answer}) }
func (e *TA) AskMessage() string          { return e.render("ask_message", nil) }
func (e *TA) MessageTaken() string        { return e.render("message_taken", nil) }
func (e *TA) OfferCallback() string       { return e.render("offer_callback", nil) }
func (e *TA) AnonymousNotAllowed() string { return e.render("anonymous", nil) }
func (e *TA) AnythingElse() string        { return e.render("anything_else", nil) }
func (e *TA) Emergency(number string) string {
	return e.render("emergency", v{"number": TASpeakNumber(number)})
}
func (e *TA) NotUnderstood() string { return e.render("not_understood", nil) }
func (e *TA) Technical() string     { return e.render("technical", nil) }
func (e *TA) Goodbye() string       { return e.render("goodbye", nil) }
func (e *TA) DoingNow() string      { return e.render("doing_now", nil) }
func (e *TA) NotDoneYet() string    { return e.render("not_done_yet", nil) }
func (e *TA) AskYesNo() string      { return e.render("ask_yes_no", nil) }
