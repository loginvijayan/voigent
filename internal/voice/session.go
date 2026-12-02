// Package voice orchestrates a live call: audio in -> STT -> agent -> TTS ->
// audio out, with barge-in. It is transport-agnostic; telephony adapters
// implement Call.
package voice

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"

	"github.com/voigent/voigent/internal/agent"
	"github.com/voigent/voigent/internal/audio"
	"github.com/voigent/voigent/internal/booking"
	"github.com/voigent/voigent/internal/customer"
	"github.com/voigent/voigent/internal/followup"
	"github.com/voigent/voigent/internal/i18n"
	"github.com/voigent/voigent/internal/speech"
)

// Call is a live audio connection from a telephony provider.
type Call interface {
	ID() string
	From() string                                // caller number, E.164
	To() string                                  // dialled number, E.164 (tenant routing)
	Audio() <-chan []int16                       // inbound 8 kHz PCM frames; closed on hangup
	Play(ctx context.Context, pcm []int16) error // queue outbound audio
	ClearPlayback() error                        // drop queued audio (barge-in)
	Transfer(ctx context.Context, reason string) error
	Hangup(ctx context.Context) error
}

// Greeter returns the opening line for a caller's language.
type Greeter func(l i18n.Lang) string

// Service handles calls for one business.
type Service struct {
	Brain     *agent.Brain
	Engine    *booking.Engine
	Customers customer.Store
	Followups *followup.Scheduler
	STT       speech.STT
	TTS       speech.TTS
	Persona   agent.Persona
	Greeting  Greeter
	Log       *slog.Logger
}

// Handle runs a call until the caller hangs up or ctx ends.
func (s *Service) Handle(ctx context.Context, call Call) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	log := s.Log.With("call", call.ID())
	biz := s.Engine.Business()

	var profile customer.Profile
	var err error
	if customer.IsAnonymous(call.From()) { // withheld number: no shared profile (review #5)
		profile = customer.Profile{BusinessID: biz.ID, Phone: call.From(), FirstSeen: s.Engine.Now()}
	} else if profile, err = customer.Touch(ctx, s.Customers, biz.ID, call.From(), s.Engine.Now()); err != nil {
		return err
	}
	lang := profile.Language
	if lang == "" {
		lang = i18n.English
	}

	stt, err := s.STT.Open(ctx, speech.STTConfig{
		SampleRate: audio.TelephonyRate,
		Languages:  i18n.Supported,
		Hints:      hints(biz),
	})
	if err != nil {
		// Fallback ladder step: apologise in the caller's language, record a
		// callback task, then hang up (transfer when available: see docs/MVP.md §7.4).
		log.Error("call.stt_open_failed", "err", err)
		s.fail(ctx, call, lang, "speech recognition unavailable")
		return err
	}
	defer stt.Close()

	tools := agent.NewToolbox(s.Engine, s.Customers, s.Followups, profile)
	if s.Persona.CanTransfer {
		tools.OnTransfer = func(reason string) error { return call.Transfer(ctx, reason) }
	}
	greeting := s.Greeting(lang)
	sess := s.Brain.NewSession(tools, agent.BusinessPrompt(biz, s.Persona), agent.CallPrompt(s.Engine.Now(), profile, greeting))

	sp := &speaker{call: call, tts: s.TTS, log: log}

	// Inbound audio -> STT, with energy VAD for fast barge-in (also during the greeting).
	go func() {
		vad := audio.EnergyVAD{Threshold: 800, MinSpeechMs: 160}
		for frame := range call.Audio() {
			if err := stt.Write(frame); err != nil {
				log.Error("call.stt_write", "err", err)
				cancel()
				return
			}
			if vad.Speaking(frame, 20) && sp.busy() {
				sp.interrupt()
			}
		}
		cancel() // caller hung up
	}()

	greetCtx, greetCancel := context.WithCancel(ctx)
	defer greetCancel()
	go sp.say(greetCtx, greeting, lang)

	// Final transcripts -> one agent turn at a time.
	var pending []string // utterances from interrupted turns, re-sent with the next one
	var turn sync.WaitGroup
	var turnCancel context.CancelFunc = func() {}
	for {
		var tr speech.Transcript
		select {
		case <-ctx.Done():
			turnCancel()
			turn.Wait()
			return nil
		case t, ok := <-stt.Results():
			if !ok {
				turnCancel()
				turn.Wait()
				return nil
			}
			tr = t
		}
		if !tr.Final || strings.TrimSpace(tr.Text) == "" {
			continue
		}
		if tr.Lang != "" {
			lang = tr.Lang
			tools.SetLanguage(ctx, lang)
		}
		// Barge-in: stop the greeting / current turn before starting the next.
		greetCancel()
		turnCancel()
		turn.Wait()
		sp.interrupt()

		pending = append(pending, tr.Text)
		text := strings.Join(pending, " ")
		var turnCtx context.Context
		turnCtx, turnCancel = context.WithCancel(ctx)
		turn.Add(1)
		go func(lang i18n.Lang) {
			defer turn.Done()
			ch := &Chunker{MinLen: 12}
			err := sess.Respond(turnCtx, text, agent.Handlers{
				OnText: func(d string) {
					for _, sentence := range ch.Push(d) {
						sp.say(turnCtx, sentence, lang)
					}
				},
				OnTurnDone: func(st agent.TurnStats) {
					log.Info("turn", "first_text_ms", st.FirstText.Milliseconds(), "total_ms", st.Total.Milliseconds(), "tools", st.ToolCalls)
				},
			})
			if rest := ch.Flush(); rest != "" && err == nil {
				sp.say(turnCtx, rest, lang)
			}
			if err == nil {
				pending = nil
			} else if !errors.Is(err, context.Canceled) {
				log.Error("turn.failed", "err", err)
				pending = nil
				sp.say(turnCtx, FallbackLine(lang), lang)
				s.callback(call, lang, "agent error: "+err.Error())
			}
		}(lang)
	}
}

