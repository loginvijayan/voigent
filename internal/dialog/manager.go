// Package dialog is the code-side conversation manager (D-024): the LLM only
// extracts intent and slots; this package decides, runs the booking engine,
// enforces the safety rules, and renders replies from reviewed templates.
package dialog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/voigent/voigent/internal/booking"
	"github.com/voigent/voigent/internal/callback"
	"github.com/voigent/voigent/internal/clips"
	"github.com/voigent/voigent/internal/customer"
	"github.com/voigent/voigent/internal/nlg"
	"github.com/voigent/voigent/internal/nlu"
)

// Deps are shared across conversations.
type Deps struct {
	Engine          *booking.Engine
	Customers       customer.Store
	Callbacks       *callback.Queue
	NLU             nlu.Extractor
	EmergencyNumber string
	Log             *slog.Logger
	// GraceCommit (voice mode): a "yes" at a confirmation returns a "doing
	// that now" line; the caller must then call FinishCommit or AbortCommit.
	GraceCommit bool
}

type awaiting int

const (
	awNothing awaiting = iota
	awService
	awDay
	awTime
	awPatient
	awConfirmBook
	awChange
	awPickAppt
	awConfirmCancel
	awConfirmResched
	awMessage
	awGrace         // "yes" heard; commit pending the grace window (D-027 R2)
	awOfferCallback // offered a staff callback; waiting for yes/no
)

type task int

const (
	taskNone task = iota
	taskBook
	taskReschedule
	taskCancel
)

type state struct {
	task     task
	service  string
	doctor   string
	day      time.Time
	timePref string // HH:MM or morning|afternoon|evening
	patient  string
	offered  []booking.Slot
	chosen   *booking.Slot
	target   *booking.Appointment
	choices  []booking.Appointment
	asking   bool // this turn asked about availability
	matched  bool // this turn's explicit time matched a free slot ("is 9 free?" -> "yes, 9 is free")
	awaiting awaiting
	misses   int
}

// Manager runs one conversation.
type Manager struct {
	LastPath  string // "rule" or "llm" for the last turn (latency reporting)
	version   int    // bumps on every decided turn (speculation and late "yes" checks)
	spokeOver bool   // the caller's words overlapped the agent's speech
	graceFrom awaiting
	pre       *nlu.Result
	afterDone bool // a task just finished ("Anything else?")
	anon      bool // withheld caller ID: no lookup/change of existing bookings
	ended     bool // the caller closed the conversation

	d       Deps
	lang    *Lang
	profile customer.Profile
	st      state
	last    string // last thing the agent said (context for the NLU)
}

// New starts a conversation with a caller.
func New(ctx context.Context, d Deps, lang *Lang, phone string) (*Manager, error) {
	if customer.IsAnonymous(phone) {
		// Withheld number: never share a profile or bookings between callers (review #5).
		p := customer.Profile{BusinessID: d.Engine.Business().ID, Phone: customer.AnonymousKey(), FirstSeen: d.Engine.Now()}
		return &Manager{d: d, lang: lang, profile: p, anon: true}, nil
	}
	p, err := customer.Touch(ctx, d.Customers, d.Engine.Business().ID, phone, d.Engine.Now())
	if err != nil {
		return nil, err
	}
	return &Manager{d: d, lang: lang, profile: p}, nil
}

// EndHint tells the endpointer how long to wait for silence (D-027 R2).
type EndHint int

const (
	HintNormal  EndHint = iota // names, free answers: 0.8 s
	HintQuick                  // slot picks, non-commit choices: 0.35 s if the partial is complete
	HintConfirm                // read-back: >= 0.8 s plus the grace window
)

// EndHint reports the end-of-turn class for what the agent is waiting for.
func (m *Manager) EndHint() EndHint {
	switch m.st.awaiting {
	case awTime, awPickAppt, awService:
		return HintQuick
	case awConfirmBook, awConfirmCancel, awConfirmResched, awGrace:
		return HintConfirm
	}
	return HintNormal
}

// Normalize applies the language's recogniser clean-up (Tanglish loanwords).
func (m *Manager) Normalize(text string) string {
	if m.lang.Normalize != nil {
		return m.lang.Normalize(text)
	}
	return text
}

// Lang returns the conversation's language pack (turn-taking cues).
func (m *Manager) Lang() *Lang { return m.lang }

// LastPrompt is the agent's last reply (context for speculative NLU).
func (m *Manager) LastPrompt() string { return m.last }

// Version changes whenever a turn changes the dialogue state.
func (m *Manager) Version() int { return m.version }

// SetSpokeOver marks that the next utterance overlapped the agent's speech.
func (m *Manager) SetSpokeOver(v bool) { m.spokeOver = v }

// InGrace reports whether a commit is waiting for its grace window.
func (m *Manager) InGrace() bool { return m.st.awaiting == awGrace }

