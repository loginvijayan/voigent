package followup

import (
	"testing"
	"time"

	"github.com/voigent/voigent/internal/booking"
	"github.com/voigent/voigent/internal/i18n"
)

func TestPlanSkipsPastReminders(t *testing.T) {
	now := time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)
	a := booking.Appointment{ID: "a1", Start: now.Add(3 * time.Hour), End: now.Add(4 * time.Hour)}

	if got := len(Plan(a, i18n.Tamil, nil, now, false)); got != 2 {
		t.Fatalf("without marketing consent: %d messages, want 2 (no post-visit)", got)
	}
	msgs := Plan(a, i18n.Tamil, nil, now, true)
	var kinds []Kind
	for _, m := range msgs {
		kinds = append(kinds, m.Kind)
	}
	want := []Kind{Confirmation, Reminder2h, PostVisit} // 24h reminder is already in the past
	if len(kinds) != len(want) {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("kinds = %v, want %v", kinds, want)
		}
	}
}

func TestCancelFor(t *testing.T) {
	s := NewScheduler(nil, nil)
	s.Schedule(Message{AppointmentID: "a"}, Message{AppointmentID: "b"})
	s.CancelFor("a")
	if p := s.Pending(); len(p) != 1 || p[0].AppointmentID != "b" {
		t.Fatalf("pending = %+v", p)
	}
}