// FallbackLine is spoken when the agent cannot continue. Production plays
// pre-recorded audio so it works even when TTS is down.
func FallbackLine(l i18n.Lang) string {
	switch l {
	case i18n.Tamil:
		return "மன்னிக்கவும், ஒரு தொழில்நுட்பச் சிக்கல் ஏற்பட்டுள்ளது. கிளினிக்கிலிருந்து விரைவில் உங்களைத் திரும்ப அழைப்பார்கள்."
	case i18n.Hindi:
		return "माफ़ कीजिए, अभी एक तकनीकी समस्या आ रही है। क्लिनिक से कोई आपको जल्द ही वापस कॉल करेगा।"
	default:
		return "Sorry, we're having a technical problem. Someone from the clinic will call you back shortly."
	}
}

// fail speaks the fallback line, raises a callback task and ends the call.
func (s *Service) fail(ctx context.Context, call Call, lang i18n.Lang, reason string) {
	sp := &speaker{call: call, tts: s.TTS, log: s.Log}
	sp.say(ctx, FallbackLine(lang), lang)
	s.callback(call, lang, reason)
	_ = call.Hangup(ctx)
}

// callback records that staff must call the caller back.
// TODO(week 4): persist to the callback queue shown on the staff dashboard and alert staff.
func (s *Service) callback(call Call, lang i18n.Lang, reason string) {
	s.Log.Warn("callback.required", "call", call.ID(), "from", call.From(), "lang", lang, "reason", reason)
}

// speaker serialises TTS output for one call.
type speaker struct {
	call Call
	tts  speech.TTS
	log  *slog.Logger

	mu     sync.Mutex
	active int
}

func (s *speaker) say(ctx context.Context, text string, lang i18n.Lang) {
	s.mu.Lock()
	s.active++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.active--
		s.mu.Unlock()
	}()
	err := s.tts.Synthesize(ctx, text, lang, audio.TelephonyRate, func(pcm []int16) error {
		return s.call.Play(ctx, pcm)
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		s.log.Error("tts.failed", "err", err)
	}
}

func (s *speaker) busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active > 0
}

func (s *speaker) interrupt() { _ = s.call.ClearPlayback() }

func hints(b *booking.Business) []string {
	h := []string{b.Name}
	for _, s := range b.Services {
		h = append(h, s.Name)
	}
	for _, s := range b.Staff {
		h = append(h, s.Name)
	}
	return h
}