// FinishCommit performs the pending commit after the grace window.
func (m *Manager) FinishCommit(ctx context.Context) string {
	if m.st.awaiting != awGrace {
		return ""
	}
	m.st.awaiting = m.graceFrom
	reply := m.commit(ctx)
	m.version++
	m.last = clips.Strip(reply)
	return reply
}

// abortThen reports that nothing was committed and handles what the caller said.
func (m *Manager) abortThen(ctx context.Context, text string) string {
	m.version++
	rest := m.turn(ctx, text)
	if m.st.awaiting == awGrace { // "yes yes": still a confirmation, keep the pending commit (review #2)
		return rest
	}
	if strings.Contains(clips.Strip(rest), "Shall I") || rest == "" {
		return m.lang.Phrases.NotDoneYet() + " " + rest
	}
	return m.lang.Phrases.NotDoneYet() + " " + m.lang.Phrases.WhatToChange()
}

// changesSomething: "yes, but make it Friday" is a change, never a commit.
func (m *Manager) changesSomething(text string) bool {
	if hasPhrase(text, []string{"but", "instead", "actually"}) {
		return true
	}
	if m.lang.Parse != nil {
		p := m.lang.Parse(text)
		return p.Day != "" || p.Time != ""
	}
	return false
}

// NeedsLLM reports whether this utterance would call the LLM in the current state.
func (m *Manager) NeedsLLM(text string) bool {
	if m.lang.isEmergency(text) {
		return false
	}
	switch m.st.awaiting {
	case awConfirmBook, awConfirmCancel, awConfirmResched, awGrace, awMessage:
		if m.st.awaiting == awMessage || m.lang.isYes(text) {
			return false
		}
	}
	var p Parsed
	if m.lang.Parse != nil {
		p = m.lang.Parse(text)
	}
	_, ok := m.ruleOnly(text, p)
	return !ok
}

// Turn handles one caller utterance and returns the reply text.
func (m *Manager) Turn(ctx context.Context, text string) string {
	return clips.Strip(m.TurnSpeech(ctx, text))
}

// TurnSpeech returns the reply with slot markers for audio stitching (D-025).
// An empty reply means the turn was cancelled and nothing changed.
func (m *Manager) TurnSpeech(ctx context.Context, text string) string {
	return m.TurnSpeechWith(ctx, text, nil, 0)
}

// TurnSpeechWith reuses a speculative NLU result computed for exactly this
// text at state version ver (D-027 R3). Commits never use speculation: they
// are decided by code from the final text.
func (m *Manager) TurnSpeechWith(ctx context.Context, text string, pre *nlu.Result, ver int) string {
	text = m.Normalize(text)
	if pre != nil && ver == m.version {
		m.pre = pre
	}
	reply := m.turn(ctx, strings.TrimSpace(text))
	m.pre, m.spokeOver = nil, false
	if reply != "" {
		m.version++
		m.last = clips.Strip(reply)
	}
	return reply
}

