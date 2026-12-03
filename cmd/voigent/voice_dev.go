//go:build devspeech

// Development voice loop. Links the prebuilt sherpa-onnx libraries, which
// bundle espeak-ng (GPL-3.0), so it is behind the devspeech build tag and
// never part of a release binary (LOCAL_FIRST §12.4). Production TTS moves to
// a separate process / pre-rendered clips (D-025).
package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	sherpa "github.com/k2-fsa/sherpa-onnx-go-macos"

	"github.com/voigent/voigent/internal/clips"
	"github.com/voigent/voigent/internal/i18n"
	"github.com/voigent/voigent/internal/nlg"
)

//go:embed web
var webFS embed.FS

type speechEngines struct {
	vadCfg sherpa.VadModelConfig
	stt    *sherpa.OfflineRecognizer // final pass (Moonshine)
	online *sherpa.OnlineRecognizer  // partials + endpoint cues (streaming Zipformer, D-027 R1)
	tts    *sherpa.OfflineTts
	ttsMu  sync.Mutex
	sttMu  sync.Mutex
	clips  *clips.Cache // pre-rendered reply pieces (D-025)
	acks   []string     // neutral acknowledgements (R7)

	// Tamil: IndicConformer (final + pseudo-streaming partials) and an external
	// TTS sidecar used to render clips (MMS today: internal testing only).
	sttTA    *sherpa.OfflineRecognizer // final pass
	sttTAMu  sync.Mutex
	sttTAP   *sherpa.OfflineRecognizer // pseudo-streaming partials (own instance: never blocks the final pass)
	sttTAPMu sync.Mutex
	clipsTA  *clips.Cache
	acksTA   []string
	taTTS    string // sidecar URL; empty = Tamil voice unavailable
	taSTT    string // kili sidecar URL (Tanglish STT); empty = use IndicConformer
}

// lang-specific accessors
func (e *speechEngines) cache(lang string) *clips.Cache {
	if lang == "ta-IN" {
		return e.clipsTA
	}
	return e.clips
}
func (e *speechEngines) ackList(lang string) []string {
	if lang == "ta-IN" {
		return e.acksTA
	}
	return e.acks
}

// kili sends audio to the parakeet-tamil-kili sidecar (Tanglish output).
func (e *speechEngines) kili(samples []float32) (string, bool) {
	if e.taSTT == "" {
		return "", false
	}
	buf := make([]byte, len(samples)*2)
	for i, f := range samples {
		v := int16(math.Max(-1, math.Min(1, float64(f))) * 32767)
		buf[2*i], buf[2*i+1] = byte(v), byte(uint16(v)>>8)
	}
	resp, err := http.Post(e.taSTT+"/stt", "application/octet-stream", bytes.NewReader(buf))
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return strings.TrimSpace(string(b)), resp.StatusCode == http.StatusOK
}

func (e *speechEngines) transcribeLang(lang string, samples []float32) string {
	if lang != "ta-IN" {
		return e.transcribe(samples)
	}
	if t, ok := e.kili(samples); ok {
		return t
	}
	e.sttTAMu.Lock()
	defer e.sttTAMu.Unlock()
	s := sherpa.NewOfflineStream(e.sttTA)
	defer sherpa.DeleteOfflineStream(s)
	s.AcceptWaveform(16000, samples)
	e.sttTA.Decode(s)
	return strings.TrimSpace(s.GetResult().Text)
}

// partialTA decodes the growing buffer for pseudo-streaming partials.
func (e *speechEngines) partialTA(samples []float32) string {
	if t, ok := e.kili(samples); ok { // kili is fast enough for partials too
		return t
	}
	e.sttTAPMu.Lock()
	defer e.sttTAPMu.Unlock()
	s := sherpa.NewOfflineStream(e.sttTAP)
	defer sherpa.DeleteOfflineStream(s)
	s.AcceptWaveform(16000, samples)
	e.sttTAP.Decode(s)
	return strings.TrimSpace(s.GetResult().Text)
}

// synthTA calls the Tamil TTS sidecar (scripts/tts_server.py) on localhost.
func (e *speechEngines) synthTA(text string) []int16 {
	resp, err := http.Post(e.taTTS+"/tts", "text/plain; charset=utf-8", strings.NewReader(text))
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(uint16(b[2*i]) | uint16(b[2*i+1])<<8)
	}
	return out
}

