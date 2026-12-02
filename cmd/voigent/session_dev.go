//go:build devspeech

package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/coder/websocket"
	sherpa "github.com/k2-fsa/sherpa-onnx-go-macos"

	"github.com/voigent/voigent/internal/clips"
	"github.com/voigent/voigent/internal/dialog"
	"github.com/voigent/voigent/internal/i18n"
	"github.com/voigent/voigent/internal/nlu"
)

// Real-time interactive voice session (D-027):
//   R1 streaming partials (Zipformer) + Moonshine final pass
//   R2 adaptive end of turn (EndSilence) + commit grace window
//   R3 speculative NLU on stable partials (exact-match reuse only)
//   R4 pre-rendered clips, R6 cancellable turns, R7 one neutral acknowledgement
//   R5 overlap handling: duck, then barge-in or backchannel
//
// Concurrency: the reader goroutine owns audio state; one worker goroutine
// owns the dialogue manager (mMu). The reader only reads atomics or uses
// TryLock, so audio is never blocked by a slow turn.

const (
	sampleRate  = 16000
	prerollSecs = 0.5
	graceWindow = 800 * time.Millisecond
)

type spec struct {
	partial  string
	keyReady chan struct{}
	key      string
	version  int
	cancel   context.CancelFunc
	done     chan struct{}
	res      nlu.Result
	err      error
}

type pseudoResult struct {
	gen  int
	text string
}

type job struct {
	audio     []float32
	partial   string
	speechEnd time.Time
	spokeOver bool
	spec      *spec
	text      string // pre-decided text (deferred "yes"); skips STT
	version   int    // for deferred jobs: only valid at this state version
	endWait   time.Duration
}

type session struct {
	ctx   context.Context
	a     *localApp
	sp    *speechEngines
	conn  *websocket.Conn
	m     *dialog.Manager
	lang  *dialog.Lang
	code  string // en-IN | ta-IN
	cache *clips.Cache
	acks  []string
	mMu   sync.Mutex

	// Tamil pseudo-streaming partials (R1-TA): IndicConformer re-decoded on
	// the growing buffer every 500 ms.
	pseudo     chan pseudoResult
	pseudoBusy atomic.Bool

	wmu sync.Mutex

	spMu          sync.Mutex
	speakingUntil time.Time

	hint    atomic.Int32 // dialog.EndHint published by the worker
	version atomic.Int64
	inUtt   atomic.Bool // caller currently speaking (for the grace window)

	tmu        sync.Mutex
	turnCancel context.CancelFunc

	jobs  chan job
	lost  string // words of a turn cancelled before it decided anything (worker-only)
	ackN  atomic.Int64
	stats struct {
		specStarted, specHit, bargeIns, backchannels, graceAborts atomic.Int64
	}
}

func voiceSession(ctx context.Context, conn *websocket.Conn, a *localApp, sp *speechEngines, phone, lang string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m, err := dialog.New(ctx, dialog.Deps{
		Engine: a.engine, Customers: a.customers, Callbacks: a.callbacks, NLU: a.nlu,
		EmergencyNumber: a.cfg.Agent.EmergencyNumber, Log: a.log, GraceCommit: true,
	}, langPack(lang), phone)
	if err != nil {
		return err
	}
	s := &session{ctx: ctx, a: a, sp: sp, conn: conn, m: m, lang: m.Lang(), code: lang, jobs: make(chan job, 8), turnCancel: func() {},
		cache: sp.cache(lang), acks: sp.ackList(lang), pseudo: make(chan pseudoResult, 1)}
	s.publish()

	go s.worker()
	defer close(s.jobs)

	s.send(map[string]string{"type": "state", "text": "listening", "cls": "live"})
	greeting := a.cfg.Agent.GreetingFor(i18n.Lang(lang))
	s.send(map[string]string{"type": "agent", "text": greeting})
	go func() {
		for _, st := range splitSentences(greeting) {
			s.speak(sp.clips.Speak(st))
		}
	}()
	defer func() {
		a.log.Info("session.stats", "spec_started", s.stats.specStarted.Load(), "spec_hit", s.stats.specHit.Load(),
			"barge_ins", s.stats.bargeIns.Load(), "backchannels", s.stats.backchannels.Load(), "grace_aborts", s.stats.graceAborts.Load())
	}()
	return s.read()
}

