// Package nlg renders the agent's spoken replies from reviewed templates
// (D-024). Code fills slots; the LLM never writes facts.
package nlg

import (
	"fmt"
	"math/rand"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// EN renders English replies. Variants rotate so speech doesn't feel robotic.
type EN struct {
	rnd *rand.Rand
}

// NewEN returns an English renderer.
func NewEN(seed int64) *EN { return &EN{rnd: rand.New(rand.NewSource(seed))} }

func (e *EN) pick(v ...string) string { return v[e.rnd.Intn(len(v))] }

// Time speaks a clock time naturally: "10 in the morning", "5:30 in the evening".
func Time(t time.Time) string {
	h, m := t.Hour(), t.Minute()
	part := "in the morning"
	switch {
	case h == 12 && m == 0:
		return "12 noon"
	case h >= 12 && h < 16:
		part = "in the afternoon"
	case h >= 16:
		part = "in the evening"
	}
	h12 := h % 12
	if h12 == 0 {
		h12 = 12
	}
	if m == 0 {
		return fmt.Sprintf("%d %s", h12, part)
	}
	return fmt.Sprintf("%d:%02d %s", h12, m, part)
}

// Day speaks a date relative to now: "today", "tomorrow", "Monday the 7th".
func Day(d, now time.Time) string {
	dy, dm, dd := d.Date()
	ny, nm, nd := now.Date()
	day := time.Date(dy, dm, dd, 0, 0, 0, 0, time.UTC)
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, time.UTC)
	switch int(day.Sub(today).Hours() / 24) {
	case 0:
		return "today"
	case 1:
		return "tomorrow"
	}
	s := fmt.Sprintf("%s the %s", d.Weekday(), ordinal(dd))
	if dm != nm {
		s += " of " + dm.String()
	}
	return s
}

func ordinal(n int) string {
	suf := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suf = "st"
		case 2:
			suf = "nd"
		case 3:
			suf = "rd"
		}
	}
	return fmt.Sprintf("%d%s", n, suf)
}

// List joins items as "a, b or c".
func List(items []string, conj string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " " + conj + " " + items[len(items)-1]
}

func (e *EN) AskHowHelp() string {
	return e.pick("How can I help you today?", "What can I do for you?")
}
func (e *EN) AskService(services []string) string {
	return e.pick("Sure. Which service do you need? We offer "+List(services, "or")+".",
		"Of course. Is it for "+List(services, "or")+"?")
}
func (e *EN) AskDay() string {
	return e.pick("Which day would you like to come in?", "What day works for you?")
}
func (e *EN) Offer(day string, times []string, doctor string) string {
	who := ""
	if doctor != "" {
		who = " with " + doctor
	}
	return e.pick(
		fmt.Sprintf("%s%s, I have %s. Which time suits you?", capFirst(day), who, List(times, "or")),
		fmt.Sprintf("%s%s is free at %s. Which would you like?", capFirst(day), who, List(times, "or")))
}

// SlotFree answers "is 9 free?" before moving on.
func (e *EN) SlotFree(day, t, doctor string) string {
	who := ""
	if doctor != "" {
		who = " with " + doctor
	}
	return fmt.Sprintf("Yes, %s at %s%s is free.", day, t, who)
}

// AskPick re-asks briefly instead of repeating the whole offer.
func (e *EN) AskPick(times []string) string {
	return e.pick("Sure. Which of those works for you: "+List(times, "or")+"?", "No problem. Would "+List(times, "or")+" suit you?")
}