func loadSpeech(models string) (*speechEngines, error) {
	e := &speechEngines{
		vadCfg: sherpa.VadModelConfig{
			SileroVad: sherpa.SileroVadModelConfig{
				Model: models + "/vad/silero_vad.onnx", Threshold: 0.5,
				// Short VAD hangover: end of turn is decided by our own endpointer (R2).
				MinSilenceDuration: 0.1, MinSpeechDuration: 0.15, WindowSize: 512, MaxSpeechDuration: 30,
			},
			SampleRate: 16000, NumThreads: 1,
		},
	}
	d := models + "/stt/sherpa-onnx-moonshine-base-en-int8/"
	e.stt = sherpa.NewOfflineRecognizer(&sherpa.OfflineRecognizerConfig{
		FeatConfig: sherpa.FeatureConfig{SampleRate: 16000, FeatureDim: 80},
		ModelConfig: sherpa.OfflineModelConfig{
			Moonshine: sherpa.OfflineMoonshineModelConfig{
				Preprocessor: d + "preprocess.onnx", Encoder: d + "encode.int8.onnx",
				UncachedDecoder: d + "uncached_decode.int8.onnx", CachedDecoder: d + "cached_decode.int8.onnx",
			},
			Tokens: d + "tokens.txt", NumThreads: 2,
		},
		DecodingMethod: "greedy_search",
	})
	z := models + "/stt/sherpa-onnx-streaming-zipformer-en-2023-06-26/"
	e.online = sherpa.NewOnlineRecognizer(&sherpa.OnlineRecognizerConfig{
		FeatConfig: sherpa.FeatureConfig{SampleRate: 16000, FeatureDim: 80},
		ModelConfig: sherpa.OnlineModelConfig{
			Transducer: sherpa.OnlineTransducerModelConfig{
				Encoder: z + "encoder-epoch-99-avg-1-chunk-16-left-128.int8.onnx",
				Decoder: z + "decoder-epoch-99-avg-1-chunk-16-left-128.int8.onnx",
				Joiner:  z + "joiner-epoch-99-avg-1-chunk-16-left-128.int8.onnx",
			},
			Tokens: z + "tokens.txt", NumThreads: 1,
		},
		DecodingMethod: "greedy_search",
	})
	k := models + "/tts/kokoro-multi-lang-v1_0/"
	e.tts = sherpa.NewOfflineTts(&sherpa.OfflineTtsConfig{Model: sherpa.OfflineTtsModelConfig{
		Kokoro: sherpa.OfflineTtsKokoroModelConfig{
			Model: k + "model.onnx", Voices: k + "voices.bin", Tokens: k + "tokens.txt",
			DataDir: k + "espeak-ng-data", Lexicon: k + "lexicon-us-en.txt", LengthScale: 1.0,
		},
		NumThreads: 2,
	}})
	if e.stt == nil || e.tts == nil || e.online == nil {
		return nil, fmt.Errorf("failed to load speech models from %s (run: make models)", models)
	}
	e.clips = &clips.Cache{Dir: models + "/clips/en-kokoro-v1.0-sid3", Voice: "kokoro-multi-lang-v1.0/sid3/1.0", Rate: 24000, Synth: e.synth}
	e.acks = []string{"One moment.", "Let me check."}

	ic := models + "/stt/indicconformer/"
	e.sttTA = sherpa.NewOfflineRecognizer(&sherpa.OfflineRecognizerConfig{
		FeatConfig:     sherpa.FeatureConfig{SampleRate: 16000, FeatureDim: 80},
		ModelConfig:    sherpa.OfflineModelConfig{NemoCTC: sherpa.OfflineNemoEncDecCtcModelConfig{Model: ic + "indicconformer-ta.int8.onnx"}, Tokens: ic + "indicconformer-tokens.txt", NumThreads: 2},
		DecodingMethod: "greedy_search",
	})
	e.sttTAP = sherpa.NewOfflineRecognizer(&sherpa.OfflineRecognizerConfig{
		FeatConfig:     sherpa.FeatureConfig{SampleRate: 16000, FeatureDim: 80},
		ModelConfig:    sherpa.OfflineModelConfig{NemoCTC: sherpa.OfflineNemoEncDecCtcModelConfig{Model: ic + "indicconformer-ta.int8.onnx"}, Tokens: ic + "indicconformer-tokens.txt", NumThreads: 1},
		DecodingMethod: "greedy_search",
	})
	if e.sttTA == nil || e.sttTAP == nil {
		return nil, fmt.Errorf("failed to load Tamil STT (IndicConformer)")
	}
	// Warm both Tamil recognisers so the first caller doesn't pay a cold start.
	silence := make([]float32, 16000)
	e.transcribeLang("ta-IN", silence)
	e.partialTA(silence)
	e.taTTS = "http://127.0.0.1:8092"
	if resp, err := http.Get("http://127.0.0.1:8093/health"); err == nil {
		resp.Body.Close()
		e.taSTT = "http://127.0.0.1:8093"
		fmt.Println("Tamil listener: parakeet-tamil-kili (Tanglish)")
	} else {
		fmt.Println("Tamil listener: IndicConformer (start `make stt-ta` for kili)")
	}
	e.clipsTA = &clips.Cache{Dir: models + "/clips/ta-mms-tam-seed0", Voice: "facebook/mms-tts-tam/seed0", Rate: 24000, Synth: e.synthTA}
	e.acksTA = []string{"ஒரு நிமிஷம்.", "பாக்குறேன்."}
	return e, nil
}