// ---------- output ----------

func (s *session) send(v any) {
	b, _ := json.Marshal(v)
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_ = s.conn.Write(s.ctx, websocket.MessageText, b)
}

func (s *session) speak(pcm []int16) {
	if len(pcm) == 0 {
		return
	}
	buf := make([]byte, len(pcm)*2)
	for i, v := range pcm {
		binary.LittleEndian.PutUint16(buf[i*2:], uint16(v))
	}
	s.wmu.Lock()
	_ = s.conn.Write(s.ctx, websocket.MessageBinary, buf)
	s.wmu.Unlock()
	s.spMu.Lock()
	start := time.Now()
	if s.speakingUntil.After(start) {
		start = s.speakingUntil
	}
	s.speakingUntil = start.Add(time.Duration(len(pcm)) * time.Second / 24000)
	s.spMu.Unlock()
}

func (s *session) speaking() bool {
	s.spMu.Lock()
	defer s.spMu.Unlock()
	return time.Now().Before(s.speakingUntil)
}

func (s *session) stopAudio() {
	s.spMu.Lock()
	s.speakingUntil = time.Time{}
	s.spMu.Unlock()
	s.send(map[string]string{"type": "clear"})
}

func (s *session) publish() {
	s.hint.Store(int32(s.m.EndHint()))
	s.version.Store(int64(s.m.Version()))
}

// ---------- reader: audio in, partials, end of turn, overlap ----------

