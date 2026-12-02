// Package twilio adapts Twilio Programmable Voice Media Streams
// (bidirectional µ-law 8 kHz over WebSocket) to voice.Call.
//
// Flow: inbound call -> POST /twilio/voice (TwiML <Connect><Stream>) ->
// Twilio opens WSS /twilio/stream -> voice.Service.Handle.
package twilio

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/voigent/voigent/internal/audio"
	"github.com/voigent/voigent/internal/voice"
)

// Handler serves the Twilio webhooks.
type Handler struct {
	PublicHost string // e.g. "voigent.example.com" (no scheme)
	AuthToken  string // Twilio auth token for webhook signature validation; empty disables (dev only)
	// StreamSecret signs the single-use token passed from /twilio/voice to the
	// media stream, so the WebSocket cannot be opened with a forged caller ID.
	StreamSecret []byte
	Now          func() time.Time

	usedMu sync.Mutex
	used   map[string]int64 // CallSid -> token expiry; TODO(week 4): Postgres unique row so it holds across replicas
	OnCall func(ctx context.Context, c voice.Call) error
	Log    *slog.Logger
}

// Voice answers the incoming-call webhook with TwiML that opens a media stream.
func (h *Handler) Voice(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	if h.AuthToken != "" && !ValidSignature(h.AuthToken, "https://"+h.PublicHost+r.URL.RequestURI(), r.PostForm, r.Header.Get("X-Twilio-Signature")) {
		http.Error(w, "invalid signature", http.StatusForbidden)
		return
	}
	callSid, from, to := r.PostForm.Get("CallSid"), r.PostForm.Get("From"), r.PostForm.Get("To")
	exp := strconv.FormatInt(h.now().Add(2*time.Minute).Unix(), 10)
	token := h.sign(callSid, from, to, exp)
	esc := html.EscapeString
	w.Header().Set("Content-Type", "text/xml")
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<Response><Connect><Stream url="wss://%s/twilio/stream">`+
		`<Parameter name="from" value="%s"/><Parameter name="to" value="%s"/>`+
		`<Parameter name="exp" value="%s"/><Parameter name="token" value="%s"/>`+
		`</Stream></Connect></Response>`,
		esc(h.PublicHost), esc(from), esc(to), exp, token)
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

func (h *Handler) sign(callSid, from, to, exp string) string {
	mac := hmac.New(sha256.New, h.StreamSecret)
	mac.Write([]byte(callSid + "|" + from + "|" + to + "|" + exp))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// verifyStart checks the token minted in Voice for this call.
func (h *Handler) verifyStart(callSid string, p map[string]string) bool {
	exp, err := strconv.ParseInt(p["exp"], 10, 64)
	if err != nil || h.now().Unix() > exp {
		return false
	}
	want := h.sign(callSid, p["from"], p["to"], p["exp"])
	if !hmac.Equal([]byte(want), []byte(p["token"])) {
		return false
	}
	// Single use: a replayed start for the same call is rejected.
	h.usedMu.Lock()
	defer h.usedMu.Unlock()
	if h.used == nil {
		h.used = map[string]int64{}
	}
	now := h.now().Unix()
	for sid, e := range h.used {
		if e < now {
			delete(h.used, sid)
		}
	}
	if _, seen := h.used[callSid]; seen {
		return false
	}
	h.used[callSid] = exp
	return true
}

// ValidSignature checks X-Twilio-Signature: base64(HMAC-SHA1(token, url + sorted(key+value))).
func ValidSignature(token, url string, form map[string][]string, sig string) bool {
	keys := make([]string, 0, len(form))
	for k := range form {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	sb.WriteString(url)
	for _, k := range keys {
		for _, v := range form[k] {
			sb.WriteString(k)
			sb.WriteString(v)
		}
	}
	mac := hmac.New(sha1.New, []byte(token))
	mac.Write([]byte(sb.String()))
	want := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(want), []byte(sig))
}

// wire messages (https://www.twilio.com/docs/voice/media-streams/websocket-messages)
type inbound struct {
	Event string `json:"event"`
	Start struct {
		StreamSid        string            `json:"streamSid"`
		CallSid          string            `json:"callSid"`
		CustomParameters map[string]string `json:"customParameters"`
	} `json:"start"`
	Media struct {
		Payload string `json:"payload"`
	} `json:"media"`
}

// Stream handles the media WebSocket for one call.
func (h *Handler) Stream(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		h.Log.Error("twilio.ws_accept", "err", err)
		return
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	c := &call{conn: conn, audio: make(chan []int16, 64)}
	done := make(chan struct{})
	defer func() { <-done }()
	started := false

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			break
		}
		var m inbound
		if err := json.Unmarshal(data, &m); err != nil {
			continue
		}
		switch m.Event {
		case "start":
			if started { // one call per socket: a second start would double-close done (review #6)
				h.Log.Warn("twilio.duplicate_start", "call", m.Start.CallSid)
				continue
			}
			if !h.verifyStart(m.Start.CallSid, m.Start.CustomParameters) {
				h.Log.Warn("twilio.stream_rejected", "call", m.Start.CallSid)
				_ = conn.Close(websocket.StatusPolicyViolation, "invalid stream token")
				cancel()
				break
			}
			p := m.Start.CustomParameters
			c.streamSid, c.callSid, c.from, c.to = m.Start.StreamSid, m.Start.CallSid, p["from"], p["to"]
			started = true
			go func() {
				defer close(done)
				if err := h.OnCall(ctx, c); err != nil {
					h.Log.Error("call.failed", "call", c.callSid, "err", err)
				}
				cancel()
			}()
		case "media":
			b, err := base64.StdEncoding.DecodeString(m.Media.Payload)
			if err != nil {
				continue
			}
			select {
			case c.audio <- audio.DecodeMulaw(b):
			default: // drop frame rather than block the socket if the pipeline stalls
			}
		case "stop":
			cancel()
		}
		if ctx.Err() != nil {
			break
		}
	}
	close(c.audio)
	if !started {
		close(done)
	}
}

type call struct {
	conn                         *websocket.Conn
	streamSid, callSid, from, to string
	audio                        chan []int16
	wmu                          sync.Mutex
}

func (c *call) ID() string            { return c.callSid }
func (c *call) To() string            { return c.to }
func (c *call) From() string          { return c.from }
func (c *call) Audio() <-chan []int16 { return c.audio }

func (c *call) Play(ctx context.Context, pcm []int16) error {
	for len(pcm) > 0 {
		n := min(len(pcm), audio.FrameSamples*10) // 200 ms per message
		if err := c.send(ctx, map[string]any{
			"event": "media", "streamSid": c.streamSid,
			"media": map[string]string{"payload": base64.StdEncoding.EncodeToString(audio.EncodeMulaw(pcm[:n]))},
		}); err != nil {
			return err
		}
		pcm = pcm[n:]
	}
	return nil
}

func (c *call) ClearPlayback() error {
	return c.send(context.Background(), map[string]string{"event": "clear", "streamSid": c.streamSid})
}

// Transfer requires the Twilio REST API (update the call with <Dial> TwiML).
func (c *call) Transfer(context.Context, string) error {
	return errors.New("call transfer not implemented yet")
}

func (c *call) Hangup(context.Context) error {
	return c.conn.Close(websocket.StatusNormalClosure, "bye")
}

func (c *call) send(ctx context.Context, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	return c.conn.Write(ctx, websocket.MessageText, b)
}
