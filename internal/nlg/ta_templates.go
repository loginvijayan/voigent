package nlg

import (
	_ "embed"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"unicode"

	"gopkg.in/yaml.v3"
)

// Tamil wording lives in a YAML file the founder (or a native writer) edits
// on the templates page (D-030); code only fills the {placeholders}.

//go:embed ta_default.yaml
var taDefaultYAML []byte

// TATemplates is one loaded set of Tamil wording.
type TATemplates struct {
	Templates map[string][]string `yaml:"templates"`
	Words     TAWords             `yaml:"words"`
}

// TAWords are the words used to speak times, days and lists.
type TAWords struct {
	Morning     string   `yaml:"morning"`
	Afternoon   string   `yaml:"afternoon"`
	Evening     string   `yaml:"evening"`
	Night       string   `yaml:"night"`
	At          string   `yaml:"at"`
	Half        string   `yaml:"half"`
	QuarterPast string   `yaml:"quarter_past"`
	QuarterTo   string   `yaml:"quarter_to"`
	Today       string   `yaml:"today"`
	Tomorrow    string   `yaml:"tomorrow"`
	DayAfter    string   `yaml:"day_after"`
	Or          string   `yaml:"or"`
	Hours       []string `yaml:"hours"`
	Weekdays    []string `yaml:"weekdays"` // Sunday first
}

// taPlaceholders lists every template key and the placeholders it must keep.
var taPlaceholders = map[string][]string{
	"ask_how_help": nil, "ask_service": {"services"}, "ask_day": nil,
	"offer": {"day", "times"}, "offer_doctor": {"day", "doctor", "times"},
	"none_that_day": {"day", "next", "times"}, "none_soon": nil, "time_taken": {"time", "times"},
	"slot_free": {"day", "time"}, "ask_pick": {"times"}, "ask_patient": nil,
	"read_back": {"patient", "day", "time", "doctor", "service"}, "booked": {"day", "time"},
	"what_to_change": nil, "no_appointments": nil, "your_appointments": {"items"},
	"which_appointment": {"items"}, "confirm_cancel": {"desc"}, "cancelled": nil,
	"confirm_reschedule": {"from", "day", "time"}, "rescheduled": {"day", "time"},
	"reschedule_when": nil, "faq": {"answer"}, "ask_message": nil, "message_taken": nil,
	"offer_callback": nil, "anonymous": nil, "anything_else": nil, "emergency": {"number"},
	"not_understood": nil, "technical": nil, "goodbye": nil, "doing_now": nil,
	"not_done_yet": nil, "ask_yes_no": nil,
}

// TATemplateKeys returns every template key, sorted.
func TATemplateKeys() []string {
	var k []string
	for key := range taPlaceholders {
		k = append(k, key)
	}
	sort.Strings(k)
	return k
}

// TARequiredPlaceholders returns the placeholders a key's lines must keep.
func TARequiredPlaceholders(key string) []string { return taPlaceholders[key] }

var placeholderRE = regexp.MustCompile(`\{([a-z_]+)\}`)

// ParseTATemplates parses and checks a wording file. Every key must be
// present with at least one line, each line must keep its required
// placeholders and use no unknown ones, and nothing may be in Latin letters
// (the Tamil voice can't read them).
func ParseTATemplates(data []byte) (*TATemplates, error) {
	var t TATemplates
	if err := yaml.Unmarshal(data, &t); err != nil {
		return nil, fmt.Errorf("not valid YAML: %w", err)
	}
	var problems []string
	for _, key := range TATemplateKeys() {
		lines := t.Templates[key]
		if len(lines) == 0 {
			problems = append(problems, key+": missing")
			continue
		}
		for i, l := range lines {
			if p := CheckTALine(key, l); p != "" {
				problems = append(problems, fmt.Sprintf("%s line %d: %s", key, i+1, p))
			}
		}
	}
	for key := range t.Templates {
		if _, ok := taPlaceholders[key]; !ok {
			problems = append(problems, key+": unknown key")
		}
	}
	w := t.Words
	if len(w.Hours) != 12 {
		problems = append(problems, "words.hours: need 12 hour words (1 to 12)")
	}
	if len(w.Weekdays) != 7 {
		problems = append(problems, "words.weekdays: need 7 days, Sunday first")
	}
	for name, v := range map[string]string{"morning": w.Morning, "afternoon": w.Afternoon, "evening": w.Evening,
		"night": w.Night, "at": w.At, "half": w.Half, "today": w.Today, "tomorrow": w.Tomorrow,
		"day_after": w.DayAfter, "or": w.Or} {
		if strings.TrimSpace(v) == "" {
			problems = append(problems, "words."+name+": missing")
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return nil, fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return &t, nil
}

// CheckTALine returns what's wrong with one line, or "".
func CheckTALine(key, line string) string {
	if strings.TrimSpace(line) == "" {
		return "empty"
	}
	have := map[string]bool{}
	for _, m := range placeholderRE.FindAllStringSubmatch(line, -1) {
		have[m[1]] = true
	}
	allowed := map[string]bool{}
	for _, p := range taPlaceholders[key] {
		allowed[p] = true
		if !have[p] {
			return "must keep {" + p + "}"
		}
	}
	if key == "slot_free" || key == "confirm_reschedule" {
		allowed["doctor"] = true // optional
	}
	for p := range have {
		if !allowed[p] {
			return "unknown placeholder {" + p + "}"
		}
	}
	for _, r := range placeholderRE.ReplaceAllString(line, "") {
		if r < unicode.MaxASCII && unicode.IsLetter(r) {
			return "write English words in Tamil script (the voice can't read Latin letters)"
		}
	}
	return ""
}

var taCurrent atomic.Pointer[TATemplates]

func init() {
	t, err := ParseTATemplates(taDefaultYAML)
	if err != nil {
		panic("built-in Tamil wording is invalid: " + err.Error())
	}
	taCurrent.Store(t)
}

// DefaultTATemplates returns the built-in wording file.
func DefaultTATemplates() []byte { return taDefaultYAML }

// UseTATemplates switches all Tamil replies to t (safe while calls run).
func UseTATemplates(t *TATemplates) { taCurrent.Store(t) }

// LoadTATemplatesFile loads and switches to a wording file, creating it from
// the built-in wording if it doesn't exist yet.
func LoadTATemplatesFile(path string) error {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return os.WriteFile(path, taDefaultYAML, 0o644)
	}
	if err != nil {
		return err
	}
	t, err := ParseTATemplates(data)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	UseTATemplates(t)
	return nil
}

func taT() *TATemplates { return taCurrent.Load() }

// render fills one (rotating) line of key with vals. An empty optional value
// leaves no double spaces behind.
func (e *TA) render(key string, vals map[string]string) string {
	lines := taT().Templates[key]
	s := lines[e.rnd.Intn(len(lines))]
	s = placeholderRE.ReplaceAllStringFunc(s, func(m string) string { return vals[m[1:len(m)-1]] })
	s = strings.Join(strings.Fields(s), " ")
	return strings.NewReplacer(" ,", ",", " .", ".", " ?", "?").Replace(s)
}
