// Package speech defines the STT and TTS provider interfaces. Providers are
// swappable per language so the week-2 bake-off decision (and later self-hosting) does
// not touch the rest of the system.
package speech

import (
	"context"
	"errors"
	"fmt"

	"github.com/voigent/voigent/internal/i18n"
)

// ErrNotConfigured is returned when no provider has been wired up.
var ErrNotConfigured = errors.New("speech provider not configured")

// Transcript is a streaming recognition result.
type Transcript struct {
	Text       string
	Lang       i18n.Lang // detected language; empty if the provider does not report it
	Final      bool      // end of utterance
	Confidence float64
}

// STTConfig configures one recognition stream.
type STTConfig struct {
	SampleRate int
	Languages  []i18n.Lang // candidate languages for auto-detection
	Hints      []string    // vocabulary boosts: business, service and staff names
}

// STTStream is one live recognition session (one per call).
type STTStream interface {
	Write(pcm []int16) error
	Results() <-chan Transcript // closed when the stream ends
	Close() error
}

// STT opens streaming recognition sessions.
type STT interface {
	Name() string
	Open(ctx context.Context, cfg STTConfig) (STTStream, error)
}

// TTS synthesises speech, streaming PCM chunks to out as they are produced.
// It must stop promptly when ctx is cancelled (barge-in).
type TTS interface {
	Name() string
	Synthesize(ctx context.Context, text string, lang i18n.Lang, sampleRate int, out func(pcm []int16) error) error
}

// New returns the STT and TTS for a provider name.
//
// Planned providers (see docs/MVP.md, decision A3):
//   - "sarvam":  Indic streaming STT/TTS API (ta/hi/en, code-mixed)
//   - "sherpa":  self-hosted sherpa-onnx (Silero VAD, Whisper/Moonshine/IndicConformer, Kokoro/Piper/Indic TTS)
func New(provider string) (STT, TTS, error) {
	switch provider {
	case "", "none":
		return unconfigured{}, unconfigured{}, nil
	default:
		return nil, nil, fmt.Errorf("speech provider %q not implemented yet", provider)
	}
}

type unconfigured struct{}

func (unconfigured) Name() string { return "none" }
func (unconfigured) Open(context.Context, STTConfig) (STTStream, error) {
	return nil, ErrNotConfigured
}
func (unconfigured) Synthesize(context.Context, string, i18n.Lang, int, func([]int16) error) error {
	return ErrNotConfigured
}
