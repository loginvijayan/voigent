// Package audio has codec and signal helpers for telephony audio
// (8 kHz mono, G.711 µ-law on the wire, 16-bit PCM internally).
package audio

import "math"

const (
	// TelephonyRate is the PSTN sample rate.
	TelephonyRate = 8000
	// FrameSamples is 20 ms at 8 kHz.
	FrameSamples = 160

	mulawBias = 0x84
	mulawClip = 32635
)

// MulawEncode converts one 16-bit PCM sample to G.711 µ-law.
func MulawEncode(s int16) byte {
	sample := int(s)
	sign := 0
	if sample < 0 {
		sign = 0x80
		sample = -sample
	}
	if sample > mulawClip {
		sample = mulawClip
	}
	sample += mulawBias
	exponent := 7
	for mask := 0x4000; sample&mask == 0 && exponent > 0; mask >>= 1 {
		exponent--
	}
	mantissa := (sample >> (exponent + 3)) & 0x0F
	return ^byte(sign | exponent<<4 | mantissa)
}

// MulawDecode converts one G.711 µ-law byte to 16-bit PCM.
func MulawDecode(u byte) int16 {
	u = ^u
	exponent := int(u>>4) & 0x07
	sample := ((int(u&0x0F) << 3) + mulawBias) << exponent
	sample -= mulawBias
	if u&0x80 != 0 {
		return int16(-sample)
	}
	return int16(sample)
}

// DecodeMulaw converts a µ-law buffer to PCM.
func DecodeMulaw(b []byte) []int16 {
	out := make([]int16, len(b))
	for i, u := range b {
		out[i] = MulawDecode(u)
	}
	return out
}

// EncodeMulaw converts PCM to a µ-law buffer.
func EncodeMulaw(pcm []int16) []byte {
	out := make([]byte, len(pcm))
	for i, s := range pcm {
		out[i] = MulawEncode(s)
	}
	return out
}

// RMS returns the root-mean-square level of a frame (0..32768).
func RMS(frame []int16) float64 {
	if len(frame) == 0 {
		return 0
	}
	var sum float64
	for _, s := range frame {
		f := float64(s)
		sum += f * f
	}
	return math.Sqrt(sum / float64(len(frame)))
}

// EnergyVAD is a minimal energy-based voice activity detector used to detect
// barge-in quickly. Replace with Silero VAD (ONNX) for production accuracy.
type EnergyVAD struct {
	Threshold   float64 // RMS level treated as speech, e.g. 800
	MinSpeechMs int     // speech must last this long to count, e.g. 120
	speechMs    int
}

// Speaking feeds one frame and reports whether sustained speech is present.
func (v *EnergyVAD) Speaking(frame []int16, frameMs int) bool {
	if RMS(frame) >= v.Threshold {
		v.speechMs += frameMs
	} else {
		v.speechMs = 0
	}
	return v.speechMs >= v.MinSpeechMs
}
