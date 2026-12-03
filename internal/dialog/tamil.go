package dialog

import "github.com/voigent/voigent/internal/nlg"

// Tamil returns the Tamil language pack. Keyword lists and replies are a
// CLAUDE DRAFT for internal testing; native review required (D-024 §13.4).
func Tamil(seed int64) *Lang {
	return &Lang{
		Code:    "ta-IN",
		Phrases: nlg.NewTA(seed),
		Format:  Formatter{Time: nlg.TimeTA, Day: nlg.DayTA},
		Yes: []string{"ஆமா", "ஆமாம்", "ஆமாங்க", "ஆஹ்", "ஆ", "சரி", "சரிங்க", "ஓகே", "ok", "okay", "yes", "கரெக்ட்", "correct",
			"பண்ணுங்க", "பண்ணிடுங்க", "பண்ணிடலாம்", "பண்ணலாம்", "போடுங்க", "போட்டுடுங்க", "போட்டுருங்க",
			"கண்டிப்பா", "புக் பண்ணுங்க", "புக் பண்ணிடுங்க", "சரியா இருக்கு", "ஓகே பண்ணுங்க"},
		No: []string{"இல்ல", "இல்லை", "வேண்டாம்", "வேணாம்", "no", "மாத்தணும்", "மாத்துங்க", "wait", "இருங்க", "நில்லுங்க"},
		Emergency: []string{"ரத்தம்", "ரத்தமா", "மயக்கம்", "மூச்சு விட முடியல", "நெஞ்சு வலி", "விபத்து", "ஆக்சிடென்ட்",
			"accident", "bleeding", "emergency", "அவசரம்"},
		Ordinals: map[string]int{"முதல்": 1, "முதலாவது": 1, "ஃபர்ஸ்ட்": 1, "first": 1, "ரெண்டாவது": 2, "இரண்டாவது": 2,
			"செகண்ட்": 2, "second": 2, "மூணாவது": 3, "மூன்றாவது": 3, "third": 3, "கடைசி": -1, "last": -1},
		DayCues: []string{"துமாரோ", "டுமாரோ", "டுடே", "இன்னைக்கு", "இன்று", "நாளைக்கு", "நாளை", "நாளன்னைக்கு", "திங்கள்", "செவ்வாய்", "புதன்", "வியாழன்",
			"வெள்ளி", "சனி", "ஞாயிறு", "today", "tomorrow", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"},
		TimeCues:  []string{"மணி", "மணிக்கு", "காலை", "மதியம்", "சாயங்காலம்", "மாலை", "ராத்திரி", "morning", "evening", "am", "pm"},
		Parse:     ParseTA,
		Normalize: NormalizeTA,
		NamePrefixes: []string{"இது", "பேஷண்ட்", "பேஷன்ட்", "பேரு", "பெயர்", "என்", "எங்க", "என்னோட", "பொண்ணு", "பையன்",
			"மகள்", "மகன்", "மனைவி", "அம்மா", "அப்பா", "பாட்டி", "தாத்தா", "தங்கச்சி", "தம்பி", "அக்கா", "அண்ணா", "நான்", "for"},
		NameSuffixes: [][2]string{{"வுக்கு", ""}, {"ுக்கு", "்"}, {"க்கு", ""}},
		Closings: []string{"போதும்", "இல்ல போதும்", "வேற எதுவும் இல்ல", "வேற ஒண்ணும் இல்ல", "வேற எதுவும் வேண்டாம்", "நன்றி",
			"தேங்க்ஸ்", "thanks", "bye", "பை", "சரி நன்றி", "no thanks", "that's all", "nothing else"},
		NameCues:    []string{"பேரு", "பெயர்", "பேர்", "name"},
		MessageCues: []string{"மெசேஜ்", "டாக்டர்கிட்ட", "திரும்ப கூப்பிட", "கூப்பிடச் சொல்லுங்க", "பேசணும்", "ஆள்கிட்ட", "message", "call back", "speak to"},
		Availability: []string{"ஃப்ரீ", "ஃப்ரீயா", "எப்போ வரலாம்", "நேரம் இருக்கா", "காலி", "அவைலபிள்", "available", "availability", "free", "எப்போ ஃப்ரீ",
			"slot இருக்கா", "இருக்குதா", "இருக்குல்ல"},
		Hard:        []string{"இல்ல", "இல்லை", "வேண்டாம்", "வேணாம்", "இருங்க", "நில்லுங்க", "wait", "no", "stop"},
		Backchannel: []string{"ம்", "ம்ம்", "சரி", "சரி சரி", "ஆமா", "அப்படியா", "ஓகே", "ok", "hmm", "hum"},
		Fillers:     []string{"அது வந்து", "வந்து", "அப்புறம்", "ம்ம்", "அது"},
	}
}
