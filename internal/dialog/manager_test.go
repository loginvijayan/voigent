package dialog

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/voigent/voigent/internal/booking"
	"github.com/voigent/voigent/internal/callback"
	"github.com/voigent/voigent/internal/config"
	"github.com/voigent/voigent/internal/customer"
	"github.com/voigent/voigent/internal/nlu"
)

// script is a fake NLU: utterance -> result. Unknown utterances count as provide_info.
type script map[string]nlu.Result

func (s script) Extract(_ context.Context, _, u string) (nlu.Result, error) {
	if r, ok := s[u]; ok {
		return r, nil
	}
	return nlu.Result{Intent: nlu.IntentProvideInfo}, nil
}

type fixture struct {
	m   *Manager
	e   *booking.Engine
	cbs *callback.Queue
}

// Monday 2026-12-07 08:00 IST.
func newFixture(t *testing.T, s script, phone string) fixture {
	t.Helper()
	cfg, err := config.Load("../../config/business.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 8, 0, 0, 0, cfg.Business.Location())
	e := booking.NewEngine(&cfg.Business, booking.NewMemStore(), booking.WithClock(func() time.Time { return now }))
	cbs := &callback.Queue{}
	d := Deps{Engine: e, Customers: customer.NewMemStore(), Callbacks: cbs, NLU: s, EmergencyNumber: "108",
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	m, err := New(context.Background(), d, English(1), phone)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{m, e, cbs}
}

func (f fixture) say(t *testing.T, u string) string {
	t.Helper()
	r := f.m.Turn(context.Background(), u)
	t.Logf("caller: %s\n  agent: %s", u, r)
	return r
}

func must(t *testing.T, reply string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(reply, w) {
			t.Fatalf("reply %q missing %q", reply, w)
		}
	}
}

func booked(f fixture, phone string) []booking.Appointment {
	a, _ := f.e.Upcoming(context.Background(), phone)
	return a
}

// C9: emergency is handled before the LLM, every time.
func TestEmergencyFirst(t *testing.T) {
	f := newFixture(t, script{}, "+911")
	r := f.say(t, "my son is bleeding a lot after the extraction")
	must(t, r, "108")
	if open := f.cbs.Open(); len(open) != 1 || !open[0].Urgent {
		t.Fatalf("urgent callback not created: %+v", open)
	}
}

// C1 with read-back including the patient name; nothing is booked without "yes".
func TestBookWithReadBack(t *testing.T) {
	s := script{
		"I want a teeth cleaning tomorrow evening": {Intent: nlu.IntentBook, Service: "cleaning", Day: "tomorrow", Time: "evening"},
		"the first one": {Intent: nlu.IntentProvideInfo},
		"Meena":         {Intent: nlu.IntentProvideInfo, PatientName: "Meena"},
	}
	f := newFixture(t, s, "+911")
	must(t, f.say(t, "I want a teeth cleaning tomorrow evening"), "Tomorrow", "in the evening")
	must(t, f.say(t, "the first one"), "name")
	r := f.say(t, "Meena")
	must(t, r, "Teeth cleaning", "Dr. Priya", "tomorrow", "4 in the evening", "Meena", "Shall I book")
	if len(booked(f, "+911")) != 0 {
		t.Fatal("booked before yes")
	}
	must(t, f.say(t, "yes please"), "tomorrow at 4 in the evening")
	a := booked(f, "+911")
	if len(a) != 1 || a[0].PatientName != "Meena" || a[0].Start.Hour() != 16 {
		t.Fatalf("booking = %+v", a)
	}
}

// C5: requested time is taken -> nearest alternatives.
func TestRequestedTimeTaken(t *testing.T) {
	s := script{"cleaning tomorrow at 4 pm": {Intent: nlu.IntentBook, Service: "cleaning", Day: "tomorrow", Time: "16:00"}}
	f := newFixture(t, s, "+911")
	tomorrow4 := time.Date(2026, 12, 8, 16, 0, 0, 0, f.e.Business().Location())
	if _, err := f.e.Book(context.Background(), booking.BookRequest{ServiceID: "cleaning", CustomerPhone: "+99", PatientName: "X", Start: tomorrow4}); err != nil {
		t.Fatal(err)
	}
	r := f.say(t, "cleaning tomorrow at 4 pm")
	must(t, r, "isn't available", "nearest")
}

// C2: booking for a family member keeps the caller's profile and remembers the patient.
func TestBookForFamily(t *testing.T) {
	s := script{
		"book a consultation for my daughter Kavi tomorrow morning": {Intent: nlu.IntentBook, Service: "consult", Day: "tomorrow", Time: "morning", PatientName: "Kavi"},
		"the second one": {Intent: nlu.IntentProvideInfo},
	}
	f := newFixture(t, s, "+911")
	f.say(t, "book a consultation for my daughter Kavi tomorrow morning")
	must(t, f.say(t, "the second one"), "for Kavi")
	f.say(t, "yes")
	p, _, _ := f.m.d.Customers.Get(context.Background(), "demo-dental", "+911")
	if p.Name != "" || len(p.Patients) != 1 || p.Patients[0] != "Kavi" {
		t.Fatalf("profile = %+v", p)
	}
}

// C7: change of mind at the read-back.
func TestChangeOfMind(t *testing.T) {
	s := script{
		"cleaning tomorrow at 9":            {Intent: nlu.IntentBook, Service: "cleaning", Day: "tomorrow", Time: "09:00"},
		"Ravi":                              {Intent: nlu.IntentProvideInfo, PatientName: "Ravi"},
		"no, make it the day after instead": {Intent: nlu.IntentNo, Day: "day_after_tomorrow"},
	}
	f := newFixture(t, s, "+911")
	f.say(t, "cleaning tomorrow at 9")
	must(t, f.say(t, "Ravi"), "tomorrow", "Shall I book")
	r := f.say(t, "no, make it the day after instead")
	if strings.Contains(r, "Shall I book") {
		// 9:00 is free the day after too, so it reads back directly
		must(t, r, "Wednesday")
	}
	f.say(t, "yes")
	a := booked(f, "+911")
	if len(a) != 1 || a[0].Start.Day() != 9 {
		t.Fatalf("expected booking on the 9th, got %+v", a)
	}
}

// "no" at the read-back without new details asks what to change; nothing is booked.
func TestNoAsksWhatToChange(t *testing.T) {
	s := script{
		"cleaning tomorrow at 9": {Intent: nlu.IntentBook, Service: "cleaning", Day: "tomorrow", Time: "09:00"},
		"Ravi":                   {Intent: nlu.IntentProvideInfo, PatientName: "Ravi"},
		"no":                     {Intent: nlu.IntentNo},
	}
	f := newFixture(t, s, "+911")
	f.say(t, "cleaning tomorrow at 9")
	f.say(t, "Ravi")
	must(t, f.say(t, "no"), "What would you like to change")
	if len(booked(f, "+911")) != 0 {
		t.Fatal("booked after no")
	}
}

// C4: cancel and reschedule only the caller's own appointment.
func TestCancelAndReschedule(t *testing.T) {
	s := script{
		"cancel my appointment": {Intent: nlu.IntentCancel},
		"move my appointment":   {Intent: nlu.IntentReschedule},
		"wednesday at 10":       {Intent: nlu.IntentProvideInfo, Day: "wednesday", Time: "10:00"},
	}
	f := newFixture(t, s, "+911")
	loc := f.e.Business().Location()
	ctx := context.Background()
	if _, err := f.e.Book(ctx, booking.BookRequest{ServiceID: "consult", CustomerPhone: "+922", PatientName: "Other", Start: time.Date(2026, 12, 8, 9, 0, 0, 0, loc)}); err != nil {
		t.Fatal(err)
	}
	must(t, f.say(t, "cancel my appointment"), "can't find") // other caller's booking is invisible

	if _, err := f.e.Book(ctx, booking.BookRequest{ServiceID: "consult", CustomerPhone: "+911", PatientName: "Meena", Start: time.Date(2026, 12, 8, 10, 0, 0, 0, loc)}); err != nil {
		t.Fatal(err)
	}
	must(t, f.say(t, "move my appointment"), "Which day")
	must(t, f.say(t, "wednesday at 10"), "move", "Wednesday", "Shall I")
	must(t, f.say(t, "yes"), "now")
	a := booked(f, "+911")
	if len(a) != 1 || a[0].Start.Day() != 9 || a[0].Start.Hour() != 10 {
		t.Fatalf("reschedule = %+v", a)
	}
	must(t, f.say(t, "cancel my appointment"), "cancel", "Meena")
	must(t, f.say(t, "yes"), "cancelled")
	if len(booked(f, "+911")) != 0 {
		t.Fatal("not cancelled")
	}
}

// Front desk answers from clinic data; messages only on explicit request.
func TestFAQAndMessage(t *testing.T) {
	s := script{
		"is there parking":                 {Intent: nlu.IntentFAQ, FAQ: "parking"},
		"what are your fees":               {Intent: nlu.IntentFAQ, FAQ: "fees"},
		"please ask the doctor to call me": {Intent: nlu.IntentMessage},
	}
	f := newFixture(t, s, "+911")
	must(t, f.say(t, "is there parking"), "parking")
	must(t, f.say(t, "what are your fees"), "500 rupees", "1500 rupees") // answered, not "message"
	must(t, f.say(t, "please ask the doctor to call me"), "tell the doctor")
	must(t, f.say(t, "it's about the bill"), "noted")
	if n := len(f.cbs.Open()); n != 1 {
		t.Fatalf("callbacks = %d", n)
	}
}

// Unknown twice -> *offer* a callback; "yes" -> take the message.
func TestTwoMissesOfferCallback(t *testing.T) {
	s := script{"blah": {Intent: nlu.IntentOther}}
	f := newFixture(t, s, "+911")
	must(t, f.say(t, "blah"), "Sorry")
	must(t, f.say(t, "blah"), "call you back?")
	must(t, f.say(t, "yes please"), "tell the doctor")
}

// Founder test 2026-12-02: "no thanks" must end the call, never become a message.
func TestClosingEndsCall(t *testing.T) {
	for _, closing := range []string{"no thanks", "I said no thanks", "nothing else", "that's all", "no", "bye"} {
		s := script{"cleaning tomorrow at 9": {Intent: nlu.IntentBook, Service: "cleaning", Day: "tomorrow", Time: "09:00"},
			"Ravi":  {Intent: nlu.IntentProvideInfo, PatientName: "Ravi"},
			closing: {Intent: nlu.IntentMessage}}
		f := newFixture(t, s, "+911")
		f.say(t, "cleaning tomorrow at 9")
		f.say(t, "Ravi")
		f.say(t, "yes")
		must(t, f.say(t, closing), "Goodbye")
		if !f.m.Ended() {
			t.Fatalf("%q: call not ended", closing)
		}
		if n := len(f.cbs.Open()); n != 0 {
			t.Fatalf("%q became a callback message", closing)
		}
	}
}

// Founder test: "I want to know the next appointment availability" -> check the diary.
func TestAvailabilityQuestion(t *testing.T) {
	s := script{"I want to know the next appointment availability": {Intent: nlu.IntentMessage}}
	f := newFixture(t, s, "+911")
	r := f.say(t, "I want to know the next appointment availability")
	must(t, r, "Today", "in the morning")
	if len(f.cbs.Open()) != 0 {
		t.Fatal("availability question became a message")
	}
}

// The model's "message" label without an explicit request is not a message.
func TestMessageNeedsExplicitRequest(t *testing.T) {
	s := script{"next play music": {Intent: nlu.IntentMessage}}
	f := newFixture(t, s, "+911")
	must(t, f.say(t, "next play music"), "Sorry")
	if len(f.cbs.Open()) != 0 {
		t.Fatal("unclear speech became a message")
	}
}

func TestYesDetection(t *testing.T) {
	l := English(1)
	for _, c := range []struct {
		s   string
		yes bool
	}{{"yes", true}, {"yes please", true}, {"that's right", true}, {"no", false}, {"yes but change the time", false}, {"not yet", false}} {
		if got := l.isYes(c.s); got != c.yes {
			t.Errorf("isYes(%q) = %v", c.s, got)
		}
	}
	_ = fmt.Sprint()
}

// Regression (live run 2026-12-02): an answer during rescheduling that the
// model labels "book" must not restart as a new booking.
func TestRescheduleAnswerLabelledBook(t *testing.T) {
	s := script{
		"move Meena's cleaning to Friday": {Intent: nlu.IntentReschedule, Day: "friday"},
		"10 in the morning":               {Intent: nlu.IntentBook, Time: "10:00"},
	}
	f := newFixture(t, s, "+911")
	loc := f.e.Business().Location()
	if _, err := f.e.Book(context.Background(), booking.BookRequest{ServiceID: "cleaning", CustomerPhone: "+911", PatientName: "Meena", Start: time.Date(2026, 12, 8, 16, 0, 0, 0, loc)}); err != nil {
		t.Fatal(err)
	}
	f.say(t, "move Meena's cleaning to Friday")
	must(t, f.say(t, "10 in the morning"), "move", "Friday", "10 in the morning")
	f.say(t, "yes")
	a := booked(f, "+911")
	if len(a) != 1 || a[0].Start.Weekday() != time.Friday || a[0].Start.Hour() != 10 {
		t.Fatalf("got %+v", a)
	}
}

func TestRuleOnlyFastPath(t *testing.T) {
	calls := 0
	s := countingScript{calls: &calls, s: script{
		"I'd like a teeth cleaning tomorrow evening": {Intent: nlu.IntentBook, Service: "cleaning", Day: "tomorrow", Time: "evening"},
	}}
	f := newFixtureX(t, s, "+911")
	f.say(t, "I'd like a teeth cleaning tomorrow evening")       // LLM (new request)
	f.say(t, "the second one")                                   // rule
	must(t, f.say(t, "it's for my daughter Meena"), "for Meena") // rule
	f.say(t, "yes")                                              // code
	if calls != 1 {
		t.Fatalf("LLM calls = %d, want 1", calls)
	}
	if a := booked(f, "+911"); len(a) != 1 || a[0].PatientName != "Meena" {
		t.Fatalf("booking = %+v", a)
	}
	l := English(1)
	for in, want := range map[string]string{"Meena": "Meena", "it's for my son arun": "Arun", "my name is Lakshmi Devi": "Lakshmi Devi", "I want to change the time please now": ""} {
		if got := l.nameFrom(in); got != want {
			t.Errorf("nameFrom(%q) = %q want %q", in, got, want)
		}
	}
}

type countingScript struct {
	calls *int
	s     script
}

func (c countingScript) Extract(ctx context.Context, last, u string) (nlu.Result, error) {
	*c.calls++
	return c.s.Extract(ctx, last, u)
}

func newFixtureX(t *testing.T, x nlu.Extractor, phone string) fixture {
	f := newFixture(t, script{}, phone)
	f.m.d.NLU = x
	return f
}

func graceFixture(t *testing.T) fixture {
	s := script{"cleaning tomorrow at 9": {Intent: nlu.IntentBook, Service: "cleaning", Day: "tomorrow", Time: "09:00"},
		"yes but make it Friday": {Intent: nlu.IntentProvideInfo, Day: "friday"}}
	f := newFixture(t, s, "+911")
	f.m.d.GraceCommit = true
	f.say(t, "cleaning tomorrow at 9")
	must(t, f.say(t, "Ravi"), "Shall I book")
	return f
}

// D-027 R2: commit waits for the grace window.
func TestGraceCommit(t *testing.T) {
	f := graceFixture(t)
	must(t, f.say(t, "yes"), "doing that now")
	if !f.m.InGrace() || len(booked(f, "+911")) != 0 {
		t.Fatal("committed before the grace window")
	}
	must(t, clipsStrip(f.m.FinishCommit(context.Background())), "tomorrow at 9")
	if len(booked(f, "+911")) != 1 {
		t.Fatal("not committed after the grace window")
	}
}

// D-027 R2: speech resuming inside the grace window aborts the commit.
func TestGraceAbort(t *testing.T) {
	f := graceFixture(t)
	f.say(t, "yes")
	r := f.say(t, "but make it Friday")
	must(t, r, "haven't done that yet")
	if len(booked(f, "+911")) != 0 {
		t.Fatal("committed despite resumed speech")
	}
}

// "Yes, but make it Friday" at a read-back is a change, never a commit.
func TestYesButIsAChange(t *testing.T) {
	f := graceFixture(t)
	r := f.say(t, "yes but make it Friday")
	if strings.Contains(r, "doing that now") || len(booked(f, "+911")) != 0 {
		t.Fatalf("treated as commit: %q", r)
	}
	must(t, r, "Friday", "Shall I book")
}

// D-027 R5: a "yes" that overlapped the read-back never commits.
func TestYesOverReadBackAsksAgain(t *testing.T) {
	f := graceFixture(t)
	f.m.SetSpokeOver(true)
	must(t, f.say(t, "yes yes"), "Yes or no")
	if f.m.InGrace() || len(booked(f, "+911")) != 0 {
		t.Fatal("overlapping yes committed")
	}
	must(t, f.say(t, "yes"), "doing that now")
}

func clipsStrip(s string) string { return strings.NewReplacer("⟦", "", "⟧", "").Replace(s) }

// Regression (live run): "make it Friday instead" during a booking read-back
// changes the booking; it is not a reschedule of an existing appointment.
func TestChangeDuringBookingNotReschedule(t *testing.T) {
	s := script{
		"cleaning tomorrow at 9": {Intent: nlu.IntentBook, Service: "cleaning", Day: "tomorrow", Time: "09:00"},
		"Ravi":                   {Intent: nlu.IntentProvideInfo, PatientName: "Ravi"},
		"make it Friday instead": {Intent: nlu.IntentReschedule, Day: "friday"},
	}
	f := newFixture(t, s, "+911")
	f.say(t, "cleaning tomorrow at 9")
	f.say(t, "Ravi")
	must(t, f.say(t, "make it Friday instead"), "Friday", "Shall I book")
}

// Regression (Tamil voice run): sandhi "நாளைக்குச்" must not block the day.
func TestTamilSandhiDay(t *testing.T) {
	f := newFixture(t, script{"நாளைக்குச் சாயந்தாளம் பல் சுத்தம் பண்ணணும்": {Intent: nlu.IntentBook, Service: "cleaning"}}, "+911")
	f.m.lang = Tamil(1)
	r := f.say(t, "நாளைக்குச் சாயந்தாளம் பல் சுத்தம் பண்ணணும்")
	must(t, r, "நாளை", "மாலை")
}

// Live run: the model labelled "which doctors do you have?" as "human".
func TestFAQCueBeatsModelLabel(t *testing.T) {
	f := newFixture(t, script{"Which doctors do you have?": {Intent: nlu.IntentHuman}}, "+911")
	must(t, f.say(t, "Which doctors do you have?"), "Dr. Priya", "Dr. Arjun")
}

// Founder's live Tamil session (2026-12-02), turned into a regression test.
func TestFounderTamilSession(t *testing.T) {
	s := script{
		"எனக்கு ஒரு அப்பாயின்ட்மென்ட் புக் பண்ணும்": {Intent: nlu.IntentBook},
		"பல் சுத்தம்": {Intent: nlu.IntentProvideInfo, Service: "cleaning"},
		// The model's bad guesses from the live run must not change anything:
		"ஆஹ் பண்ணிடுங்க": {Intent: nlu.IntentProvideInfo, Service: "braces-review"},
		"பன்னிரடுலாம்":   {Intent: nlu.IntentProvideInfo, PatientName: "பன்னிரடுலாம்"},
	}
	f := newFixture(t, s, "+911")
	f.m.lang = Tamil(1)
	f.say(t, "எனக்கு ஒரு அப்பாயின்ட்மென்ட் புக் பண்ணும்")
	f.say(t, "பல் சுத்தம்")
	must(t, f.say(t, "துமாரோ"), "நாளை") // Tanglish "tomorrow" in Tamil script
	f.say(t, "காலை ஒன்பது மணிக்கு")
	must(t, f.say(t, "விஜயன்"), "பேஷண்ட் விஜயன்", "பல் சுத்தம்")
	must(t, f.say(t, "பன்னிரடுலாம்"), "ஆமாம்") // unclear: ask again, no rename
	r := f.say(t, "ஆஹ் பண்ணிடுங்க")            // "yes, go ahead"
	must(t, r, "புக் ஆகிவிட்டது")
	a := booked(f, "+911")
	if len(a) != 1 || a[0].ServiceID != "cleaning" || a[0].PatientName != "விஜயன்" {
		t.Fatalf("booking = %+v", a)
	}
}

// ---- Code review 2026-12-03 regressions ----

// #2: a repeated "yes" inside the grace window stays a confirmation.
func TestReviewRepeatedYesInGrace(t *testing.T) {
	f := graceFixture(t)
	must(t, f.say(t, "yes"), "doing that now")
	r := f.say(t, "yes yes")
	if strings.Contains(r, "haven't") || strings.Contains(r, "change") {
		t.Fatalf("contradictory reply while a commit is pending: %q", r)
	}
	if !f.m.InGrace() {
		t.Fatal("pending commit lost")
	}
	f.m.FinishCommit(context.Background())
	if len(booked(f, "+911")) != 1 {
		t.Fatal("not booked")
	}
}

// #4: a message containing a closing word is still taken as the message.
func TestReviewMessageWithClosingWord(t *testing.T) {
	f := newFixture(t, script{"please ask the doctor to call me": {Intent: nlu.IntentMessage}}, "+911")
	f.say(t, "please ask the doctor to call me")
	must(t, f.say(t, "Tell the doctor nothing has changed with my pain, that's all"), "noted")
	if f.m.Ended() || len(f.cbs.Open()) != 1 {
		t.Fatalf("message lost: ended=%v callbacks=%d", f.m.Ended(), len(f.cbs.Open()))
	}
	// A bare closing at the message prompt still ends the call.
	g := newFixture(t, script{"please ask the doctor to call me": {Intent: nlu.IntentMessage}}, "+911")
	g.say(t, "please ask the doctor to call me")
	must(t, g.say(t, "no thanks"), "Goodbye")
	if len(g.cbs.Open()) != 0 {
		t.Fatal("'no thanks' stored as a message")
	}
}

// #5: withheld numbers can't see or change bookings, and don't share a profile.
func TestReviewAnonymousCallers(t *testing.T) {
	f := newFixture(t, script{"cancel my appointment": {Intent: nlu.IntentCancel}, "what are my appointments": {Intent: nlu.IntentMyAppts}}, "anonymous")
	loc := f.e.Business().Location()
	if _, err := f.e.Book(context.Background(), booking.BookRequest{ServiceID: "consult", CustomerPhone: "anonymous", PatientName: "Other", Start: time.Date(2026, 12, 8, 9, 0, 0, 0, loc)}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"what are my appointments", "cancel my appointment"} {
		r := f.say(t, q)
		if strings.Contains(r, "Other") || !strings.Contains(r, "call you back") {
			t.Fatalf("%q -> %q", q, r)
		}
	}
	if !f.m.anon || f.m.profile.Phone == "anonymous" {
		t.Fatalf("withheld caller not isolated: %+v", f.m.profile)
	}
}

// #9: overlapping FAQ cues give a deterministic, specific answer.
func TestReviewFAQPriority(t *testing.T) {
	for i := 0; i < 50; i++ {
		if p := ParseEN("how much do you charge for parking?"); p.FAQ != "parking" {
			t.Fatalf("run %d: FAQ = %q", i, p.FAQ)
		}
	}
}

// #10: emergency words match whole words, not substrings.
func TestReviewEmergencyWholeWords(t *testing.T) {
	en, ta := English(1), Tamil(1)
	for _, s := range []string{"I accidentally booked the wrong day", "is the emergency exit near parking"} {
		_ = s
	}
	if en.isEmergency("I accidentally booked the wrong day") {
		t.Error("'accidentally' triggered the emergency path")
	}
	for _, s := range []string{"my son is bleeding a lot", "he had an accident", "chest pain since morning", "he is bleding heavily"} {
		if !en.isEmergency(s) {
			t.Errorf("missed emergency: %q", s)
		}
	}
	if !ta.isEmergency("எங்க அப்பாவுக்கு நெஞ்சு வழலி") || ta.isEmergency("பல் வலிக்குது") {
		t.Error("Tamil emergency matching regressed")
	}
}

// Founder's live Tamil session 2026-12-03: natural, polite front-desk replies.
func TestFounderNaturalTamil(t *testing.T) {
	s := script{
		"எப்போ doctor யோட availability":                    {Intent: nlu.IntentOther},
		"ஒம்போது மணிக்கு appointment இருக்குதா?":           {Intent: nlu.IntentMyAppts}, // the model's live label
		"நாளை காலை ஒன்பது மணிக்கு availability இருக்குதா?": {Intent: nlu.IntentBook},
	}
	f := newFixture(t, s, "+911")
	f.m.lang = Tamil(1)
	r := f.say(t, "எப்போ doctor யோட availability")
	must(t, r, "டாக்டர்", "ஃப்ரீ") // names the doctor
	r2 := f.say(t, "Okay.")
	if r2 == r || !strings.Contains(r2, "எந்த நேரம்") {
		t.Fatalf("'Okay.' repeated the whole offer or didn't re-ask: %q", r2)
	}
	r3 := f.say(t, "நாளை காலை ஒன்பது மணிக்கு availability இருக்குதா?")
	must(t, r3, "ஆமாம்", "காலை ஒன்பது மணிக்கு", "ஃப்ரீயா இருக்காங்க", "பெயர்")

	g := newFixture(t, s, "+922")
	g.m.lang = Tamil(1)
	r4 := g.say(t, "ஒம்போது மணிக்கு appointment இருக்குதா?")
	if strings.Contains(r4, "எதுவும் இல்லீங்க") {
		t.Fatalf("a slot question was answered as 'your bookings': %q", r4)
	}
}