func (s *session) read() error {
	vad := sherpa.NewVoiceActivityDetector(&s.sp.vadCfg, 30)
	defer sherpa.DeleteVoiceActivityDetector(vad)
	ost := sherpa.NewOnlineStream(s.sp.online)
	defer sherpa.DeleteOnlineStream(ost)

	var (
		preroll        []float32
		utt            []float32
		inUtt          bool
		uttStart       time.Time
		lastVoice      time.Time
		partial        string
		partialAt      time.Time
		overlapped     bool
		bargedIn       bool
		confirmOverlap bool
		curSpec        *spec
		deferred       *job
		uttGen         int
		lastPseudo     time.Time
	)
	maxPre := int(prerollSecs * sampleRate)

	for {
		typ, data, err := s.conn.Read(s.ctx)
		if err != nil {
			if curSpec != nil {
				curSpec.cancel()
			}
			return err
		}
		if typ != websocket.MessageBinary {
			continue
		}
		now := time.Now()
		f := make([]float32, len(data)/2)
		for i := range f {
			f[i] = float32(int16(binary.LittleEndian.Uint16(data[i*2:]))) / 32768
		}
		vad.AcceptWaveform(f)
		for !vad.IsEmpty() { // we segment ourselves; drain VAD segments
			vad.Pop()
		}
		speech := vad.IsSpeech()

		// Deferred "yes" said over a non-commit question: counts once the agent stops,
		// only if the dialogue state hasn't moved on (CA).
		if deferred != nil && !s.speaking() && !inUtt {
			if int64(deferred.version) == s.version.Load() {
				s.jobs <- *deferred
			}
			deferred = nil
		}

		if !inUtt {
			preroll = append(preroll, f...)
			if len(preroll) > maxPre {
				preroll = preroll[len(preroll)-maxPre:]
			}
			if !speech {
				continue
			}
			// Speech starts.
			inUtt, bargedIn, confirmOverlap = true, false, false
			uttGen++
			lastPseudo = now
			s.inUtt.Store(true)
			uttStart, lastVoice = now, now
			utt = append([]float32(nil), preroll...)
			partial, partialAt = "", now
			s.sp.online.Reset(ost)
			ost.AcceptWaveform(sampleRate, preroll)
			overlapped = s.speaking()
			if overlapped {
				s.send(map[string]string{"type": "duck"}) // R5: duck first, decide within 0.6 s
			} else {
				s.send(map[string]string{"type": "state", "text": "hearing you…", "cls": "speech"})
			}
			if curSpec != nil {
				curSpec.cancel()
				curSpec = nil
			}
			continue
		}

		// In an utterance.
		utt = append(utt, f...)
		if s.code == "ta-IN" {
			// Pseudo-streaming: re-decode the buffer every 500 ms (one at a time).
			select {
			case pr := <-s.pseudo:
				if s.lang.Normalize != nil {
					pr.text = s.lang.Normalize(pr.text)
				}
				if pr.gen == uttGen && pr.text != partial {
					partial, partialAt = pr.text, now
					s.send(map[string]string{"type": "partial", "text": partial})
				}
			default:
			}
			// Partials matter for short answers and "இல்ல"; skip once the buffer is long.
			if len(utt) < 5*sampleRate && now.Sub(lastPseudo) >= 500*time.Millisecond && s.pseudoBusy.CompareAndSwap(false, true) {
				lastPseudo = now
				buf, gen := append([]float32(nil), utt...), uttGen
				go func() {
					defer s.pseudoBusy.Store(false)
					t := s.sp.partialTA(buf)
					select {
					case s.pseudo <- pseudoResult{gen, t}:
					default:
					}
				}()
			}
		} else {
			ost.AcceptWaveform(sampleRate, f)
			for s.sp.online.IsReady(ost) {
				s.sp.online.Decode(ost)
			}
			if p := strings.ToLower(strings.TrimSpace(s.sp.online.GetResult(ost).Text)); p != partial {
				partial, partialAt = p, now
				s.send(map[string]string{"type": "partial", "text": partial})
			}
		}
		if speech {
			lastVoice = now
		}
		hint := dialog.EndHint(s.hint.Load())

		// R5: overlap while the agent speaks.
		// Voiced duration only: silence after "hmm" must not count as talking (live-run fix).
		if overlapped && !bargedIn && s.speaking() {
			switch s.lang.ClassifyOverlap(partial, lastVoice.Sub(uttStart), false) {
			case dialog.OverlapBargeIn:
				s.a.log.Info("overlap.bargein", "partial", partial, "dur_s", lastVoice.Sub(uttStart).Seconds())
				bargedIn = true
				s.stats.bargeIns.Add(1)
				s.stopAudio()
				s.cancelTurn()
			}
		}
		if overlapped && hint == dialog.HintConfirm {
			confirmOverlap = true // speech during a read-back never commits
		}

		// R3: speculate on a stable partial (300 ms), never for commits.
		if !overlapped && curSpec == nil && now.Sub(partialAt) >= 300*time.Millisecond && len(strings.Fields(partial)) >= 3 {
			if s.mMu.TryLock() {
				need := s.m.NeedsLLM(partial)
				last := s.m.LastPrompt()
				ver := s.m.Version()
				s.mMu.Unlock()
				if need {
					curSpec = s.speculate(last, append([]float32(nil), utt...), partial, ver)
				}
			}
		}
		if curSpec != nil && curSpec.partial != partial && now.Sub(partialAt) < 300*time.Millisecond {
			curSpec.cancel() // caller kept talking: the partial moved on
			curSpec = nil
		}

		// R2: adaptive end of turn.
		if speech {
			continue
		}
		wait := s.lang.EndSilence(hint, partial)
		silence := now.Sub(lastVoice) + 100*time.Millisecond // VAD hangover
		if silence < wait {
			continue
		}
		inUtt = false
		s.inUtt.Store(false)
		preroll = preroll[:0]
		speechEnd := lastVoice.Add(-100 * time.Millisecond)
		dur := lastVoice.Sub(uttStart)
		s.send(map[string]string{"type": "state", "text": "listening", "cls": "live"})

		if overlapped && !bargedIn {
			switch s.lang.ClassifyOverlap(partial, dur, true) {
			case dialog.OverlapBackchannel:
				s.a.log.Info("overlap.backchannel", "partial", partial, "dur_s", dur.Seconds())
				s.stats.backchannels.Add(1)
				s.send(map[string]string{"type": "unduck"})
				if s.lang.IsYesWord(partial) {
					// "yes" over a question: a read-back asks again (never commits);
					// a non-commit question counts once the agent stops.
					deferred = &job{text: partial, spokeOver: hint == dialog.HintConfirm, version: int(s.version.Load())}
				}
				continue
			default:
				s.stats.bargeIns.Add(1)
				s.stopAudio()
				s.cancelTurn()
			}
		} else if overlapped {
			s.send(map[string]string{"type": "unduck"})
		}
		s.jobs <- job{audio: utt, partial: partial, speechEnd: speechEnd, spokeOver: confirmOverlap, spec: curSpec, endWait: wait}
		curSpec = nil
		utt = nil
	}
}

