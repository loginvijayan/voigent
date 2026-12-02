package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/voigent/voigent/internal/booking"
	"github.com/voigent/voigent/internal/callback"
	"github.com/voigent/voigent/internal/config"
	"github.com/voigent/voigent/internal/customer"
	"github.com/voigent/voigent/internal/dialog"
	"github.com/voigent/voigent/internal/i18n"
	"github.com/voigent/voigent/internal/nlu"
)

// localApp is the fully offline stack: local LLM (llama-server) for
// understanding, code-side dialogue, templated replies (D-024).
type localApp struct {
	cfg       *config.Config
	log       *slog.Logger
	engine    *booking.Engine
	customers customer.Store
	callbacks *callback.Queue
	nlu       *nlu.Llama
}

func newLocalApp(ctx context.Context, cfgPath, llmURL, logFile string) (*localApp, error) {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, err
	}
	w := os.Stderr
	if logFile != "" {
		f, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return nil, err
		}
		w = f
	}
	a := &localApp{
		cfg:       cfg,
		log:       slog.New(slog.NewJSONHandler(w, nil)),
		engine:    booking.NewEngine(&cfg.Business, booking.NewMemStore()),
		customers: customer.NewMemStore(),
		callbacks: &callback.Queue{},
		nlu:       nlu.NewLlama(llmURL, &cfg.Business),
	}
	if err := a.nlu.Health(ctx); err != nil {
		return nil, fmt.Errorf("%w\nstart it with: make llm", err)
	}
	// Prefill the static prompt once so no caller pays the cold-start cost (CA).
	t := time.Now()
	if _, err := a.nlu.Extract(ctx, "", "hello"); err == nil {
		a.log.Info("llm.warm", "secs", time.Since(t).Seconds())
	}
	return a, nil
}

func (a *localApp) conversation(ctx context.Context, phone, lang string) (*dialog.Manager, error) {
	return dialog.New(ctx, dialog.Deps{
		Engine: a.engine, Customers: a.customers, Callbacks: a.callbacks, NLU: a.nlu,
		EmergencyNumber: a.cfg.Agent.EmergencyNumber, Log: a.log,
	}, langPack(lang), phone)
}

// langPack returns the language pack for "en" or "ta".
func langPack(code string) *dialog.Lang {
	if code == "ta" || code == "ta-IN" {
		return dialog.Tamil(time.Now().UnixNano())
	}
	return dialog.English(time.Now().UnixNano())
}

func langTag(code string) string {
	if code == "ta" || code == "ta-IN" {
		return "ta-IN"
	}
	return "en-IN"
}

// runLocalChat: type to the offline receptionist.
func runLocalChat(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("local-chat", flag.ExitOnError)
	path := fs.String("config", "config/business.example.yaml", "config file")
	llm := fs.String("llm", "http://127.0.0.1:8091", "llama-server URL")
	phone := fs.String("caller", "+919800000001", "simulated caller number")
	timing := fs.Bool("timing", true, "show per-turn latency")
	lang := fs.String("lang", "en", "conversation language: en | ta")
	_ = fs.Parse(args)

	a, err := newLocalApp(ctx, *path, *llm, "voigent-local.log")
	if err != nil {
		return err
	}
	m, err := a.conversation(ctx, *phone, *lang)
	if err != nil {
		return err
	}
	fmt.Printf("VoiGent offline — %s (%s). Commands: /schedule /callbacks /new (new conversation) /quit\n", a.cfg.Business.Name, langTag(*lang))
	fmt.Printf("agent> %s\n", a.cfg.Agent.GreetingFor(i18n.Lang(langTag(*lang))))
	in := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("you> ")
		if !in.Scan() {
			return nil
		}
		line := strings.TrimSpace(in.Text())
		switch line {
		case "":
			continue
		case "/quit":
			return nil
		case "/new":
			if m, err = a.conversation(ctx, *phone, *lang); err != nil {
				return err
			}
			fmt.Printf("agent> %s\n", a.cfg.Agent.GreetingFor(i18n.Lang(langTag(*lang))))
			continue
		case "/schedule":
			a.printSchedule(ctx)
			continue
		case "/callbacks":
			for _, t := range a.callbacks.Open() {
				urgent := ""
				if t.Urgent {
					urgent = "URGENT "
				}
				fmt.Printf("  #%d %s%s %s: %q\n", t.ID, urgent, t.Phone, t.Reason, t.Text)
			}
			continue
		}
		t := time.Now()
		reply := m.Turn(ctx, line)
		if *timing {
			fmt.Printf("agent> %s   [%.1fs, llm %.1fs]\n", reply, time.Since(t).Seconds(), a.nlu.LastDuration().Seconds())
		} else {
			fmt.Printf("agent> %s\n", reply)
		}
	}
}

// clinicAPI serves the owner view (K4 schedule, K5 callbacks) as JSON. Localhost only.
func (a *localApp) clinicAPI(w http.ResponseWriter, r *http.Request) {
	b := a.engine.Business()
	var sched []map[string]string
	appts, _ := a.engine.AllUpcoming(r.Context())
	for _, ap := range appts {
		svc, _ := b.Service(ap.ServiceID)
		st, _ := b.StaffByID(ap.StaffID)
		sched = append(sched, map[string]string{"when": ap.Start.Format("Mon 02 Jan 15:04"), "doctor": st.Name, "service": svc.Name, "patient": ap.PatientName})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"schedule": sched, "callbacks": a.callbacks.Open()})
}

func (a *localApp) printSchedule(ctx context.Context) {
	b := a.engine.Business()
	// All upcoming bookings across callers (owner view, K4).
	appts, _ := a.engine.AllUpcoming(ctx)
	if len(appts) == 0 {
		fmt.Println("  (no upcoming bookings)")
	}
	for _, ap := range appts {
		svc, _ := b.Service(ap.ServiceID)
		st, _ := b.StaffByID(ap.StaffID)
		fmt.Printf("  %s  %-14s %-22s %-10s %s\n", ap.Start.Format("Mon 02 Jan 15:04"), st.Name, svc.Name, ap.PatientName, ap.CustomerPhone)
	}
}
