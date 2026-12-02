package dialog

import "github.com/voigent/voigent/internal/nlg"

// English returns the English language pack.
func English(seed int64) *Lang {
	return &Lang{
		Code:      "en-IN",
		Phrases:   nlg.NewEN(seed),
		Format:    Formatter{Time: nlg.Time, Day: nlg.Day},
		Yes:       EnglishKeywords.Yes,
		No:        EnglishKeywords.No,
		Emergency: EnglishKeywords.Emergency,
		Ordinals:  EnglishOrdinals,
		DayCues:   EnglishDayCues,
		TimeCues:  EnglishTimeCues,
		Parse:     ParseEN,
		Closings: []string{"no thanks", "no thank you", "nothing else", "that's all", "that is all", "that's it", "that is it",
			"bye", "goodbye", "bye bye", "thanks bye", "all good", "i'm good", "im good", "nothing", "no that's all", "that will be all"},
		MessageCues: []string{"message", "tell the doctor", "tell doctor", "call me back", "callback", "call back", "speak to", "talk to",
			"human", "person", "someone", "staff", "receptionist", "manager", "ask the doctor"},
		NameCues: []string{"name", "named", "called", "spelled", "it's for", "for my"},
		Availability: []string{"available", "availability", "free slot", "free slots", "free time", "earliest", "next appointment",
			"next slot", "when can i come", "any slot", "any slots", "open slot", "when are you free", "are you free", "when is the doctor"},
		Hard:        []string{"no", "wait", "stop", "hold on", "hang on", "nahi", "illa", "venaam", "இல்லை", "வேண்டாம்"},
		Backchannel: []string{"hmm", "hm", "hum", "mm", "mmm", "mhm", "uh huh", "aha", "ok", "okay", "ok ok", "yes", "yeah", "right", "sure", "uh huh", "sari", "ம்", "சரி", "சரி சரி", "ஆமா", "அப்படியா"},
		Fillers:     []string{"uh", "um", "er", "so", "and", "like", "matlab", "athu vanthu", "அது வந்து"},
		NamePrefixes: []string{"it's for", "it is for", "its for", "for", "the patient is", "patient is", "her name is", "his name is",
			"name is", "my name is", "it's", "it is", "my", "daughter", "son", "wife", "husband", "mother", "mom", "father", "dad",
			"grandmother", "grandfather", "sister", "brother", "child", "kid", "myself", "me", "i'm", "i am", "this is", "called", "named", "is"},
	}
}
