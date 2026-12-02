// Package nlu turns one caller utterance into one structured Result (D-024):
// the local LLM only understands; code decides what to do and what to say.
package nlu

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/voigent/voigent/internal/booking"
)

// Intents the extractor may return.
const (
	IntentBook         = "book"
	IntentReschedule   = "reschedule"
	IntentCancel       = "cancel"
	IntentMyAppts      = "my_appointments"
	IntentFAQ          = "faq"
	IntentMessage      = "message"
	IntentHuman        = "human"
	IntentProvideInfo  = "provide_info"
	IntentYes          = "yes"
	IntentNo           = "no"
	IntentGreeting     = "greeting"
	IntentGoodbye      = "goodbye"
	IntentOther        = "other"
	IntentAvailability = "availability"
)

var intents = []string{IntentAvailability, IntentBook, IntentReschedule, IntentCancel, IntentMyAppts, IntentFAQ, IntentMessage,
	IntentHuman, IntentProvideInfo, IntentYes, IntentNo, IntentGreeting, IntentGoodbye, IntentOther}

// Result is the structured understanding of one utterance. Empty string = not said.
type Result struct {
	Intent      string `json:"intent"`
	Service     string `json:"service"`
	Doctor      string `json:"doctor"`
	Day         string `json:"day"`  // today|tomorrow|day_after_tomorrow|monday..sunday|YYYY-MM-DD
	Time        string `json:"time"` // HH:MM (24h) | morning | afternoon | evening
	PatientName string `json:"patient_name"`
	FAQ         string `json:"faq"`
	Message     string `json:"message"`
}

// Extractor understands an utterance given what the agent last asked.
type Extractor interface {
	Extract(ctx context.Context, lastPrompt, utterance string) (Result, error)
}

// Llama calls a local llama-server (OpenAI-compatible) with a JSON schema.
type Llama struct {
	URL     string // e.g. http://127.0.0.1:8091
	Client  *http.Client
	system  string
	schema  map[string]any
	lastDur atomic.Int64 // nanoseconds; shared by sessions and speculation (review #8)
}

// NewLlama builds an extractor for one business. The system prompt is
// deterministic so llama-server can reuse its cached prefix across turns.
func NewLlama(url string, b *booking.Business) *Llama {
	var svc, doc, svcIDs, docIDs, faqIDs []string
	for _, s := range b.Services {
		svc = append(svc, s.ID+"="+s.Name)
		svcIDs = append(svcIDs, s.ID)
	}
	for _, s := range b.Staff {
		doc = append(doc, s.ID+"="+s.Name)
		docIDs = append(docIDs, s.ID)
	}
	for k := range b.FAQ {
		faqIDs = append(faqIDs, k)
	}
	sort.Strings(faqIDs)

	system := fmt.Sprintf(`You understand callers of %s, a clinic. Output only JSON for the caller's latest words.
Services: %s.
Doctors: %s.
FAQ topics: %s, hours, address, fees, doctors, services.
intent: availability (asks when there is a free slot), book, reschedule, cancel, my_appointments, faq, message (ONLY when the caller asks to leave a message or wants a call back), human (asks for a person), provide_info (answers the agent's question), yes, no, greeting, goodbye (no thanks, nothing else, bye), other.
day: today, tomorrow, day_after_tomorrow, a weekday name (monday..sunday), or YYYY-MM-DD.
time: HH:MM in 24-hour time, or morning, afternoon, evening.
patient_name: only the name of the person the appointment is for.
message: the message text, only for intent message.
Leave out anything the caller did not say. Never guess or fill in examples.
Examples:
Caller: I need a cleaning tomorrow evening -> {"intent":"book","service":"cleaning","day":"tomorrow","time":"evening"}
Agent asked: Which time suits you? Caller: the first one -> {"intent":"provide_info"}
Agent asked: May I have the patient's name? Caller: it's for my son Arun -> {"intent":"provide_info","patient_name":"Arun"}
Caller: can I move my appointment to Friday at 10 -> {"intent":"reschedule","day":"friday","time":"10:00"}
Caller: yes please -> {"intent":"yes"}
Caller: நாளைக்கு காலை பல் சுத்தம் பண்ணணும் -> {"intent":"book","service":"cleaning","day":"tomorrow","time":"morning"}
Callers may speak Tamil, English or a mix; extract the same fields.`,
		b.Name, strings.Join(svc, ", "), strings.Join(doc, ", "), strings.Join(faqIDs, ", "))

	str := map[string]any{"type": "string"}
	enum := func(vals []string) map[string]any {
		return map[string]any{"type": "string", "enum": append([]string{""}, vals...)}
	}
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"intent":       map[string]any{"type": "string", "enum": intents},
			"service":      enum(svcIDs),
			"doctor":       enum(docIDs),
			"day":          str,
			"time":         str,
			"patient_name": str,
			"faq":          enum(append(faqIDs, "hours", "address", "fees", "doctors", "services")),
			"message":      str,
		},
		"required":             []string{"intent"}, // optional fields: a small model fills required ones with guesses
		"additionalProperties": false,
	}
	return &Llama{URL: url, Client: &http.Client{Timeout: 60 * time.Second}, system: system, schema: schema}
}

// LastDuration is the duration of the most recent completed Extract.
func (l *Llama) LastDuration() time.Duration { return time.Duration(l.lastDur.Load()) }

// Health reports whether llama-server is up.
func (l *Llama) Health(ctx context.Context) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, l.URL+"/health", nil)
	resp, err := l.Client.Do(req)
	if err != nil {
		return fmt.Errorf("llama-server not reachable at %s: %w", l.URL, err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("llama-server not ready (%s)", resp.Status)
	}
	return nil
}

// Extract runs one constrained LLM call.
func (l *Llama) Extract(ctx context.Context, lastPrompt, utterance string) (Result, error) {
	user := "Caller: " + utterance
	if lastPrompt != "" {
		user = "Agent asked: " + lastPrompt + "\n" + user
	}
	body := map[string]any{
		"messages": []map[string]string{
			{"role": "system", "content": l.system},
			{"role": "user", "content": user},
		},
		"temperature":          0,
		"max_tokens":           120,
		"cache_prompt":         true,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
		"response_format": map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": "understanding", "schema": l.schema},
		},
	}
	body["stream"] = true // cancelling ctx closes the connection, which aborts generation (D-027 R3)
	buf, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.URL+"/v1/chat/completions", bytes.NewReader(buf))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	t := time.Now()
	resp, err := l.Client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return Result{}, fmt.Errorf("llama-server %s: %s", resp.Status, b)
	}
	var content strings.Builder
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil {
			return Result{}, fmt.Errorf("llama-server: %s", chunk.Error.Message)
		}
		for _, c := range chunk.Choices {
			content.WriteString(c.Delta.Content)
		}
	}
	if err := sc.Err(); err != nil {
		return Result{}, err
	}
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	l.lastDur.Store(int64(time.Since(t)))
	var r Result
	if err := json.Unmarshal([]byte(content.String()), &r); err != nil {
		return Result{}, fmt.Errorf("invalid JSON from model: %w", err)
	}
	return r, nil
}
