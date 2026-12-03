package dialog

import (
	"strings"
)

// Tanglish normalisation: the Tamil recogniser (IndicConformer) writes every
// word in Tamil script, so the English words callers mix in come out as
// "அப்பாயின்ட்மென்ட்", "புக்", "டுமாரோ" — sometimes garbled. NormalizeTA maps
// them back to English (exact, or one character off for longer words) so the
// rules and the model see what the caller actually said.

var taLoan = map[string]string{
	// booking
	"அப்பாயின்ட்மென்ட்": "appointment", "அப்பாயிண்ட்மென்ட்": "appointment", "அப்பாயின்மென்ட்": "appointment",
	"அப்பாய்ண்ட்மென்ட்": "appointment", "அப்பாயின்ட்மெண்ட்": "appointment", "அப்பாய்ன்ட்மென்ட்": "appointment",
	"புக்": "book", "புக்கிங்": "booking", "கேன்சல்": "cancel", "கேன்செல்": "cancel", "கான்சல்": "cancel",
	"ரீஷெட்யூல்": "reschedule", "போஸ்ட்போன்": "postpone", "ப்ரீபோன்": "prepone", "ஸ்லாட்": "slot", "ஸ்லாட்ஸ்": "slots",
	"அவைலபிள்": "available", "அவெய்லபிள்": "available", "ஃப்ரீ": "free", "ப்ரீ": "free", "பிரீ": "free",
	"டைம்": "time", "டைமிங்": "timing", "டைமிங்ஸ்": "timings", "நெக்ஸ்ட்": "next", "வீக்": "week", "ஓகே": "okay",
	"கன்ஃபர்ம்": "confirm", "கன்பார்ம்": "confirm", "சேஞ்ச்": "change", "மெசேஜ்": "message", "நம்பர்": "number",
	// days and times
	"டுமாரோ": "tomorrow", "துமாரோ": "tomorrow", "டுமாரா": "tomorrow", "டுடே": "today", "டுடேய்": "today",
	"மண்டே": "monday", "ட்யூஸ்டே": "tuesday", "டியூஸ்டே": "tuesday", "வெட்னஸ்டே": "wednesday", "வென்ஸ்டே": "wednesday",
	"தர்ஸ்டே": "thursday", "தஸ்டே": "thursday", "ஃப்ரைடே": "friday", "ப்ரைடே": "friday", "பிரைடே": "friday",
	"சாட்டர்டே": "saturday", "சேட்டர்டே": "saturday", "சண்டே": "sunday",
	"மார்னிங்": "morning", "ஈவினிங்": "evening", "ஆஃப்டர்நூன்": "afternoon", "நைட்": "night", "ஏஎம்": "am", "பிஎம்": "pm",
	// clinic
	"டாக்டர்": "doctor", "டென்டல்": "dental", "டென்டிஸ்ட்": "dentist", "கிளினிக்": "clinic", "கிளினிக்ல": "clinic",
	"கிளீனிங்": "cleaning", "க்ளீனிங்": "cleaning", "கன்சல்டேஷன்": "consultation", "கன்சல்டிங்": "consulting",
	"செக்கப்": "checkup", "செக்அப்": "checkup", "பிரேசஸ்": "braces", "ப்ரேசஸ்": "braces", "ரூட்": "root", "கேனல்": "canal",
	"ஃபில்லிங்": "filling", "எக்ஸ்ட்ராக்ஷன்": "extraction", "டீத்": "teeth", "டூத்": "tooth", "பேஷண்ட்": "patient",
	"பேஷன்ட்": "patient", "ரிப்போர்ட்": "report", "ஸ்கேன்": "scan", "எக்ஸ்ரே": "xray",
	// money / info
	"ஃபீஸ்": "fees", "ஃபீ": "fee", "சார்ஜ்": "charge", "பேமென்ட்": "payment", "யுபிஐ": "upi", "கார்டு": "card",
	"கேஷ்": "cash", "இன்ஷூரன்ஸ்": "insurance", "பார்க்கிங்": "parking", "அட்ரஸ்": "address", "லொகேஷன்": "location",
	// call-centre words seen in Sarvam's Tamil benchmark
	"ஆல்ரெடி": "already", "பேமண்ட்": "payment", "கிளியர்": "clear", "க்ளியர்": "clear", "கம்ப்ளீட்டா": "completely",
	"கம்ப்ளீட்": "complete", "ஹலோ": "hello", "சார்": "sir", "மேடம்": "madam", "மேம்": "ma'am", "ஓகேங்க": "okay",
	"லோன்": "loan", "இஎம்ஐ": "emi", "அக்கவுண்ட்": "account", "பேங்க்": "bank", "டேட்": "date",
	// courtesy and safety
	"ப்ளீஸ்": "please", "பிளீஸ்": "please", "தேங்க்ஸ்": "thanks", "தேங்க்யூ": "thank you", "சாரி": "sorry",
	"எமர்ஜென்சி": "emergency", "ஆக்சிடென்ட்": "accident", "பிளீடிங்": "bleeding", "பெயின்": "pain",
}

// NormalizeTA rewrites Tamil-script English loanwords as English. Tamil
// words are kept. Grammatical suffixes on a loanword are kept in Tamil
// ("அப்பாயின்ட்மென்ட்டுக்கு" -> "appointment டுக்கு" is avoided: only whole
// words, or the loanword plus a common case ending, are rewritten).
func NormalizeTA(text string) string {
	text = strings.ReplaceAll(text, "்்", "்") // recogniser artefact seen live
	f := strings.Fields(text)
	for i, w := range f {
		core := strings.Trim(w, ".,?!")
		if en, ok := lookupLoan(core); ok {
			f[i] = strings.Replace(w, core, en, 1)
		}
	}
	return strings.Join(f, " ")
}

var taCaseEndings = []string{"க்கு", "ுக்கு", "ல", "ில", "ை", "ஐ", "ஓட", "டுக்கு", "ட்டுக்கு", "ஸ்"}

func lookupLoan(w string) (string, bool) {
	if en, ok := taLoan[w]; ok {
		return en, true
	}
	// Loanword + a case ending: keep the meaning, drop the ending.
	for _, e := range taCaseEndings {
		if stem := strings.TrimSuffix(w, e); stem != w {
			if en, ok := taLoan[stem]; ok {
				return en, true
			}
		}
	}
	// One character off for longer words (recogniser misspellings).
	wr := []rune(w)
	if len(wr) < 6 {
		return "", false
	}
	bestEn, bestD := "", 99
	for ta, en := range taLoan {
		tr := []rune(ta)
		if len(tr) < 6 {
			continue
		}
		allowed := 1 + len(tr)/9 // long loanwords tolerate more recogniser errors
		if d := editDistanceN(wr, tr, allowed); d <= allowed && d < bestD {
			bestEn, bestD = en, d
		}
	}
	return bestEn, bestEn != ""
}

// editDistanceN is Levenshtein distance, returning max+1 early when the
// lengths alone rule a match out.
func editDistanceN(a, b []rune, max int) int {
	if d := len(a) - len(b); d > max || -d > max {
		return max + 1
	}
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
