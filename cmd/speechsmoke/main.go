//go:build devspeech

// Command speechsmoke is a step-0 check: Kokoro speaks a sentence, Moonshine
// transcribes it back, fully offline, with timings. Internal tool only: the
// prebuilt sherpa-onnx libraries bundle espeak-ng (GPL-3.0), so production TTS
// runs as a separate process (docs/LOCAL_FIRST.md §12.4).
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-macos"
)

func main() {
	text := flag.String("text", "Hello, this is Demo Dental Care. Doctor Priya is free tomorrow at five thirty in the evening. Shall I book it?", "sentence to speak")
	threads := flag.Int("threads", 2, "threads per model")
	flag.Parse()
	m := "models"

	// --- TTS: Kokoro ---
	t0 := time.Now()
	ttsCfg := sherpa.OfflineTtsConfig{Model: sherpa.OfflineTtsModelConfig{
		Kokoro: sherpa.OfflineTtsKokoroModelConfig{
			Model:       m + "/tts/kokoro-multi-lang-v1_0/model.onnx",
			Voices:      m + "/tts/kokoro-multi-lang-v1_0/voices.bin",
			Tokens:      m + "/tts/kokoro-multi-lang-v1_0/tokens.txt",
			DataDir:     m + "/tts/kokoro-multi-lang-v1_0/espeak-ng-data",
			Lexicon:     m + "/tts/kokoro-multi-lang-v1_0/lexicon-us-en.txt",
			LengthScale: 1.0,
		},
		NumThreads: *threads,
	}}
	tts := sherpa.NewOfflineTts(&ttsCfg)
	if tts == nil {
		fail("failed to load Kokoro")
	}
	defer sherpa.DeleteOfflineTts(tts)
	load := time.Since(t0)

	t1 := time.Now()
	audio := tts.Generate(*text, 0, 1.0)
	gen := time.Since(t1)
	dur := float64(len(audio.Samples)) / float64(audio.SampleRate)
	_ = audio.Save("/tmp/voigent-smoke.wav")
	fmt.Printf("TTS  Kokoro   load %.1fs | synth %.2fs for %.2fs audio | RTF %.2f | %d Hz -> /tmp/voigent-smoke.wav\n",
		load.Seconds(), gen.Seconds(), dur, gen.Seconds()/dur, audio.SampleRate)

	// --- STT: Moonshine ---
	t2 := time.Now()
	d := m + "/stt/sherpa-onnx-moonshine-base-en-int8/"
	sttCfg := sherpa.OfflineRecognizerConfig{
		FeatConfig: sherpa.FeatureConfig{SampleRate: 16000, FeatureDim: 80},
		ModelConfig: sherpa.OfflineModelConfig{
			Moonshine: sherpa.OfflineMoonshineModelConfig{
				Preprocessor:    d + "preprocess.onnx",
				Encoder:         d + "encode.int8.onnx",
				UncachedDecoder: d + "uncached_decode.int8.onnx",
				CachedDecoder:   d + "cached_decode.int8.onnx",
			},
			Tokens:     d + "tokens.txt",
			NumThreads: *threads,
		},
		DecodingMethod: "greedy_search",
	}
	rec := sherpa.NewOfflineRecognizer(&sttCfg)
	if rec == nil {
		fail("failed to load Moonshine")
	}
	defer sherpa.DeleteOfflineRecognizer(rec)
	sload := time.Since(t2)

	t3 := time.Now()
	s := sherpa.NewOfflineStream(rec)
	defer sherpa.DeleteOfflineStream(s)
	s.AcceptWaveform(audio.SampleRate, audio.Samples)
	rec.Decode(s)
	dec := time.Since(t3)
	fmt.Printf("STT  Moonshine load %.1fs | decode %.2fs for %.2fs audio | RTF %.2f\n", sload.Seconds(), dec.Seconds(), dur, dec.Seconds()/dur)
	fmt.Printf("IN : %s\nOUT: %s\n", *text, s.GetResult().Text)
}

func fail(msg string) { fmt.Fprintln(os.Stderr, msg); os.Exit(1) }