// speculate transcribes the audio so far with the *final-pass* model and runs
// NLU on it. The key is that transcript, so the final pass over the same audio
// (plus trailing silence) usually matches exactly (R3, CA-L-B14).
func (s *session) speculate(last string, audio []float32, partial string, ver int) *spec {
	ctx, cancel := context.WithCancel(s.ctx)
	sp := &spec{partial: partial, version: ver, cancel: cancel, done: make(chan struct{}), keyReady: make(chan struct{})}
	s.stats.specStarted.Add(1)
	go func() {
		defer close(sp.done)
		text := s.sp.transcribeLang(s.code, audio)
		sp.key = norm(text)
		close(sp.keyReady)
		if ctx.Err() != nil || text == "" {
			sp.err = context.Canceled
			return
		}
		sp.res, sp.err = s.a.nlu.Extract(ctx, last, text)
	}()
	return sp
}

func (s *session) cancelTurn() {
	s.tmu.Lock()
	s.turnCancel()
	s.tmu.Unlock()
}

// ---------- worker: one turn at a time ----------

func (s *session) worker() {
	for j := range s.jobs {
		s.runTurn(j)
	}
}

func (s *session) runTurn(j job) {
	tctx, tcancel := context.WithCancel(s.ctx)
	s.tmu.Lock()
	s.turnCancel = tcancel
	s.tmu.Unlock()
	defer tcancel()

	if j.speechEnd.IsZero() {
		j.speechEnd = time.Now()
	}
	text, sttDur := j.text, time.Duration(0)
	if text == "" {
		t0 := time.Now()
		text = s.sp.transcribeLang(s.code, j.audio)
		sttDur = time.Since(t0)
		if s.lang.Normalize != nil {
			text = s.lang.Normalize(text)
		}
	}
	if strings.TrimSpace(text) == "" {
		if j.spec != nil {
			j.spec.cancel()
		}
		// Noise (a cough) interrupted the grace window and transcribed to
		// nothing: the caller heard "doing that now", so run the window again
		// rather than leaving the booking silently uncommitted (review #1).
		s.mMu.Lock()
		pending := s.m.InGrace()
		s.mMu.Unlock()
		if pending {
			s.graceCommit(tctx)
		}
		return
	}
	// A turn cancelled before deciding is never lost: merge its words (R6).
	if s.lost != "" {
		text, s.lost = s.lost+" "+text, ""
		if j.spec != nil {
			j.spec.cancel()
			j.spec = nil
		}
	}
	s.send(map[string]string{"type": "you", "text": text, "meta": fmt.Sprintf("end-of-turn wait %.2fs · heard in %.2fs", j.endWait.Seconds(), sttDur.Seconds())})

	// R7: one neutral acknowledgement if nothing is audible 0.7 s after end of
	// speech; never before the emergency message (checked on partial and final).
	var firstAudio time.Time
	var faMu sync.Mutex
	mark := func() {
		faMu.Lock()
		if firstAudio.IsZero() {
			firstAudio = time.Now()
		}
		faMu.Unlock()
	}
	ackDone := make(chan struct{})
	var acked atomic.Bool
	if !s.lang.IsEmergencyText(text) && !s.lang.IsEmergencyText(j.partial) {
		go func() {
			select {
			case <-ackDone:
			case <-tctx.Done():
			// Acknowledge only if the reply isn't ready 0.3 s after the turn ended
			// (the end-of-turn wait itself is 0.35–1.0 s, R2).
			case <-time.After(max(time.Until(j.speechEnd.Add(max(700*time.Millisecond, j.endWait+300*time.Millisecond))), 0)):
				n := s.ackN.Add(1)
				s.speak(s.cache.Get(s.acks[int(n)%len(s.acks)]))
				acked.Store(true)
				mark()
			}
		}()
	}

	// R3: reuse speculation only on an exact normalised match at the same state version.
	var pre *nlu.Result
	ver := 0
	if j.spec != nil {
		<-j.spec.keyReady
		s.a.log.Info("spec.check", "spec_key", j.spec.key, "final", norm(text), "match", j.spec.key == norm(text))
		if j.spec.key == norm(text) && j.spec.version == s.m.Version() {
			<-j.spec.done
			if j.spec.err == nil {
				pre, ver = &j.spec.res, j.spec.version
				s.stats.specHit.Add(1)
			}
		} else {
			j.spec.cancel()
		}
	}

	s.mMu.Lock()
	s.m.SetSpokeOver(j.spokeOver)
	reply := s.m.TurnSpeechWith(tctx, text, pre, ver)
	path := s.m.LastPath
	inGrace := s.m.InGrace()
	ended := s.m.Ended()
	s.publish()
	s.mMu.Unlock()
	if reply == "" {
		close(ackDone)
		s.lost = text // cancelled before deciding: carry the words forward
		return
	}
	sents := splitSentences(reply)
	if len(sents) > 0 {
		pcm := s.cache.Speak(sents[0])
		close(ackDone)
		s.speak(pcm)
		mark()
	} else {
		close(ackDone)
	}
	faMu.Lock()
	e2e := firstAudio.Sub(j.speechEnd)
	faMu.Unlock()
	s.send(map[string]string{"type": "agent", "text": clips.Strip(reply),
		"meta": fmt.Sprintf("%s · first audio %.2fs after you stopped%s", path, e2e.Seconds(), map[bool]string{true: " (ack)", false: ""}[acked.Load()])})
	// Dev build only: the local log keeps the caller's words for diagnosis.
	s.a.log.Info("turn", "lang", s.code, "heard", text, "reply", clips.Strip(reply), "path", path, "first_audio_s", e2e.Seconds(), "ack", acked.Load(),
		"end_wait_s", j.endWait.Seconds(), "stt_s", sttDur.Seconds(), "spec", pre != nil, "spoke_over", j.spokeOver)
	for _, st := range sents[min(1, len(sents)):] {
		if tctx.Err() != nil {
			return
		}
		s.speak(s.cache.Speak(st))
	}

	// The caller closed the call: let the goodbye finish playing, then hang up.
	if ended {
		s.spMu.Lock()
		until := s.speakingUntil
		s.spMu.Unlock()
		time.Sleep(time.Until(until) + 300*time.Millisecond)
		s.send(map[string]string{"type": "end"})
		_ = s.conn.Close(websocket.StatusNormalClosure, "call ended")
		return
	}

	// R2: commit grace window. Commit 0.8 s after the "doing that now" line
	// unless the caller starts speaking (their utterance then aborts it).
	if inGrace {
		s.graceCommit(tctx)
	}
	s.send(map[string]string{"type": "refresh"})
}

