//go:build devspeech

// Command sttbench transcribes a folder of 16 kHz PCM WAVs listed in refs.tsv
// (file<TAB>reference) with IndicConformer (NeMo CTC via sherpa-onnx) and
// reports CER and real-time factor. Step-0/1 internal tool.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-macos"
)

func main() {
	dir := flag.String("dir", "models/testaudio/fleurs-ta", "folder with refs.tsv and *.pcm16.wav")
	model := flag.String("model", "models/stt/indicconformer/indicconformer-ta.int8.onnx", "NeMo CTC model")
	tokens := flag.String("tokens", "models/stt/indicconformer/indicconformer-tokens.txt", "tokens file")
	threads := flag.Int("threads", 4, "threads")
	out := flag.String("out", "", "write hypotheses as file<TAB>text to this path")
	flag.Parse()

	t0 := time.Now()
	rec := sherpa.NewOfflineRecognizer(&sherpa.OfflineRecognizerConfig{
		FeatConfig: sherpa.FeatureConfig{SampleRate: 16000, FeatureDim: 80},
		ModelConfig: sherpa.OfflineModelConfig{
			NemoCTC:    sherpa.OfflineNemoEncDecCtcModelConfig{Model: *model},
			Tokens:     *tokens,
			NumThreads: *threads,
		},
		DecodingMethod: "greedy_search",
	})
	if rec == nil {
		fmt.Fprintln(os.Stderr, "failed to load model")
		os.Exit(1)
	}
	defer sherpa.DeleteOfflineRecognizer(rec)
	fmt.Printf("model load %.1fs\n", time.Since(t0).Seconds())

	f, err := os.Open(filepath.Join(*dir, "refs.tsv"))
	if err != nil {
		panic(err)
	}
	defer f.Close()
	var hyps []string
	var totErr, totLen int
	var totAudio, totDec float64
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		parts := strings.SplitN(sc.Text(), "\t", 2)
		if len(parts) != 2 {
			continue
		}
		wav := filepath.Join(*dir, strings.TrimSuffix(parts[0], ".wav")+".pcm16.wav")
		w := sherpa.ReadWave(wav)
		if w == nil {
			fmt.Println("cannot read", wav)
			continue
		}
		s := sherpa.NewOfflineStream(rec)
		t := time.Now()
		s.AcceptWaveform(w.SampleRate, w.Samples)
		rec.Decode(s)
		dec := time.Since(t).Seconds()
		hyp := s.GetResult().Text
		sherpa.DeleteOfflineStream(s)
		hyps = append(hyps, parts[0]+"\t"+strings.TrimSpace(hyp))

		ref, h := norm(parts[1]), norm(hyp)
		e := lev([]rune(ref), []rune(h))
		dur := float64(len(w.Samples)) / float64(w.SampleRate)
		totErr += e
		totLen += len([]rune(ref))
		totAudio += dur
		totDec += dec
		fmt.Printf("\n%s  %.1fs audio, decode %.2fs, CER %.1f%%\n REF: %s\n HYP: %s\n", parts[0], dur, dec, 100*float64(e)/float64(len([]rune(ref))), ref, h)
	}
	if *out != "" {
		_ = os.WriteFile(*out, []byte(strings.Join(hyps, "\n")+"\n"), 0o644)
	}
	fmt.Printf("\nOVERALL CER %.1f%% over %d chars | RTF %.2f\n", 100*float64(totErr)/float64(totLen), totLen, totDec/totAudio)
}

// norm lower-cases, drops punctuation and collapses spaces.
func norm(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r):
			b.WriteRune(r)
			space = false
		case unicode.IsSpace(r) && !space && b.Len() > 0:
			b.WriteRune(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

func lev(a, b []rune) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}
