package dialog

import (
	"strings"
	"time"
)

// Turn-taking (D-027 R2, R5): pure functions so they can be tested without audio.

// EndSilence is how long to wait after speech stops before ending the turn.
func (l *Lang) EndSilence(h EndHint, partial string) time.Duration {
	switch h {
	case HintConfirm:
		return 800 * time.Millisecond // plus the grace window in the voice loop
	case HintQuick:
		if l.completeQuick(partial) {
			return 350 * time.Millisecond
		}
	}
	if l.endsWithFiller(partial) {
		return time.Second
	}
	return 800 * time.Millisecond
}

// completeQuick: the partial already answers a slot-pick / non-commit question.
func (l *Lang) completeQuick(partial string) bool {
	if strings.TrimSpace(partial) == "" {
		return false
	}
	if l.ordinal(partial) != 0 || l.isYes(partial) || l.isNo(partial) {
		return true
	}
	if l.Parse != nil {
		p := l.Parse(partial)
		return p.Time != "" || p.Day != ""
	}
	return false
}

func (l *Lang) endsWithFiller(partial string) bool {
	w := words(partial)
	if len(w) == 0 {
		return false
	}
	last := w[len(w)-1]
	for _, f := range l.Fillers {
		fw := words(f)
		if len(fw) == 1 && fw[0] == last {
			return true
		}
		if len(fw) > 1 && strings.HasSuffix(strings.Join(w, " "), strings.Join(fw, " ")) {
			return true
		}
	}
	return false
}

// Overlap is the decision about caller speech while the agent is talking.
type Overlap int

const (
	OverlapPending     Overlap = iota // keep the agent ducked, keep listening
	OverlapBargeIn                    // stop the agent, handle what the caller says
	OverlapBackchannel                // restore volume, carry on
)

// ClassifyOverlap decides on speech heard while the agent speaks.
// dur is how long the caller has spoken; ended reports the caller has stopped.
func (l *Lang) ClassifyOverlap(partial string, dur time.Duration, ended bool) Overlap {
	if hasPhrase(partial, l.Hard) {
		return OverlapBargeIn // "no", "wait", "இல்லை" interrupt at any length
	}
	// Duration alone barges in after 0.6 s once real words are heard; with no
	// words yet (or only backchannel words) allow up to 1.0 s, because the
	// streaming recogniser emits nothing for "hmm" (live run 2026-12-02).
	limit := 600 * time.Millisecond
	if strings.TrimSpace(partial) == "" || l.isBackchannel(partial) {
		limit = time.Second
	}
	if dur > limit {
		return OverlapBargeIn
	}
	if ended {
		if strings.TrimSpace(partial) == "" || l.isBackchannel(partial) {
			return OverlapBackchannel
		}
		return OverlapBargeIn
	}
	return OverlapPending
}

// isBackchannel: every word of a short utterance belongs to a backchannel phrase.
func (l *Lang) isBackchannel(s string) bool {
	w := words(s)
	if len(w) == 0 || len(w) > 3 {
		return len(w) == 0
	}
	for i := 0; i < len(w); {
		matched := 0
		for _, b := range l.Backchannel {
			bw := words(b)
			if len(bw) > matched && i+len(bw) <= len(w) && strings.Join(w[i:i+len(bw)], " ") == strings.Join(bw, " ") {
				matched = len(bw)
			}
		}
		if matched == 0 {
			return false
		}
		i += matched
	}
	return true
}

// IsYesWord reports whether a short utterance is an affirmative (for a "yes"
// said over a non-commit question that counts once the agent stops).
func (l *Lang) IsYesWord(s string) bool { return l.isYes(s) }

// IsEmergencyText reports whether text triggers the emergency path.
func (l *Lang) IsEmergencyText(s string) bool { return l.isEmergency(s) }