func (e *EN) NoneThatDay(day, next string, times []string) string {
	return fmt.Sprintf("Sorry, there's nothing free %s. The next available day is %s, at %s. Would one of those work?", day, next, List(times, "or"))
}
func (e *EN) NoneSoon() string {
	return "Sorry, we're fully booked for the next two weeks. I can ask one of our staff to call you if a slot opens up. What should I note down?"
}
func (e *EN) TimeTaken(t string, times []string) string {
	return fmt.Sprintf("%s isn't available. The nearest times are %s. Which would you like?", capFirst(t), List(times, "or"))
}
func (e *EN) AskPatient() string {
	return e.pick("Who is the appointment for? Please tell me the patient's name.", "May I have the patient's name, please?")
}
func (e *EN) ReadBack(service, doctor, day, t, patient string) string {
	return fmt.Sprintf("Just to confirm: %s with %s, %s at %s, for %s. Shall I book it?", service, doctor, day, t, patient)
}
func (e *EN) Booked(day, t string) string {
	return e.pick(fmt.Sprintf("Done. You're booked for %s at %s. Is there anything else?", day, t),
		fmt.Sprintf("All set for %s at %s. Anything else I can help with?", day, t))
}
func (e *EN) WhatToChange() string {
	return "No problem. What would you like to change: the day, the time, or the name?"
}
func (e *EN) NoAppointments() string {
	return "I can't find any upcoming appointments for this number. Would you like to book one?"
}
func (e *EN) YourAppointments(items []string) string {
	return "You have " + List(items, "and") + ". Is there anything you'd like to change?"
}
func (e *EN) WhichAppointment(items []string) string {
	return "You have " + List(items, "and") + ". Which one do you mean?"
}
func (e *EN) ConfirmCancel(desc string) string {
	return fmt.Sprintf("You'd like to cancel %s. Is that right?", desc)
}
func (e *EN) Cancelled() string {
	return "That appointment is cancelled. Is there anything else?"
}
func (e *EN) ConfirmReschedule(from, service, doctor, day, t string) string {
	return fmt.Sprintf("Just to confirm: move %s to %s at %s, %s with %s. Shall I do that?", from, day, t, service, doctor)
}
func (e *EN) Rescheduled(day, t string) string {
	return fmt.Sprintf("Done. Your appointment is now %s at %s. Anything else?", day, t)
}
func (e *EN) RescheduleWhen() string {
	return "Sure. Which day would you like to move it to?"
}
func (e *EN) FAQ(answer string) string { return answer + " Anything else I can help you with?" }
func (e *EN) AskMessage() string {
	return "Of course. What would you like me to tell the doctor?"
}
func (e *EN) MessageTaken() string {
	return "Got it. I've noted that down and the doctor's team will call you back. Anything else?"
}
func (e *EN) OfferCallback() string {
	return "I'm sorry, I'm not able to help with that on this call. Would you like one of our staff to call you back?"
}
func (e *EN) AnonymousNotAllowed() string {
	return "For your security, I can only look up or change a booking when you call from the number it was made with. Would you like one of our staff to call you back?"
}
func (e *EN) AnythingElse() string {
	return e.pick("Anything else I can help you with?", "Is there anything else?")
}
func (e *EN) Emergency(number string) string {
	return fmt.Sprintf("This sounds urgent. Please call %s right now. I'm also alerting our doctor to call you back immediately.", number)
}
func (e *EN) NotUnderstood() string {
	return e.pick("Sorry, I didn't catch that. I can check availability, book, change or cancel an appointment, or answer questions about the clinic.",
		"Sorry, could you say that again?")
}
func (e *EN) Technical() string {
	return "Sorry, I'm having a technical problem. One of our staff will call you back shortly."
}
func (e *EN) Goodbye() string {
	return e.pick("Thank you for calling. Goodbye!", "Take care. Goodbye!")
}
func (e *EN) DoingNow() string   { return "Okay, doing that now." }
func (e *EN) NotDoneYet() string { return "Okay, I haven't done that yet." }
func (e *EN) AskYesNo() string   { return "Sorry, I didn't catch that. Shall I go ahead? Yes or no." }
func (e *EN) Pardon() string     { return "Sorry, I didn't get that. Could you say it again?" }

// capFirst upper-cases the first letter, skipping slot markers and punctuation.
func capFirst(s string) string {
	for i, r := range s {
		if unicode.IsLetter(r) {
			return s[:i] + string(unicode.ToUpper(r)) + s[i+utf8.RuneLen(r):]
		}
	}
	return s
}
