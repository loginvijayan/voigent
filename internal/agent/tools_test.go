package agent

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/voigent/voigent/internal/booking"
	"github.com/voigent/voigent/internal/config"
	"github.com/voigent/voigent/internal/customer"
	"github.com/voigent/voigent/internal/followup"
)

func setup(t *testing.T, phone string) (*Toolbox, *booking.Engine, customer.Store, *followup.Scheduler) {
	t.Helper()
	cfg, err := config.Load("../../config/business.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// Monday 2026-12-07 08:00 IST.
	now := time.Date(2026, 12, 7, 8, 0, 0, 0, cfg.Business.Location())
	e := booking.NewEngine(&cfg.Business, booking.NewMemStore(), booking.WithClock(func() time.Time { return now }))
	cs := customer.NewMemStore()
	fs := followup.NewScheduler(followup.LogNotifier{Log: slog.Default()}, slog.Default())
	p, _ := customer.Touch(context.Background(), cs, cfg.Business.ID, phone, now)
	return NewToolbox(e, cs, fs, p), e, cs, fs
}

func call(t *testing.T, tb *Toolbox, name string, in any) (map[string]any, string, bool) {
	t.Helper()
	raw, _ := json.Marshal(in)
	out, isErr := tb.Call(context.Background(), name, raw)
	var m map[string]any
	if !isErr {
		if err := json.Unmarshal([]byte(out), &m); err != nil {
			t.Fatalf("%s returned non-JSON: %s", name, out)
		}
	}
	return m, out, isErr
}

func TestBookingFlow(t *testing.T) {
	tb, _, cs, fs := setup(t, "+911111111111")

	avail, _, isErr := call(t, tb, "check_availability", map[string]string{"service_id": "cleaning", "date": "2026-12-07"})
	if isErr {
		t.Fatal("availability failed")
	}
	first := avail["slots"].([]any)[0].(map[string]any)["start"].(string)
	if first != "2026-12-07T09:00" {
		t.Fatalf("first slot = %s", first)
	}

	// Unconfirmed booking is refused.
	book := map[string]any{"service_id": "cleaning", "start": first, "patient_name": "Meena"} // caller books for a family member
	if _, msg, isErr := call(t, tb, "book_appointment", book); !isErr || !strings.Contains(msg, "caller_confirmed") {
		t.Fatalf("unconfirmed booking not refused: %s", msg)
	}

	book["caller_confirmed"] = true
	res, msg, isErr := call(t, tb, "book_appointment", book)
	if isErr {
		t.Fatalf("book failed: %s", msg)
	}
	if res["staff"] != "Dr. Priya" {
		t.Fatalf("staff = %v", res["staff"])
	}
	// Booking for a family member must not overwrite the caller's own name.
	p, _, _ := cs.Get(context.Background(), "demo-dental", "+911111111111")
	if p.Name != "" || len(p.Patients) != 1 || p.Patients[0] != "Meena" {
		t.Fatalf("profile after family booking: %+v", p)
	}
	// No WhatsApp without opt-in.
	if res["whatsapp"] == "confirmation and reminders scheduled" || len(fs.Pending()) != 0 {
		t.Fatalf("followups sent without opt-in: %v, %d pending", res["whatsapp"], len(fs.Pending()))
	}
	if _, msg, isErr := call(t, tb, "remember_customer", map[string]any{"name": "Lakshmi", "whatsapp_opt_in": true}); isErr {
		t.Fatal(msg)
	}
	res2, msg, isErr := call(t, tb, "book_appointment", map[string]any{
		"service_id": "consult", "start": "2026-12-07T10:00", "patient_name": "Lakshmi", "caller_confirmed": true})
	if isErr {
		t.Fatal(msg)
	}
	// Booked 10:00 at 08:00: 24h and 2h reminders are past; no marketing consent -> confirmation only.
	if res2["whatsapp"] != "confirmation and reminders scheduled" || len(fs.Pending()) != 1 {
		t.Fatalf("after opt-in: %v, %d pending", res2["whatsapp"], len(fs.Pending()))
	}

	// Another caller cannot cancel Meena's appointment.
	other, _, _, _ := setup(t, "+912222222222")
	other.Engine = tb.Engine
	id := res["appointment_id"].(string)
	if _, msg, isErr := call(t, other, "cancel_appointment", map[string]any{"appointment_id": id, "caller_confirmed": true}); !isErr {
		t.Fatalf("cross-caller cancel allowed: %s", msg)
	}

	// Owner can cancel.
	if _, msg, isErr := call(t, tb, "cancel_appointment", map[string]any{"appointment_id": id, "caller_confirmed": true}); isErr {
		t.Fatalf("cancel failed: %s", msg)
	}
	for _, m := range fs.Pending() {
		if m.AppointmentID == id && m.Kind != followup.Cancelled {
			t.Fatalf("stale followup after cancel: %s", m.Kind)
		}
	}
}

func TestAvailabilitySkipsClosedDay(t *testing.T) {
	tb, _, _, _ := setup(t, "+911111111111")
	// 2026-12-13 is a Sunday (closed) -> next available is Monday.
	res, _, isErr := call(t, tb, "check_availability", map[string]string{"service_id": "consult", "date": "2026-12-13"})
	if isErr || res["date"] != "2026-12-14" || res["note"] == nil {
		t.Fatalf("got %+v", res)
	}
}

func TestBusinessPromptIsDeterministic(t *testing.T) {
	cfg, err := config.Load("../../config/business.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p := Persona{AgentName: "Kavya", EmergencyNumber: "108"}
	if BusinessPrompt(&cfg.Business, p) != BusinessPrompt(&cfg.Business, p) {
		t.Fatal("business prompt must be byte-stable for prompt caching")
	}
}

// Review #7: re-booking the same slot (Book is idempotent) must not duplicate reminders.
func TestReviewNoDuplicateFollowups(t *testing.T) {
	tb, _, _, fs := setup(t, "+911111111111")
	call(t, tb, "remember_customer", map[string]any{"whatsapp_opt_in": true})
	book := map[string]any{"service_id": "consult", "start": "2026-12-09T10:00", "patient_name": "Meena", "caller_confirmed": true}
	call(t, tb, "book_appointment", book)
	n := len(fs.Pending())
	call(t, tb, "book_appointment", book)
	if got := len(fs.Pending()); got != n {
		t.Fatalf("follow-ups duplicated: %d -> %d", n, got)
	}
}

// Review #5: tools refuse booking lookups for a withheld number.
func TestReviewAnonymousTools(t *testing.T) {
	tb, _, _, _ := setup(t, "anonymous")
	if _, msg, isErr := call(t, tb, "find_appointments", map[string]any{}); !isErr {
		t.Fatalf("anonymous lookup allowed: %s", msg)
	}
}
