// Command voigent runs the VoiGent front-office voice agent.
//
//	voigent chat  -config config/business.example.yaml   # text-mode agent (no telephony/speech)
//	voigent serve -config config/business.example.yaml   # HTTP server for telephony webhooks
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/voigent/voigent/internal/agent"
	"github.com/voigent/voigent/internal/booking"
	"github.com/voigent/voigent/internal/config"
	"github.com/voigent/voigent/internal/customer"
	"github.com/voigent/voigent/internal/followup"
	"github.com/voigent/voigent/internal/i18n"
	"github.com/voigent/voigent/internal/speech"
	"github.com/voigent/voigent/internal/telephony/twilio"
	"github.com/voigent/voigent/internal/voice"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: voigent <local-chat|chat|serve> [-config path]")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch os.Args[1] {
	case "chat":
		err = runChat(ctx, os.Args[2:])
	case "serve":
		err = runServe(ctx, os.Args[2:])
	case "local-chat":
		err = runLocalChat(ctx, os.Args[2:])
	case "local-voice":
		err = runLocalVoice(ctx, os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// app wires the modules together. In production the in-memory stores are
// replaced by Postgres implementations of the same interfaces.
type app struct {
	cfg       *config.Config
	log       *slog.Logger
	engine    *booking.Engine
	customers customer.Store
	followups *followup.Scheduler
	brain     *agent.Brain
}

func newApp(ctx context.Context, path string, logLevel slog.Level) (*app, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel}))
	a := &app{
		cfg:       cfg,
		log:       log,
		engine:    booking.NewEngine(&cfg.Business, booking.NewMemStore()),
		customers: customer.NewMemStore(),
		followups: followup.NewScheduler(followup.LogNotifier{Log: log}, log),
		brain: agent.NewBrain(anthropic.NewClient(), agent.Config{
			Model: cfg.Agent.Model, Effort: cfg.Agent.Effort, MaxTokens: cfg.Agent.MaxTokens,
		}, log),
	}
	go a.followups.Run(ctx, 30*time.Second)
	return a, nil
}

func (a *app) persona() agent.Persona {
	return agent.Persona{AgentName: a.cfg.Agent.Name, EmergencyNumber: a.cfg.Agent.EmergencyNumber, CanTransfer: a.cfg.Agent.TransferNumber != ""}
}

func runChat(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("chat", flag.ExitOnError)
	path := fs.String("config", "config/business.example.yaml", "config file")
	phone := fs.String("phone", "+919800000001", "simulated caller number")
	verbose := fs.Bool("v", false, "show tool calls and logs")
	_ = fs.Parse(args)

	level := slog.LevelWarn
	if *verbose {
		level = slog.LevelInfo
	}
	a, err := newApp(ctx, *path, level)
	if err != nil {
		return err
	}
	in := bufio.NewScanner(os.Stdin)
	for call := 1; ; call++ {
		profile, err := customer.Touch(ctx, a.customers, a.cfg.Business.ID, *phone, a.engine.Now())
		if err != nil {
			return err
		}
		lang := profile.Language
		if lang == "" {
			lang = i18n.English
		}
		tools := agent.NewToolbox(a.engine, a.customers, a.followups, profile)
		greeting := a.cfg.Agent.GreetingFor(lang)
		sess := a.brain.NewSession(tools, agent.BusinessPrompt(&a.cfg.Business, a.persona()), agent.CallPrompt(a.engine.Now(), profile, greeting))

		fmt.Printf("\n--- call %d from %s (type /hangup to end the call and call again, /quit to exit) ---\n", call, *phone)
		fmt.Printf("agent> %s\n", greeting)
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
			case "/followups":
				for _, m := range a.followups.Pending() {
					fmt.Printf("  %s %-13s %s %s\n", m.SendAt.Format(time.DateTime), m.Kind, m.Lang, m.Params["start"])
				}
				continue
			}
			if line == "/hangup" {
				break
			}
			tools.SetLanguage(ctx, i18n.DetectScript(line))
			fmt.Print("agent> ")
			err := sess.Respond(ctx, line, agent.Handlers{
				OnText: func(d string) { fmt.Print(d) },
				OnToolCall: func(name string) {
					if *verbose {
						fmt.Printf("[%s] ", name)
					}
				},
			})
			fmt.Println()
			if err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
			}
		}
	}
}

func runServe(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	path := fs.String("config", "config/business.example.yaml", "config file")
	_ = fs.Parse(args)

	a, err := newApp(ctx, *path, slog.LevelInfo)
	if err != nil {
		return err
	}
	stt, tts, err := speech.New(a.cfg.Speech.Provider)
	if err != nil {
		return err
	}
	if stt.Name() == "none" {
		a.log.Warn("no speech provider configured: calls will be answered and then dropped; set speech.provider")
	}
	svc := &voice.Service{
		Brain: a.brain, Engine: a.engine, Customers: a.customers, Followups: a.followups,
		STT: stt, TTS: tts, Persona: a.persona(), Greeting: a.cfg.Agent.GreetingFor, Log: a.log,
	}
	// All replicas must share the stream-signing secret (AWS Secrets Manager -> env),
	// because the webhook and the media WebSocket may land on different instances.
	secret := []byte(os.Getenv("STREAM_SIGNING_SECRET"))
	if len(secret) == 0 {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return err
		}
		a.log.Warn("STREAM_SIGNING_SECRET not set: using a random per-process secret (single instance only)")
	}
	tw := &twilio.Handler{
		PublicHost:   a.cfg.Server.PublicHost,
		AuthToken:    os.Getenv("TWILIO_AUTH_TOKEN"),
		StreamSecret: secret,
		OnCall:       svc.Handle,
		Log:          a.log,
	}
	if tw.AuthToken == "" {
		a.log.Warn("TWILIO_AUTH_TOKEN not set: webhook signatures are NOT validated (development only)")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	mux.HandleFunc("POST /twilio/voice", tw.Voice)
	mux.HandleFunc("GET /twilio/stream", tw.Stream)

	srv := &http.Server{Addr: a.cfg.Server.Addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	a.log.Info("listening", "addr", a.cfg.Server.Addr, "business", a.cfg.Business.Name)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}
