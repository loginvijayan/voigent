package nlg

// Tamil replies: CLAUDE DRAFT for internal testing only. Per D-024 §13.4 a
// native Tamil writer and a second native reviewer must rewrite/approve these
// before any demo. Colloquial spoken Tamil, written fully in Tamil script
// (loanwords transliterated) so the TTS can read every word.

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

func (e *TA) pick(v ...string) string { return v[e.rnd.Intn(len(v))] }

// Colloquial hour words (1–12).
var taHour = []string{"", "ஒன்று", "ரெண்டு", "மூணு", "நாலு", "அஞ்சு", "ஆறு", "ஏழு", "எட்டு", "ஒன்பது", "பத்து", "பதினொன்று", "பன்னிரண்டு"}

// taStem drops the final "ு" so suffixes join: அஞ்சு -> அஞ்ச (+ரை = அஞ்சரை).
func taStem(w string) string { return strings.TrimSuffix(w, "ு") }

// TimeTA speaks a clock time: "சாயங்காலம் அஞ்சரை மணிக்கு".
func TimeTA(t time.Time) string {
	h, m := t.Hour(), t.Minute()
	part := "காலை"
	switch {
	case h >= 12 && h < 16:
		part = "மதியம்"
	case h >= 16 && h < 19:
		part = "சாயங்காலம்"
	case h >= 19:
		part = "ராத்திரி"
	}
	h12 := h % 12
	if h12 == 0 {
		h12 = 12
	}
	w := taHour[h12]
	switch m {
	case 0:
	case 30:
		w = taStem(w) + "ரை" // அஞ்சரை, பத்தரை, ஒன்பதரை
	case 15:
		w = taStem(w) + "ே கால்" // அஞ்சே கால்
	case 45:
		w = taStem(w) + "ே முக்கால்" // அஞ்சே முக்கால்
	default:
		w = fmt.Sprintf("%s %s நிமிஷம்", w, taNumber(m))
	}
	return part + " " + w + " மணிக்கு"
}

var taWeekday = map[time.Weekday]string{
	time.Monday: "திங்கக்கிழமை", time.Tuesday: "செவ்வாய்க்கிழமை", time.Wednesday: "புதன்கிழமை",
	time.Thursday: "வியாழக்கிழமை", time.Friday: "வெள்ளிக்கிழமை", time.Saturday: "சனிக்கிழமை", time.Sunday: "ஞாயிற்றுக்கிழமை",
}

var taMonth = []string{"", "ஜனவரி", "பிப்ரவரி", "மார்ச்", "ஏப்ரல்", "மே", "ஜூன்", "ஜூலை", "ஆகஸ்ட்", "செப்டம்பர்", "அக்டோபர்", "நவம்பர்", "டிசம்பர்"}

