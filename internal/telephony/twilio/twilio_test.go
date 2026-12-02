package twilio

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"

	"github.com/coder/websocket"

	"github.com/voigent/voigent/internal/voice"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestStreamTokenRoundTrip(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	h := &Handler{PublicHost: "example.test", StreamSecret: []byte("secret"), Now: func() time.Time { return now }}

	form := url.Values{"CallSid": {"CA1"}, "From": {"+919800000001"}, "To": {"+914400000000"}}
	req := httptest.NewRequest("POST", "/twilio/voice", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.Voice(rec, req)

	params := map[string]string{}
	for _, m := range regexp.MustCompile(`name="(\w+)" value="([^"]*)"`).FindAllStringSubmatch(rec.Body.String(), -1) {
		params[m[1]] = m[2]
	}
	if !h.verifyStart("CA1", params) {
		t.Fatalf("valid token rejected; twiml: %s", rec.Body)
	}
	if h.verifyStart("CA1", params) {
		t.Fatal("replayed token accepted")
	}

	forged := map[string]string{}
	for k, v := range params {
		forged[k] = v
	}
	forged["from"] = "+919999999999"
	if h.verifyStart("CA1", forged) {
		t.Fatal("forged caller ID accepted")
	}
	if h.verifyStart("CA2", params) {
		t.Fatal("token accepted for a different call")
	}
	// Expiry: a fresh handler (no replay state) must still reject an expired token.
	h2 := &Handler{StreamSecret: []byte("secret"), Now: func() time.Time { return now.Add(3 * time.Minute) }}
	if h2.verifyStart("CA1", params) {
		t.Fatal("expired token accepted")
	}
}

// Review #6: a second "start" on the same socket is ignored (no double close / panic).
func TestReviewDuplicateStart(t *testing.T) {
	var calls atomic.Int32
	h := &Handler{StreamSecret: []byte("s"), Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		OnCall: func(ctx context.Context, c voice.Call) error { calls.Add(1); <-ctx.Done(); return nil }}
	srv := httptest.NewServer(http.HandlerFunc(h.Stream))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	exp := strconv.FormatInt(time.Now().Add(time.Minute).Unix(), 10)
	for _, sid := range []string{"CA1", "CA2"} {
		p := map[string]string{"from": "+919800000001", "to": "+914400000000", "exp": exp}
		p["token"] = h.sign(sid, p["from"], p["to"], exp)
		msg, _ := json.Marshal(map[string]any{"event": "start", "start": map[string]any{"streamSid": "MZ", "callSid": sid, "customParameters": p}})
		if err := conn.Write(ctx, websocket.MessageText, msg); err != nil {
			t.Fatal(err)
		}
	}
	stop, _ := json.Marshal(map[string]string{"event": "stop"})
	_ = conn.Write(ctx, websocket.MessageText, stop)
	time.Sleep(300 * time.Millisecond)
	conn.Close(websocket.StatusNormalClosure, "")
	time.Sleep(200 * time.Millisecond)
	if n := calls.Load(); n != 1 {
		t.Fatalf("OnCall ran %d times, want 1", n)
	}
}