func (m *Manager) turn(ctx context.Context, text string) string {
	ph := m.lang.Phrases
	m.LastPath = "rule" // code-only unless the LLM is called below
	if text == "" {
		return ph.NotUnderstood()
	}

	// Safety first, deterministic, before any LLM call (CA-N3).
	if m.lang.isEmergency(text) {
		m.d.Callbacks.Add(callback.Task{Phone: m.profile.Phone, Reason: "emergency", Text: text, Urgent: true, Lang: m.lang.Code})
		m.st = state{}
		return ph.Emergency(m.d.EmergencyNumber)
	}

	// Closing ("no thanks", "that's all", "bye") ends the call when nothing is pending.
	idle := m.st.task == taskNone && (m.st.awaiting == awNothing || m.st.awaiting == awOfferCallback)
	// When we asked for a message, only a bare closing ("no thanks") ends the
	// call; anything longer is the message itself (review #4).
	if m.st.awaiting == awMessage && len(words(text)) <= 3 && hasPhrase(text, m.lang.Closings) {
		m.st, m.ended = state{}, true
		return ph.Goodbye()
	}
	if idle && (hasPhrase(text, m.lang.Closings) || (m.afterDone && m.lang.isNo(text) && len(words(text)) <= 4)) {
		m.st, m.afterDone, m.ended = state{}, false, true
		return ph.Goodbye()
	}
	m.afterDone = false

	// Confirmations are decided in code from the caller's own words.
	switch m.st.awaiting {
	case awOfferCallback:
		if m.lang.isYes(text) {
			m.st = state{awaiting: awMessage}
			return ph.AskMessage()
		}
		if m.lang.isNo(text) {
			m.st = state{}
			return m.done(ph.AnythingElse())
		}
		m.st.awaiting = awNothing // they asked something else: handle it below
	case awConfirmBook, awConfirmCancel, awConfirmResched:
		if m.lang.isYes(text) && !m.changesSomething(text) {
			if m.spokeOver { // speech during a read-back never commits (D-027 R5)
				return ph.AskYesNo()
			}
			if m.d.GraceCommit {
				m.graceFrom, m.st.awaiting = m.st.awaiting, awGrace
				return ph.DoingNow()
			}
			return m.commit(ctx)
		}
		if !m.lang.isNo(text) && !m.changesSomething(text) && !hasPhrase(text, m.lang.NameCues) {
			return ph.AskYesNo() // unclear answer at a read-back: ask again, change nothing
		}
	case awGrace:
		// Speech resumed inside the grace window: nothing was committed.
		m.st.awaiting = m.graceFrom
		return m.abortThen(ctx, text)
	case awMessage:
		m.d.Callbacks.Add(callback.Task{Phone: m.profile.Phone, Reason: "message", Text: text, Lang: m.lang.Code})
		m.st = state{}
		return m.done(ph.MessageTaken())
	}

	// Rule-only fast path (D-027): skip the LLM when rules fully cover the answer.
	var r nlu.Result
	var err error
	var parsed Parsed
	if m.lang.Parse != nil {
		parsed = m.lang.Parse(text)
	}
	if rr, ok := m.ruleOnly(text, parsed); ok {
		r, m.LastPath = rr, "rule"
	} else if m.pre != nil {
		r, m.LastPath = *m.pre, "llm-speculative"
	} else {
		r, err = m.d.NLU.Extract(ctx, m.last, text)
		m.LastPath = "llm"
	}
	if err != nil && ctx.Err() != nil {
		return "" // cancelled by barge-in (R6): no side effects
	}
	if err != nil {
		m.d.Log.Error("nlu.failed", "err", err)
		m.d.Callbacks.Add(callback.Task{Phone: m.profile.Phone, Reason: "technical: " + err.Error(), Text: text, Lang: m.lang.Code})
		return ph.Technical()
	}
	// Rules win for dates, times, cancel/reschedule and FAQ topics (grounded by construction).
	if m.lang.Parse != nil {
		p := parsed
		if p.Day != "" {
			r.Day = p.Day
		}
		if p.Time != "" {
			r.Time = p.Time
		}
		if p.Intent != "" {
			r.Intent = p.Intent
		}
		if m.st.task == taskNone && hasPhrase(text, m.lang.Availability) && r.Intent != nlu.IntentCancel && r.Intent != nlu.IntentReschedule {
			r.Intent = nlu.IntentAvailability
		}
		// "ஒம்போது மணிக்கு appointment இருக்குதா?" asks about a free slot, not
		// the caller's bookings (founder test 2026-12-03).
		if r.Intent == nlu.IntentMyAppts && (p.Time != "" || p.Day != "") && p.Intent == "" {
			r.Intent = nlu.IntentAvailability
		}
		// A clear FAQ topic wins over the model's label (it said "human" for
		// "which doctors do you have?" in a live run) unless the sentence also
		// carries booking details or an explicit cancel/reschedule.
		if p.FAQ != "" && m.st.awaiting != awPatient && p.Day == "" && p.Time == "" && p.Intent == "" {
			r.Intent, r.FAQ = nlu.IntentFAQ, p.FAQ
		}
	}
	if b, err := json.Marshal(r); err == nil {
		m.d.Log.Info("nlu.action", "awaiting", m.st.awaiting, "action", string(b)) // regression/eval set (CA)
	}

	// A "no" at a confirmation means: something needs changing.
	if (m.st.awaiting == awConfirmBook || m.st.awaiting == awConfirmResched) && (m.lang.isNo(text) || r.Intent == nlu.IntentNo) {
		if !m.mergeSlotsP(r, text, parsed) {
			m.st.awaiting = awChange
			return ph.WhatToChange()
		}
		return m.advance(ctx)
	}
	if m.st.awaiting == awConfirmCancel && (m.lang.isNo(text) || r.Intent == nlu.IntentNo) {
		m.st = state{}
		return ph.AskHowHelp()
	}

	// During a booking, "make it Friday instead" changes *this* booking; the
	// model's reschedule/cancel labels only count when rules say so explicitly.
	if m.st.task == taskBook && m.LastPath != "rule" && (r.Intent == nlu.IntentReschedule || r.Intent == nlu.IntentCancel) && parsed.Intent == "" {
		r.Intent = nlu.IntentProvideInfo
	}

	switch r.Intent {
	case nlu.IntentGoodbye:
		if m.st.task == taskNone {
			m.st, m.ended = state{}, true
			return ph.Goodbye()
		}
	case nlu.IntentFAQ:
		if ans := m.faq(r.FAQ); ans != "" {
			return m.done(ph.FAQ(ans))
		}
		m.st = state{awaiting: awOfferCallback} // a front desk offers, never assumes
		return ph.OfferCallback()
	case nlu.IntentAvailability:
		if m.st.task != taskBook { // asked mid-booking ("is 7 free?"): keep what we have
			m.st = state{task: taskBook}
		}
		m.mergeSlotsP(r, text, parsed)
		if m.st.service == "" && len(m.d.Engine.Business().Services) > 0 {
			m.st.service = m.d.Engine.Business().Services[0].ID // default: first service (consultation)
		}
		if m.st.day.IsZero() {
			m.st.day, _ = m.resolveDay("today") // advance() searches forward for the next free day
		}
		return m.advance(ctx)
	case nlu.IntentMessage, nlu.IntentHuman:
		if !hasPhrase(text, m.lang.MessageCues) {
			// The small model over-uses "message"; only an explicit request counts.
			r.Intent = nlu.IntentOther
			break
		}
		if strings.TrimSpace(r.Message) != "" && len(words(text)) > 6 {
			// Store the caller's own words, never the model's paraphrase.
			m.d.Callbacks.Add(callback.Task{Phone: m.profile.Phone, Reason: "message", Text: text, Lang: m.lang.Code})
			m.st = state{}
			return m.done(ph.MessageTaken())
		}
		m.st = state{awaiting: awMessage}
		return ph.AskMessage()
	case nlu.IntentMyAppts:
		return m.listAppointments(ctx)
	case nlu.IntentCancel:
		m.st = state{task: taskCancel}
		return m.pickAppointment(ctx, r, text)
	case nlu.IntentReschedule:
		m.st = state{task: taskReschedule}
		m.mergeSlotsP(r, text, parsed)
		return m.pickAppointment(ctx, r, text)
	case nlu.IntentBook:
		// Mid-task answers ("10 in the morning") often come back as "book";
		// only start a new booking when nothing else is in progress.
		if m.st.task == taskNone || (m.st.task != taskBook && m.st.awaiting == awNothing) {
			m.st = state{task: taskBook}
		}
	}

	if m.st.awaiting == awPickAppt {
		return m.pickAppointment(ctx, r, text)
	}
	if m.st.task == taskNone {
		if r.Intent == nlu.IntentGreeting {
			return ph.AskHowHelp()
		}
		// Slots without an explicit intent ("tomorrow evening for cleaning") mean booking.
		if r.Service != "" || r.Day != "" || r.Time != "" {
			m.st = state{task: taskBook}
		} else {
			return m.miss()
		}
	}
	changed := m.mergeSlotsP(r, text, parsed)
	if !changed && m.st.awaiting == awTime && m.st.chosen == nil && len(m.st.offered) > 0 {
		if len(m.st.offered) == 1 && (m.lang.isYes(text) || hasPhrase(text, m.lang.Backchannel)) {
			s := m.st.offered[0] // "okay" to a single offered time means that time
			m.st.chosen = &s
			return m.advance(ctx)
		}
		// "Okay" / "thank you" / "that's fine" without choosing: ask briefly,
		// don't repeat the whole offer (founder test 2026-12-03).
		return ph.AskPick(m.times(m.st.offered))
	}
	return m.advance(ctx)
}