// synth renders text to 24 kHz int16 PCM. Kokoro speaker 3 is a US English female voice.
func (e *speechEngines) synth(text string) []int16 {
	e.ttsMu.Lock()
	defer e.ttsMu.Unlock()
	a := e.tts.Generate(text, 3, 1.0)
	out := make([]int16, len(a.Samples))
	for i, s := range a.Samples {
		out[i] = int16(math.Max(-1, math.Min(1, float64(s))) * 32767)
	}
	return out
}

func (e *speechEngines) transcribe(samples []float32) string {
	e.sttMu.Lock() // the final-pass recogniser is shared by speculation and turns
	defer e.sttMu.Unlock()
	s := sherpa.NewOfflineStream(e.stt)
	defer sherpa.DeleteOfflineStream(s)
	s.AcceptWaveform(16000, samples)
	e.stt.Decode(s)
	return strings.TrimSpace(s.GetResult().Text)
}

var sentenceEnd = regexp.MustCompile(`([.?!])\s+`)

func runLocalVoice(ctx context.Context, args []string) error {
	fset := flag.NewFlagSet("local-voice", flag.ExitOnError)
	path := fset.String("config", "config/business.example.yaml", "config file")
	llm := fset.String("llm", "http://127.0.0.1:8091", "llama-server URL")
	addr := fset.String("addr", "127.0.0.1:8090", "listen address (localhost only)")
	models := fset.String("models", "models", "models directory")
	phone := fset.String("caller", "+919800000001", "simulated caller number")
	tplTA := fset.String("templates-ta", "config/templates/ta.yaml", "editable Tamil wording (D-030)")
	_ = fset.Parse(args)
	if err := nlg.LoadTATemplatesFile(*tplTA); err != nil {
		return err
	}

	a, err := newLocalApp(ctx, *path, *llm, "voigent-local.log")
	if err != nil {
		return err
	}
	fmt.Println("loading speech models…")
	sp, err := loadSpeech(*models)
	if err != nil {
		return err
	}
	go func() { // render missing pieces in the background; cached on disk
		warmClips(a, sp, "en-IN")
		if resp, err := http.Get(sp.taTTS + "/health"); err == nil {
			resp.Body.Close()
			warmClips(a, sp, "ta-IN")
		} else {
			fmt.Println("Tamil voice sidecar not running (make tts-ta): Tamil replies will be silent")
		}
	}()

	sub, _ := fs.Sub(webFS, "web")
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(sub))
	mux.HandleFunc("GET /api/clinic", a.clinicAPI)
	mux.HandleFunc("POST /api/record", recordHandler(*models+"/testaudio/tanglish"))
	te := &templateEditor{path: *tplTA, rewarm: func() { warmClips(a, sp, "ta-IN") }}
	mux.HandleFunc("GET /api/templates/ta", te.get)
	mux.HandleFunc("POST /api/templates/ta/check", te.check)
	mux.HandleFunc("PUT /api/templates/ta", te.save)
	mux.HandleFunc("POST /api/say/ta", func(w http.ResponseWriter, r *http.Request) {
		text, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
		pcm := sp.synthTA(string(text))
		if len(pcm) == 0 {
			http.Error(w, "Tamil voice not running (make tts-ta)", http.StatusServiceUnavailable)
			return
		}
		b := make([]byte, 2*len(pcm))
		for i, v := range pcm {
			binary.LittleEndian.PutUint16(b[2*i:], uint16(v))
		}
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(wavBytes(b, 24000))
	})
	mux.HandleFunc("GET /ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil) // same-origin only by default
		if err != nil {
			return
		}
		defer conn.CloseNow()
		lang := langTag(r.URL.Query().Get("lang"))
		if err := voiceSession(r.Context(), conn, a, sp, *phone, lang); err != nil && !strings.Contains(err.Error(), "close") {
			a.log.Error("voice.session", "err", err)
		}
	})
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { <-ctx.Done(); _ = srv.Close() }()
	fmt.Printf("VoiGent voice (offline) → open http://%s in Chrome\n", *addr)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}