// DayTA speaks a date relative to now: "நாளைக்கு", "வெள்ளிக்கிழமை".
func DayTA(d, now time.Time) string {
	dy, dm, dd := d.Date()
	ny, nm, nd := now.Date()
	diff := int(time.Date(dy, dm, dd, 0, 0, 0, 0, time.UTC).Sub(time.Date(ny, nm, nd, 0, 0, 0, 0, time.UTC)).Hours() / 24)
	switch diff {
	case 0:
		return "இன்னைக்கு"
	case 1:
		return "நாளைக்கு"
	case 2:
		return "நாளன்னைக்கு"
	}
	if diff < 7 {
		return taWeekday[d.Weekday()]
	}
	return fmt.Sprintf("%s, %s %s தேதி", taWeekday[d.Weekday()], taMonth[dm], taNumber(dd))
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

// ListTA joins items as "அ, ஆ, இல்லன்னா இ".
func ListTA(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + ", இல்லன்னா " + items[len(items)-1]
}

func (e *TA) AskHowHelp() string {
	return e.pick("சொல்லுங்க, நான் எப்படி உதவலாம்?", "சொல்லுங்க, என்ன வேணும்?")
}
func (e *TA) AskService(services []string) string {
	return "சரி. எந்த சேவை வேணும்? " + ListTA(services) + " இருக்கு."
}
func (e *TA) AskDay() string {
	return e.pick("எந்த நாள் வரணும்?", "எந்த நாள் வசதி?")
}
func (e *TA) Offer(day string, times []string, doctor string) string {
	who := ""
	if doctor != "" {
		who = " " + doctor + " கிட்ட"
	}
	return fmt.Sprintf("%s%s, %s ஃப்ரீயா இருக்கு. எது வசதி?", day, who, ListTA(times))
}
func (e *TA) NoneThatDay(day, next string, times []string) string {
	return fmt.Sprintf("%s ஃப்ரீ நேரம் இல்ல. அடுத்து %s, %s இருக்கு. எது சரியா இருக்கும்?", day, next, ListTA(times))
}
func (e *TA) NoneSoon() string {
	return "அடுத்த ரெண்டு வாரம் எல்லா நேரமும் புக் ஆயிடுச்சு. நேரம் கிடைச்சா எங்க ஸ்டாஃப் உங்கள கூப்பிடுவாங்க. என்ன குறிச்சுக்கணும்?"
}
func (e *TA) TimeTaken(t string, times []string) string {
	return fmt.Sprintf("%s ஃப்ரீ இல்ல. பக்கத்துல %s இருக்கு. எது வேணும்?", t, ListTA(times))
}
func (e *TA) AskPatient() string {
	return e.pick("அப்பாயின்ட்மென்ட் யாருக்கு? பேஷண்ட் பேரு சொல்லுங்க.", "பேஷண்ட் பேரு என்ன?")
}
func (e *TA) ReadBack(service, doctor, day, t, patient string) string {
	return fmt.Sprintf("சரி, ஒரு தடவை சொல்றேன். பேஷண்ட் %s. %s, %s. %s %s. புக் பண்ணட்டுமா?", patient, doctor, service, day, t)
}
func (e *TA) Booked(day, t string) string {
	return fmt.Sprintf("முடிஞ்சது. %s %s உங்க அப்பாயின்ட்மென்ட் புக் ஆயிடுச்சு. வேற ஏதாவது?", day, t)
}
func (e *TA) WhatToChange() string {
	return "சரி. எதை மாத்தணும்? நாளா, நேரமா, இல்ல பேரா?"
}
func (e *TA) NoAppointments() string {
	return "இந்த நம்பர்ல வரப்போற அப்பாயின்ட்மென்ட் எதுவும் இல்ல. ஒண்ணு புக் பண்ணட்டுமா?"
}
func (e *TA) YourAppointments(items []string) string {
	return "உங்களுக்கு " + ListTA(items) + " இருக்கு. ஏதாவது மாத்தணுமா?"
}
func (e *TA) WhichAppointment(items []string) string {
	return "உங்களுக்கு " + ListTA(items) + " இருக்கு. எதைச் சொல்றீங்க?"
}
func (e *TA) ConfirmCancel(desc string) string {
	return desc + ". இதை கேன்சல் பண்ணணும், சரியா?"
}
func (e *TA) Cancelled() string {
	return "அந்த அப்பாயின்ட்மென்ட் கேன்சல் ஆயிடுச்சு. வேற ஏதாவது?"
}
func (e *TA) ConfirmReschedule(from, service, doctor, day, t string) string {
	return fmt.Sprintf("சரி. %s. இதை %s %s, %s கிட்ட மாத்தட்டுமா?", from, day, t, doctor)
}
func (e *TA) Rescheduled(day, t string) string {
	return fmt.Sprintf("முடிஞ்சது. இப்போ உங்க அப்பாயின்ட்மென்ட் %s %s. வேற ஏதாவது?", day, t)
}
func (e *TA) RescheduleWhen() string {
	return "சரி. எந்த நாளுக்கு மாத்தணும்?"
}
func (e *TA) FAQ(answer string) string {
	return answer + " வேற ஏதாவது வேணுமா?"
}
func (e *TA) AskMessage() string {
	return "சரி. டாக்டர்கிட்ட என்ன சொல்லணும்?"
}
func (e *TA) MessageTaken() string {
	return "சரி, குறிச்சுக்கிட்டேன். டாக்டரோட டீம் உங்கள திரும்ப கூப்பிடுவாங்க. வேற ஏதாவது?"
}
func (e *TA) OfferCallback() string {
	return "மன்னிக்கணும், இதுக்கு இப்போ உதவ முடியல. எங்க ஸ்டாஃப் உங்கள திரும்ப கூப்பிடட்டுமா?"
}
func (e *TA) AnonymousNotAllowed() string {
	return "உங்க பாதுகாப்புக்காக, புக் பண்ண நம்பர்ல இருந்து கூப்பிட்டா மட்டும்தான் அப்பாயின்ட்மென்ட் பாக்கவோ மாத்தவோ முடியும். எங்க ஸ்டாஃப் உங்கள கூப்பிடட்டுமா?"
}
func (e *TA) AnythingElse() string {
	return e.pick("வேற ஏதாவது வேணுமா?", "வேற ஏதாவது?")
}
func (e *TA) Emergency(number string) string {
	return fmt.Sprintf("இது அவசரம் மாதிரி தெரியுது. உடனே %sக்கு கூப்பிடுங்க. எங்க டாக்டரையும் உடனே உங்கள கூப்பிடச் சொல்றேன்.", TASpeakNumber(number))
}
func (e *TA) NotUnderstood() string {
	return e.pick("மன்னிக்கணும், சரியா கேக்கல. ஃப்ரீ நேரம் பாக்க, அப்பாயின்ட்மென்ட் புக் பண்ண, மாத்த, கேன்சல் பண்ண, இல்ல கிளினிக் பத்தி கேக்க உதவ முடியும்.",
		"மன்னிக்கணும், இன்னொரு தடவை சொல்லுங்க.")
}
func (e *TA) Technical() string {
	return "மன்னிக்கணும், ஒரு டெக்னிக்கல் பிரச்சனை. எங்க ஸ்டாஃப் சீக்கிரம் உங்கள கூப்பிடுவாங்க."
}
func (e *TA) Goodbye() string {
	return "கூப்பிட்டதுக்கு நன்றி. வணக்கம்!"
}
func (e *TA) DoingNow() string   { return "சரி, இப்போ பண்றேன்." }
func (e *TA) NotDoneYet() string { return "சரி, இன்னும் பண்ணல." }
func (e *TA) AskYesNo() string {
	return "மன்னிக்கணும், சரியா கேக்கல. பண்ணட்டுமா? ஆமாவா, இல்லையா?"
}