func (m *Manager) miss() string {
	m.st.misses++
	if m.st.misses >= 2 {
		m.st = state{awaiting: awOfferCallback}
		return m.lang.Phrases.OfferCallback()
	}
	return m.lang.Phrases.NotUnderstood()
}

// done marks a finished task: the next "no"/"no thanks" ends the call.
func (m *Manager) done(reply string) string {
	m.afterDone = true
	return reply
}

// Ended reports that the caller closed the conversation.
func (m *Manager) Ended() bool { return m.ended }

var hhmm = regexp.MustCompile(`^([01]?\d|2[0-3]):([0-5]\d)$`)

// mergeSlots folds extracted values into the state. It reports whether anything changed.
func (m *Manager) mergeSlots(r nlu.Result, text string) bool {
	return m.mergeSlotsP(r, text, Parsed{})
}

// mergeSlotsP merges; values that came from the rule parser are grounded by
// construction (Tamil sandhi like "நாளைக்குச்" broke whole-word grounding).
func (m *Manager) mergeSlotsP(r nlu.Result, text string, p Parsed) bool {
	// "is 9 free?" gets "yes, 9 is free"; just picking "9" doesn't.
	m.st.asking = strings.Contains(text, "?") || hasPhrase(text, m.lang.Availability)
	b := m.d.Engine.Business()
	l := m.lang
	changed := false
	// Every value must be grounded in the caller's words (anti-hallucination).
	// The caller's own words pick the service when they name one distinctly
	// ("பல் சுத்தம்" vs "பல் பரிசோதனை" share "பல்"); otherwise the model's
	// choice must at least be grounded.
	if id := m.serviceFromText(text); id != "" {
		r.Service = id
	}
	if svc, ok := b.Service(r.Service); ok && r.Service != m.st.service && m.st.task != taskReschedule &&
		mentionsAny(text, append([]string{svc.Name, svc.ID, svc.NameTA}, svc.Aliases...)) {
		m.st.service, changed = r.Service, true
		m.st.offered, m.st.chosen = nil, nil
		if m.st.doctor != "" && !providesService(svc, m.st.doctor) {
			m.st.doctor = ""
		}
	}
	if st, ok := b.StaffByID(r.Doctor); ok && r.Doctor != m.st.doctor && mentionsAny(text, append([]string{st.Name, st.NameTA}, st.Aliases...)) {
		svc, _ := b.Service(m.st.service)
		if m.st.service == "" || providesService(svc, r.Doctor) {
			m.st.doctor, changed = r.Doctor, true
			m.st.offered, m.st.chosen = nil, nil
		}
	}
	if d, ok := m.resolveDay(r.Day); ok && !sameDay(d, m.st.day) && (r.Day == p.Day || grounded(text, l.DayCues, true)) {
		m.st.day, changed = d, true
		m.st.offered, m.st.chosen = nil, nil
	}
	if t := strings.ToLower(strings.TrimSpace(r.Time)); t != "" && t != m.st.timePref &&
		(hhmm.MatchString(t) || t == "morning" || t == "afternoon" || t == "evening") && (r.Time == p.Time || grounded(text, l.TimeCues, true)) {
		m.st.timePref, changed = t, true
		m.st.chosen = nil
	}
	if m.st.awaiting == awTime && len(m.st.offered) > 0 {
		if n := m.lang.ordinal(text); n != 0 {
			i := n - 1
			if n < 0 {
				i = len(m.st.offered) - 1
			}
			if i >= 0 && i < len(m.st.offered) {
				s := m.st.offered[i]
				m.st.chosen, m.st.timePref, changed = &s, s.Start.Format("15:04"), true
			}
		}
	}
	if name := strings.TrimSpace(r.PatientName); name != "" && name != m.st.patient && mentions(text, name) {
		m.st.patient, changed = name, true
	} else if m.st.awaiting == awPatient && name == "" && len(words(text)) <= 4 && r.Intent == nlu.IntentProvideInfo {
		m.st.patient, changed = strings.TrimSpace(text), true // short answer to "what's the name?"
	}
	return changed
}