// graceCommit runs the commit grace window: it starts when the caller has
// *heard* "doing that now" (end of playback) and lasts 0.8 s. Speech aborts it;
// the next utterance then either aborts the commit (words) or, if it was only
// noise, re-runs this window (review #1).
func (s *session) graceCommit(tctx context.Context) {
	s.spMu.Lock()
	deadline := s.speakingUntil
	s.spMu.Unlock()
	if deadline.Before(time.Now()) {
		deadline = time.Now()
	}
	deadline = deadline.Add(graceWindow)
	for time.Now().Before(deadline) {
		if s.inUtt.Load() || tctx.Err() != nil {
			s.stats.graceAborts.Add(1)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.mMu.Lock()
	if !s.m.InGrace() { // already handled by a new utterance
		s.mMu.Unlock()
		return
	}
	done := s.m.FinishCommit(tctx)
	s.publish()
	s.mMu.Unlock()
	s.send(map[string]string{"type": "agent", "text": clips.Strip(done), "meta": "committed after grace window"})
	for _, st := range splitSentences(done) {
		s.speak(s.cache.Speak(st))
	}
	s.send(map[string]string{"type": "refresh"})
}

// norm lower-cases and keeps letters/digits so partials and finals compare.
func norm(s string) string {
	var b strings.Builder
	sp := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
			sp = false
		} else if !sp && b.Len() > 0 {
			b.WriteRune(' ')
			sp = true
		}
	}
	return strings.TrimSpace(b.String())
}
