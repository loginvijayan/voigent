//go:build devspeech

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/voigent/voigent/internal/nlg"
)

// templateEditor serves the Tamil wording editor (web/templates.html, D-030).
// Localhost only: saves to the wording file and switches live calls to it.
type templateEditor struct {
	path   string
	rewarm func() // re-render voice pieces for changed lines
	mu     sync.Mutex
}

type tplKey struct {
	Key          string   `json:"key"`
	Placeholders []string `json:"placeholders"`
	Lines        []string `json:"lines"`
}

type tplDoc struct {
	Keys  []tplKey    `json:"keys"`
	Words nlg.TAWords `json:"words"`
}

func (t *templateEditor) get(w http.ResponseWriter, _ *http.Request) {
	data, err := os.ReadFile(t.path)
	if err != nil {
		data = nlg.DefaultTATemplates()
	}
	cur, err := nlg.ParseTATemplates(data)
	if err != nil {
		cur, _ = nlg.ParseTATemplates(nlg.DefaultTATemplates())
	}
	var doc tplDoc
	for _, k := range nlg.TATemplateKeys() {
		doc.Keys = append(doc.Keys, tplKey{k, nlg.TARequiredPlaceholders(k), cur.Templates[k]})
	}
	doc.Words = cur.Words
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(doc)
}

func (t *templateEditor) check(w http.ResponseWriter, r *http.Request) {
	var in struct{ Key, Line string }
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"problem": nlg.CheckTALine(in.Key, in.Line)})
}

const tplHeader = `# Tamil replies for the VoiGent receptionist — EDITABLE (http://127.0.0.1:8090/templates.html).
# Tone (founder decision D-030): neutral, polite spoken Tamil, like a good clinic/hospital call centre.
# Write everything in Tamil script (the voice can't read Latin letters). Keep the {placeholders}.
# A line may have several variants; the agent rotates them.

`

func (t *templateEditor) save(w http.ResponseWriter, r *http.Request) {
	var doc tplDoc
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&doc); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	out := nlg.TATemplates{Templates: map[string][]string{}, Words: doc.Words}
	for _, k := range doc.Keys {
		out.Templates[k.Key] = k.Lines
	}
	y, err := yaml.Marshal(out)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	data := append([]byte(tplHeader), y...)
	parsed, err := nlg.ParseTATemplates(data)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := os.WriteFile(t.path, data, 0o644); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	nlg.UseTATemplates(parsed)
	go t.rewarm()
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "saved"})
}