// advance asks for the next missing piece, offers slots, or reads back.
func (m *Manager) advance(ctx context.Context) string {
	ph, f, b := m.lang.Phrases, m.lang.Format, m.d.Engine.Business()

	if m.st.service == "" {
		m.st.awaiting = awService
		var names []string
		for _, s := range b.Services {
			names = append(names, clips.Slot(m.svcName(s)))
		}
		return ph.AskService(names)
	}
	if m.st.day.IsZero() {
		m.st.awaiting = awDay
		return ph.AskDay()
	}

	if m.st.chosen == nil {
		ignore := ""
		if m.st.target != nil { // rescheduling: the appointment's own slot doesn't block times
			ignore = m.st.target.ID
		}
		slots, err := m.d.Engine.AvailabilityExcluding(ctx, m.st.service, m.st.doctor, m.st.day, ignore)
		if err != nil {
			return ph.Technical()
		}
		if m.st.target != nil { // don't offer the time it already has
			slots = withoutStart(slots, m.st.target.Start)
		}
		if len(slots) == 0 {
			for i := 1; i <= 14; i++ {
				d := m.st.day.AddDate(0, 0, i)
				if s, _ := m.d.Engine.AvailabilityExcluding(ctx, m.st.service, m.st.doctor, d, ignore); len(s) > 0 {
					from := m.dayS(m.st.day)
					m.st.day, m.st.offered, m.st.awaiting = d, pick3(filterPart(s, m.st.timePref)), awTime
					return ph.NoneThatDay(from, m.dayS(d), m.times(m.st.offered))
				}
			}
			m.st.awaiting = awMessage
			return ph.NoneSoon()
		}
		if hhmm.MatchString(m.st.timePref) {
			want, _ := time.ParseInLocation("15:04", m.st.timePref, b.Location())
			for _, s := range slots {
				if s.Start.Hour() == want.Hour() && s.Start.Minute() == want.Minute() {
					s := s
					m.st.chosen, m.st.matched = &s, m.st.asking
					break
				}
			}
			if m.st.chosen == nil {
				m.st.offered, m.st.awaiting = nearest(slots, want), awTime
				return ph.TimeTaken(clips.Slot(f.Time(time.Date(2000, 1, 1, want.Hour(), want.Minute(), 0, 0, time.UTC))), m.times(m.st.offered))
			}
		} else {
			m.st.offered, m.st.awaiting = pick3(filterPart(slots, m.st.timePref)), awTime
			return ph.Offer(m.dayS(m.st.day), m.times(m.st.offered), m.doctorS(m.offerDoctor()))
		}
	}

	slot := *m.st.chosen
	svc, _ := b.Service(m.st.service)
	if m.st.task == taskReschedule && m.st.target != nil {
		m.st.awaiting = awConfirmResched
		return ph.ConfirmReschedule(m.describe(*m.st.target), clips.Slot(m.svcName(svc)), m.doctorS(slot.StaffID), m.dayS(slot.Start), m.timeS(slot.Start))
	}
	if m.st.patient == "" {
		m.st.awaiting = awPatient
		if m.st.matched { // "is 9 free?" -> answer it, then move on
			m.st.matched = false
			return ph.SlotFree(m.dayS(slot.Start), m.timeS(slot.Start), m.doctorS(slot.StaffID)) + " " + ph.AskPatient()
		}
		return ph.AskPatient()
	}
	m.st.matched = false
	// Read-back always speaks the patient's name (CPO-S-B1).
	m.st.awaiting = awConfirmBook
	return ph.ReadBack(clips.Slot(m.svcName(svc)), m.doctorS(slot.StaffID), m.dayS(slot.Start), m.timeS(slot.Start), clips.Slot(m.st.patient))
}

