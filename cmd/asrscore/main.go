// Command asrscore compares speech-recogniser hypotheses against references
// (file<TAB>text TSVs) with one shared normalisation, so systems are scored
// the same way. Reports WER and CER; optional Tanglish normalisation of the
// hypothesis (Tamil-script English loanwords -> English).
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"
	"unicode"

	"github.com/voigent/voigent/internal/dialog"
)

func main() {
	refs := flag.String("refs", "", "reference TSV")
	tanglish := flag.Bool("tanglish", false, "apply the Tanglish normaliser to hypotheses")
	both := flag.Bool("both", false, "with -tanglish, also normalise references (script-agnostic scoring)")
	slots := flag.Bool("slots", false, "understanding check: do the agent's Tamil rules extract the same day/time/intent/FAQ from hypothesis and reference?")
	skip := flag.String("skip", "", "comma-separated clip ids to exclude")
	flag.Parse()
	ref := load(*refs)
	for _, k := range strings.Split(*skip, ",") {
		delete(ref, strings.TrimSpace(k))
	}
	if *slots {
		slotCheck(ref, flag.Args())
		return
	}
	fmt.Printf("%-34s %6s %6s %5s\n", "system", "WER%", "CER%", "clips")
	for _, h := range flag.Args() {
		hyp := load(h)
		var we, wn, ce, cn, n int
		for k, r := range ref {
			x, ok := hyp[k]
			if !ok {
				continue
			}
			if *tanglish {
				x = dialog.NormalizeTA(x)
				if *both {
					r = dialog.NormalizeTA(r)
				}
			}
			rw, xw := toks(r), toks(x)
			we += lev(rw, xw)
			wn += len(rw)
			rc, xc := []rune(strings.Join(rw, " ")), []rune(strings.Join(xw, " "))
			ce += levR(rc, xc)
			cn += len(rc)
			n++
		}
		fmt.Printf("%-34s %6.1f %6.1f %5d\n", strings.TrimSuffix(h[strings.LastIndex(h, "/")+1:], ".tsv"), 100*float64(we)/float64(wn), 100*float64(ce)/float64(cn), n)
	}
}

func load(p string) map[string]string {
	m := map[string]string{}
	f, err := os.Open(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if a, b, ok := strings.Cut(sc.Text(), "\t"); ok {
			m[strings.TrimSuffix(strings.TrimSuffix(a, ".pcm16.wav"), ".wav")] = b
		}
	}
	return m
}

// toks lower-cases and keeps letters, digits and combining marks.
func toks(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.Is(unicode.Mn, r) && !unicode.Is(unicode.Mc, r) && r != '\''
	})
}

func lev(a, b []string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev = cur
	}
	return prev[len(b)]
}

func levR(a, b []rune) int {
	x, y := make([]string, len(a)), make([]string, len(b))
	for i, r := range a {
		x[i] = string(r)
	}
	for i, r := range b {
		y[i] = string(r)
	}
	return lev(x, y)
}

// slotCheck compares what the Tamil rules understand from each transcript
// with what they understand from the reference sentence.
func slotCheck(ref map[string]string, files []string) {
	understand := func(s string) dialog.Parsed { return dialog.ParseTA(dialog.NormalizeTA(s)) }
	fmt.Printf("%-24s %s\n", "system", "clips understood the same as the reference")
	for _, h := range files {
		hyp := load(h)
		same, n := 0, 0
		var misses []string
		for k, r := range ref {
			want := understand(r)
			if want == (dialog.Parsed{}) {
				continue // nothing for the rules to extract (e.g. a name)
			}
			n++
			if got := understand(hyp[k]); got == want {
				same++
			} else {
				misses = append(misses, fmt.Sprintf("    %s want %+v got %+v", k, want, got))
			}
		}
		fmt.Printf("%-24s %d / %d\n", strings.TrimSuffix(h[strings.LastIndex(h, "/")+1:], ".tsv"), same, n)
		for _, m := range misses {
			fmt.Println(m)
		}
	}
}
