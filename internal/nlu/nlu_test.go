package nlu

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/voigent/voigent/internal/booking"
)

func biz() *booking.Business {
	b := &booking.Business{ID: "b", Name: "Clinic", Timezone: "Asia/Kolkata",
		Staff: []booking.Staff{{ID: "dr", Name: "Dr. A"}}, Services: []booking.Service{{ID: "s", Name: "Consult", DurationMin: 15}}}
	_ = b.Validate()
	return b
}

// Streaming response is assembled into a Result.
func TestExtractStreams(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, part := range []string{`{\"intent\":`, `\"book\",\"day\":`, `\"tomorrow\"}`} {
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"%s\"}}]}\n\n", part)
			w.(http.Flusher).Flush()
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	r, err := NewLlama(srv.URL, biz()).Extract(context.Background(), "", "book tomorrow")
	if err != nil || r.Intent != "book" || r.Day != "tomorrow" {
		t.Fatalf("got %+v, %v", r, err)
	}
}

// Cancelling the context aborts promptly and closes the connection, so the
// server (llama-server) stops generating (CA-L-B14).
func TestExtractAbortClosesConnection(t *testing.T) {
	closed := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for i := 0; ; i++ {
			if _, err := fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"x\"}}]}\n\n"); err != nil {
				break
			}
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				close(closed)
				return
			case <-time.After(50 * time.Millisecond):
			}
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := NewLlama(srv.URL, biz()).Extract(ctx, "", "slow"); done <- err }()
	time.Sleep(150 * time.Millisecond)
	t0 := time.Now()
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected an error after cancel")
		}
		if time.Since(t0) > 200*time.Millisecond {
			t.Fatalf("abort took %v", time.Since(t0))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Extract did not return after cancel")
	}
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("server never saw the connection close")
	}
}

// Review #8: concurrent Extract calls (sessions + speculation) are race-free.
func TestReviewConcurrentExtract(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"{\\\"intent\\\":\\\"yes\\\"}\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	l := NewLlama(srv.URL, biz())
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() { _, _ = l.Extract(context.Background(), "", "yes"); done <- struct{}{} }()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
	_ = l.LastDuration()
}