// commit runs only after a code-detected "yes" (CA-N3).
func (m *Manager) commit(ctx context.Context) string {
	ph := m.lang.Phrases
	switch m.st.awaiting {
	case awConfirmBook:
		s := *m.st.chosen
		a, err := m.d.Engine.Book(ctx, booking.BookRequest{
			ServiceID: m.st.service, StaffID: s.StaffID, CustomerPhone: m.profile.Phone, PatientName: m.st.patient, Start: s.Start,
		})
		if err != nil {
			return m.retryAfter(ctx, err)
		}
		m.rememberPatient(ctx, m.st.patient)
		m.st = state{}
		return m.done(ph.Booked(m.dayS(a.Start), m.timeS(a.Start)))
	case awConfirmCancel:
		if _, err := m.d.Engine.Cancel(ctx, m.st.target.ID); err != nil {
			m.st = state{}
			return ph.Technical()
		}
		m.st = state{}
		return m.done(ph.Cancelled())
	case awConfirmResched:
		// Exactly the doctor that was read back to the caller (review #3).
		a, err := m.d.Engine.Reschedule(ctx, m.st.target.ID, m.st.chosen.Start, m.st.chosen.StaffID)
		if err != nil {
			return m.retryAfter(ctx, err)
		}
		m.st = state{}
		return m.done(ph.Rescheduled(m.dayS(a.Start), m.timeS(a.Start)))
	}
	return ph.NotUnderstood()
}

// retryAfter handles a slot taken between offer and commit: offer again.
func (m *Manager) retryAfter(ctx context.Context, err error) string {
	if errors.Is(err, booking.ErrSlotUnavailable) || errors.Is(err, booking.ErrInPast) {
		m.st.chosen, m.st.offered, m.st.timePref = nil, nil, ""
		return m.advance(ctx)
	}
	m.d.Log.Error("commit.failed", "err", err)
	m.st = state{}
	return m.lang.Phrases.Technical()
}

func (m *Manager) pickAppointment(ctx context.Context, r nlu.Result, text string) string {
	ph := m.lang.Phrases
	if m.anon {
		m.st = state{awaiting: awOfferCallback}
		return ph.AnonymousNotAllowed()
	}
	appts, err := m.d.Engine.Upcoming(ctx, m.profile.Phone) // only this caller's appointments
	if err != nil {
		return ph.Technical()
	}
	if len(appts) == 0 {
		m.st = state{}
		return ph.NoAppointments()
	}
	target := -1
	if len(appts) == 1 {
		target = 0
	} else if m.st.awaiting == awPickAppt {
		if n := m.lang.ordinal(text); n != 0 {
			target = n - 1
			if n < 0 {
				target = len(appts) - 1
			}
		} else if name := strings.ToLower(r.PatientName); name != "" {
			for i, a := range appts {
				if strings.Contains(strings.ToLower(a.PatientName), name) {
					target = i
				}
			}
		}
	}
	if target < 0 || target >= len(appts) {
		m.st.choices, m.st.awaiting = appts, awPickAppt
		var items []string
		for _, a := range appts {
			items = append(items, m.describe(a))
		}
		return ph.WhichAppointment(items)
	}
	a := appts[target]
	m.st.target = &a
	if m.st.task == taskCancel {
		m.st.awaiting = awConfirmCancel
		return ph.ConfirmCancel(m.describe(a))
	}
	// Reschedule: keep the service; ask for the new day unless already given.
	m.st.service, m.st.doctor = a.ServiceID, ""
	if m.st.day.IsZero() {
		m.st.awaiting = awDay
		return ph.RescheduleWhen()
	}
	return m.advance(ctx)
}

func (m *Manager) listAppointments(ctx context.Context) string {
	if m.anon {
		m.st = state{awaiting: awOfferCallback}
		return m.lang.Phrases.AnonymousNotAllowed()
	}
	appts, err := m.d.Engine.Upcoming(ctx, m.profile.Phone)
	if err != nil {
		return m.lang.Phrases.Technical()
	}
	if len(appts) == 0 {
		return m.lang.Phrases.NoAppointments()
	}
	var items []string
	for _, a := range appts {
		items = append(items, m.describe(a))
	}
	return m.lang.Phrases.YourAppointments(items)
}