// recordHandler saves a test recording (16 kHz mono int16) with its reference
// text, for the speech-recogniser benchmark. Localhost only; stays on this Mac.
func recordHandler(dir string) http.HandlerFunc {
	var mu sync.Mutex
	return func(w http.ResponseWriter, r *http.Request) {
		id, text := r.URL.Query().Get("id"), r.URL.Query().Get("text")
		if id == "" || text == "" || strings.ContainsAny(id, "/.\\") {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		pcm, err := io.ReadAll(io.LimitReader(r.Body, 16000*2*60))
		if err != nil || len(pcm) < 3200 {
			http.Error(w, "no audio", http.StatusBadRequest)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		_ = os.MkdirAll(dir, 0o755)
		name := fmt.Sprintf("s%02s.wav", id)
		if err := writeWav(filepath.Join(dir, name), pcm, 16000); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		f, err := os.OpenFile(filepath.Join(dir, "refs.tsv"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "%s\t%s\n", name, text)
			f.Close()
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func writeWav(path string, pcm []byte, rate int) error {
	return os.WriteFile(path, wavBytes(pcm, rate), 0o644)
}

// wavBytes wraps 16-bit mono PCM in a WAV header.
func wavBytes(pcm []byte, rate int) []byte {
	h := make([]byte, 44)
	copy(h[0:], "RIFF")
	binary.LittleEndian.PutUint32(h[4:], uint32(36+len(pcm)))
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 1)
	binary.LittleEndian.PutUint16(h[22:], 1)
	binary.LittleEndian.PutUint32(h[24:], uint32(rate))
	binary.LittleEndian.PutUint32(h[28:], uint32(rate*2))
	binary.LittleEndian.PutUint16(h[32:], 2)
	binary.LittleEndian.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], uint32(len(pcm)))
	return append(h, pcm...)
}

// warmClips pre-renders the closed set of reply pieces (D-025): acknowledgements,
// the greeting, every bookable time, the next 14 days, doctors, services, FAQ
// answers, and the static parts of every template (all variants).
func warmClips(a *localApp, sp *speechEngines, lang string) {
	b := a.engine.Business()
	ta := lang == "ta-IN"
	timeF, dayF := nlg.Time, nlg.Day
	if ta {
		timeF, dayF = nlg.TimeTA, nlg.DayTA
	}
	var pieces []string
	pieces = append(pieces, sp.ackList(lang)...)
	pieces = append(pieces, a.cfg.Agent.GreetingFor(i18n.Lang(lang)))
	now := a.engine.Now()
	for h := 7; h <= 21; h++ {
		for mi := 0; mi < 60; mi += 15 {
			pieces = append(pieces, timeF(time.Date(2000, 1, 1, h, mi, 0, 0, time.UTC)))
		}
	}
	for i := 0; i < 15; i++ {
		pieces = append(pieces, dayF(now.AddDate(0, 0, i), now))
	}
	for _, s := range b.Staff {
		pieces = append(pieces, map[bool]string{true: s.NameTA, false: s.Name}[ta])
	}
	for _, s := range b.Services {
		pieces = append(pieces, map[bool]string{true: s.NameTA, false: s.Name}[ta])
	}
	if ta {
		for _, v := range append(mapValues(b.FAQTA), nlg.HoursTA(b), nlg.FeesTA(b), nlg.DoctorsTA(b), nlg.ServicesTA(b)) {
			pieces = append(pieces, nlg.NewTA(0).FAQ(v))
		}
		pieces = append(pieces, templatePiecesTA()...)
	} else {
		for _, v := range append(mapValues(b.FAQ), nlg.HoursEN(b), nlg.FeesEN(b), nlg.DoctorsEN(b), nlg.ServicesEN(b), "We're at "+b.Address+".") {
			pieces = append(pieces, nlg.NewEN(0).FAQ(v))
		}
		pieces = append(pieces, templatePieces()...)
	}
	cache := sp.cache(lang)
	t0, n := time.Now(), 0
	for _, p := range pieces {
		for _, sent := range splitSentences(p) {
			for _, piece := range clips.Split(sent) {
				if !cache.Has(piece) {
					cache.Get(piece)
					n++
				}
			}
		}
	}
	a.log.Info("clips.warm", "lang", lang, "rendered", n, "total", len(pieces), "secs", time.Since(t0).Seconds())
	fmt.Printf("clip cache ready (%s): %d new pieces rendered in %.0fs\n", lang, n, time.Since(t0).Seconds())
}

// templatePieces renders every English template with slot placeholders and
// returns the full replies; Split() later keeps only their static parts.
func templatePieces() []string {
	x := clips.Slot("x")
	xs := []string{x, x, x}
	var out []string
	for seed := int64(0); seed < 12; seed++ { // cover rotating variants
		e := nlg.NewEN(seed)
		out = append(out, e.AskHowHelp(), e.AskService(xs), e.AskDay(), e.Offer(x, xs, x), e.Offer(x, xs, ""),
			e.NoneThatDay(x, x, xs), e.NoneSoon(), e.TimeTaken(x, xs), e.AskPatient(), e.ReadBack(x, x, x, x, x),
			e.Booked(x, x), e.WhatToChange(), e.NoAppointments(), e.YourAppointments([]string{x}),
			e.WhichAppointment(xs), e.ConfirmCancel(x), e.Cancelled(), e.ConfirmReschedule(x, x, x, x, x),
			e.Rescheduled(x, x), e.RescheduleWhen(), e.AskMessage(), e.MessageTaken(), e.Emergency(x),
			e.NotUnderstood(), e.Technical(), e.Goodbye(), e.DoingNow(), e.NotDoneYet(), e.AskYesNo(),
			e.NotDoneYet()+" "+e.WhatToChange(), e.OfferCallback(), e.AnythingElse(),
			e.SlotFree(x, x, x)+" "+e.AskPatient(), e.AskPick(xs))
	}
	return out
}

// templatePiecesTA is templatePieces for the Tamil draft templates.
func templatePiecesTA() []string {
	x := clips.Slot("x")
	xs := []string{x, x, x}
	var out []string
	for seed := int64(0); seed < 12; seed++ {
		e := nlg.NewTA(seed)
		out = append(out, e.AskHowHelp(), e.AskService(xs), e.AskDay(), e.Offer(x, xs, x), e.Offer(x, xs, ""),
			e.NoneThatDay(x, x, xs), e.NoneSoon(), e.TimeTaken(x, xs), e.AskPatient(), e.ReadBack(x, x, x, x, x),
			e.Booked(x, x), e.WhatToChange(), e.NoAppointments(), e.YourAppointments([]string{x}),
			e.WhichAppointment(xs), e.ConfirmCancel(x), e.Cancelled(), e.ConfirmReschedule(x, x, x, x, x),
			e.Rescheduled(x, x), e.RescheduleWhen(), e.AskMessage(), e.MessageTaken(), e.Emergency("108"),
			e.NotUnderstood(), e.Technical(), e.Goodbye(), e.DoingNow(), e.NotDoneYet(), e.AskYesNo(),
			e.NotDoneYet()+" "+e.WhatToChange(), e.OfferCallback(), e.AnythingElse(),
			e.SlotFree(x, x, x)+" "+e.AskPatient(), e.AskPick(xs))
	}
	return out
}

func mapValues(m map[string]string) []string {
	var out []string
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// splitSentences splits a (marked) reply into sentences for incremental playback.
func splitSentences(text string) []string {
	var out []string
	for _, s := range strings.Split(sentenceEnd.ReplaceAllString(text, "$1\n"), "\n") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