func (m *Manager) faq(id string) string {
	b := m.d.Engine.Business()
	ta := m.lang.Code == "ta-IN"
	switch id {
	case "":
		return ""
	case "hours":
		if ta {
			return nlg.HoursTA(b)
		}
		return nlg.HoursEN(b)
	case "fees":
		if ta {
			return nlg.FeesTA(b)
		}
		return nlg.FeesEN(b)
	case "doctors":
		if ta {
			return nlg.DoctorsTA(b)
		}
		return nlg.DoctorsEN(b)
	case "services":
		if ta {
			return nlg.ServicesTA(b)
		}
		return nlg.ServicesEN(b)
	case "address":
		if ta {
			return b.FAQTA["address"]
		}
		return "We're at " + b.Address + "."
	}
	if ta { // only clinic-written Tamil answers
		return b.FAQTA[id]
	}
	return b.FAQ[id]
}

func (m *Manager) rememberPatient(ctx context.Context, name string) {
	if m.anon {
		return // no profile for withheld numbers
	}
	for _, p := range m.profile.Patients {
		if strings.EqualFold(p, name) {
			return
		}
	}
	m.profile.Patients = append(m.profile.Patients, name)
	_ = m.d.Customers.Save(ctx, m.profile)
}

func (m *Manager) describe(a booking.Appointment) string {
	svc, _ := m.d.Engine.Business().Service(a.ServiceID)
	if m.lang.Code == "ta-IN" {
		return clips.Slot(a.PatientName) + ", " + clips.Slot(m.svcName(svc)) + ", " + m.dayS(a.Start) + " " + m.timeS(a.Start)
	}
	return clips.Slot(svc.Name) + " for " + clips.Slot(a.PatientName) + " " + m.dayS(a.Start) + " at " + m.timeS(a.Start)
}

// Slot-marked renderings (D-025): each value is its own audio piece.
func (m *Manager) dayS(t time.Time) string  { return clips.Slot(m.lang.Format.Day(t, m.d.Engine.Now())) }
func (m *Manager) timeS(t time.Time) string { return clips.Slot(m.lang.Format.Time(t)) }
func (m *Manager) doctorS(id string) string {
	if id == "" {
		return ""
	}
	return clips.Slot(m.doctorName(id))
}

func (m *Manager) doctorName(id string) string {
	s, _ := m.d.Engine.Business().StaffByID(id)
	if m.lang.Code == "ta-IN" && s.NameTA != "" {
		return s.NameTA
	}
	return s.Name
}

// svcName is the service name in the conversation's language.
func (m *Manager) svcName(s booking.Service) string {
	if m.lang.Code == "ta-IN" && s.NameTA != "" {
		return s.NameTA
	}
	return s.Name
}

func (m *Manager) times(slots []booking.Slot) []string {
	var out []string
	for _, s := range slots {
		out = append(out, m.timeS(s.Start))
	}
	return out
}

// resolveDay turns a day token into a date in business time (relative dates in code, CA).
func (m *Manager) resolveDay(tok string) (time.Time, bool) {
	tok = strings.ToLower(strings.TrimSpace(tok))
	if tok == "" {
		return time.Time{}, false
	}
	loc := m.d.Engine.Business().Location()
	now := m.d.Engine.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	switch tok {
	case "today":
		return today, true
	case "tomorrow":
		return today.AddDate(0, 0, 1), true
	case "day_after_tomorrow":
		return today.AddDate(0, 0, 2), true
	}
	for i := 1; i <= 7 && len(tok) >= 3 && tok[0] >= 'a' && tok[0] <= 'z'; i++ {
		d := today.AddDate(0, 0, i)
		if strings.HasPrefix(strings.ToLower(d.Weekday().String()), tok[:min(3, len(tok))]) && len(tok) >= 3 {
			return d, true
		}
	}
	if d, err := time.ParseInLocation(time.DateOnly, tok, loc); err == nil && !d.Before(today) {
		return d, true
	}
	var mo, dd int
	if n, _ := fmt.Sscanf(tok, "%d-%d", &mo, &dd); n == 2 && mo >= 1 && mo <= 12 { // MM-DD: next occurrence
		d := time.Date(today.Year(), time.Month(mo), dd, 0, 0, 0, 0, loc)
		if d.Before(today) {
			d = d.AddDate(1, 0, 0)
		}
		return d, d.Day() == dd
	}
	if n, _ := fmt.Sscanf(tok, "DD-%d", &dd); n == 1 && dd >= 1 && dd <= 31 { // "the 15th": this month or next
		d := time.Date(today.Year(), today.Month(), dd, 0, 0, 0, 0, loc)
		if d.Before(today) {
			d = time.Date(today.Year(), today.Month()+1, dd, 0, 0, 0, 0, loc)
		}
		return d, d.Day() == dd
	}
	return time.Time{}, false
}

func providesService(svc booking.Service, staffID string) bool {
	if len(svc.StaffIDs) == 0 {
		return true
	}
	for _, id := range svc.StaffIDs {
		if id == staffID {
			return true
		}
	}
	return false
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func filterPart(slots []booking.Slot, part string) []booking.Slot {
	lo, hi := 0, 24
	switch part {
	case "morning":
		hi = 12
	case "afternoon":
		lo, hi = 12, 16
	case "evening":
		lo = 16
	default:
		return slots
	}
	var out []booking.Slot
	for _, s := range slots {
		if h := s.Start.Hour(); h >= lo && h < hi {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return slots
	}
	return out
}

// pick3 offers up to three slots spread across the list.
func pick3(slots []booking.Slot) []booking.Slot {
	if len(slots) <= 3 {
		return slots
	}
	return []booking.Slot{slots[0], slots[len(slots)/2], slots[len(slots)-1]}
}

func nearest(slots []booking.Slot, want time.Time) []booking.Slot {
	target := want.Hour()*60 + want.Minute()
	best := make([]booking.Slot, len(slots))
	copy(best, slots)
	dist := func(s booking.Slot) int {
		d := s.Start.Hour()*60 + s.Start.Minute() - target
		if d < 0 {
			return -d
		}
		return d
	}
	for i := 1; i < len(best); i++ {
		for j := i; j > 0 && dist(best[j]) < dist(best[j-1]); j-- {
			best[j], best[j-1] = best[j-1], best[j]
		}
	}
	if len(best) > 3 {
		best = best[:3]
	}
	// speak them in time order
	for i := 1; i < len(best); i++ {
		for j := i; j > 0 && best[j].Start.Before(best[j-1].Start); j-- {
			best[j], best[j-1] = best[j-1], best[j]
		}
	}
	return best
}

func withoutStart(slots []booking.Slot, t time.Time) []booking.Slot {
	var out []booking.Slot
	for _, s := range slots {
		if !s.Start.Equal(t) {
			out = append(out, s)
		}
	}
	return out
}

// serviceFromText scores services by the distinctive words of their names
// and aliases (words shared by several services, like "பல்"/"dental", don't
// count) and returns the single best match, or "".
func (m *Manager) serviceFromText(text string) string {
	svcs := m.d.Engine.Business().Services
	terms := func(s booking.Service) []string {
		var out []string
		for _, n := range append([]string{s.Name, s.NameTA}, s.Aliases...) {
			out = append(out, words(n)...)
		}
		return out
	}
	owners := map[string]int{}
	for _, s := range svcs {
		seen := map[string]bool{}
		for _, w := range terms(s) {
			if !seen[w] {
				owners[w]++
				seen[w] = true
			}
		}
	}
	best, bestScore, tie := "", 0, false
	for _, s := range svcs {
		score := 0
		seen := map[string]bool{}
		for _, w := range terms(s) {
			if owners[w] == 1 && !seen[w] && mentions(text, w) {
				score++
				seen[w] = true
			}
		}
		switch {
		case score > bestScore:
			best, bestScore, tie = s.ID, score, false
		case score == bestScore && score > 0:
			tie = true
		}
	}
	if tie {
		return ""
	}
	return best
}

// offerDoctor is the requested doctor, or the single doctor behind every
// offered slot (so the caller hears who they'll see).
func (m *Manager) offerDoctor() string {
	if m.st.doctor != "" || len(m.st.offered) == 0 {
		return m.st.doctor
	}
	d := m.st.offered[0].StaffID
	for _, s := range m.st.offered {
		if s.StaffID != d {
			return ""
		}
	}
	return d
}

// IsEmergency reports whether text triggers the emergency path (used to hold
// back acknowledgements so "call 108" is the first audio).
func (m *Manager) IsEmergency(text string) bool { return m.lang.isEmergency(text) }

// ruleOnly answers turns that rules fully cover, without the LLM.
func (m *Manager) ruleOnly(text string, p Parsed) (nlu.Result, bool) {
	r := nlu.Result{Intent: nlu.IntentProvideInfo, Day: p.Day, Time: p.Time}
	nw := len(words(text))
	switch m.st.awaiting {
	case awTime:
		if m.lang.ordinal(text) != 0 || (p.Time != "" && nw <= 8) {
			return r, true
		}
	case awDay:
		if p.Day != "" && nw <= 10 {
			return r, true
		}
	case awPatient:
		if name := m.lang.nameFrom(text); name != "" && nw <= 6 && p.Day == "" && p.Time == "" && !m.lang.isNo(text) {
			r.PatientName = name
			return r, true
		}
	case awService:
		if id := m.serviceFromText(text); id != "" && nw <= 8 {
			r.Service = id
			return r, true
		}
	case awNothing:
		if p.Intent == nlu.IntentCancel || p.Intent == nlu.IntentReschedule {
			r.Intent = p.Intent
			return r, true
		}
		if p.FAQ != "" && p.Day == "" && p.Time == "" {
			r.Intent, r.FAQ = nlu.IntentFAQ, p.FAQ
			return r, true
		}
	}
	return nlu.Result{}, false
}
