// Package followup plans and sends confirmations, reminders and post-visit
// follow-ups (WhatsApp templates in production).
package followup

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/voigent/voigent/internal/booking"
	"github.com/voigent/voigent/internal/i18n"
)

// Kind of outbound message. Each maps to a pre-approved WhatsApp template per language.
type Kind string

const (
	Confirmation Kind = "confirmation"
	Reminder24h  Kind = "reminder_24h"
	Reminder2h   Kind = "reminder_2h"
	PostVisit    Kind = "post_visit"
	Cancelled    Kind = "cancelled"
)

// Message is one scheduled outbound notification.
type Message struct {
	BusinessID    string            `json:"business_id"`
	AppointmentID string            `json:"appointment_id"`
	To            string            `json:"to"`
	Lang          i18n.Lang         `json:"lang"`
	Kind          Kind              `json:"kind"`
	SendAt        time.Time         `json:"send_at"`
	Params        map[string]string `json:"params"`
}

// Notifier delivers a message (WhatsApp Business API, SMS, ...).
type Notifier interface {
	Send(ctx context.Context, m Message) error
}

// LogNotifier logs messages instead of sending them (development).
type LogNotifier struct{ Log *slog.Logger }

func (n LogNotifier) Send(_ context.Context, m Message) error {
	n.Log.Info("followup.send", "kind", m.Kind, "to", m.To, "lang", m.Lang, "appointment", m.AppointmentID, "params", m.Params)
	return nil
}

// Plan returns the messages for a newly booked (or rescheduled) appointment.
// Reminders that would fall in the past are skipped. The post-visit review
// request is a marketing message and is only planned with marketing consent.
func Plan(a booking.Appointment, lang i18n.Lang, params map[string]string, now time.Time, marketingOK bool) []Message {
	mk := func(k Kind, at time.Time) Message {
		return Message{BusinessID: a.BusinessID, AppointmentID: a.ID, To: a.CustomerPhone, Lang: lang, Kind: k, SendAt: at, Params: params}
	}
	out := []Message{mk(Confirmation, now)}
	for _, r := range []struct {
		k      Kind
		before time.Duration
	}{{Reminder24h, 24 * time.Hour}, {Reminder2h, 2 * time.Hour}} {
		if at := a.Start.Add(-r.before); at.After(now) {
			out = append(out, mk(r.k, at))
		}
	}
	if marketingOK {
		out = append(out, mk(PostVisit, a.End.Add(24*time.Hour)))
	}
	return out
}

// Scheduler holds pending messages and dispatches them when due.
// In-memory for development; production uses a durable Postgres queue (river).
type Scheduler struct {
	mu      sync.Mutex
	pending []Message
	n       Notifier
	now     func() time.Time
	log     *slog.Logger
}

// NewScheduler returns a scheduler that sends through n.
func NewScheduler(n Notifier, log *slog.Logger) *Scheduler {
	return &Scheduler{n: n, now: time.Now, log: log}
}

// Schedule queues messages.
func (s *Scheduler) Schedule(msgs ...Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = append(s.pending, msgs...)
}

// CancelFor drops pending messages for an appointment (on reschedule/cancel).
func (s *Scheduler) CancelFor(appointmentID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = slices.DeleteFunc(s.pending, func(m Message) bool { return m.AppointmentID == appointmentID })
}

// Pending returns a copy of the queue.
func (s *Scheduler) Pending() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.pending)
}

// Run dispatches due messages every interval until ctx is done.
func (s *Scheduler) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.dispatchDue(ctx)
		}
	}
}

func (s *Scheduler) dispatchDue(ctx context.Context) {
	now := s.now()
	s.mu.Lock()
	var due []Message
	s.pending = slices.DeleteFunc(s.pending, func(m Message) bool {
		if !m.SendAt.After(now) {
			due = append(due, m)
			return true
		}
		return false
	})
	s.mu.Unlock()
	for _, m := range due {
		if err := s.n.Send(ctx, m); err != nil {
			s.log.Error("followup.send failed; requeueing", "err", err, "kind", m.Kind, "appointment", m.AppointmentID)
			m.SendAt = now.Add(time.Minute)
			s.Schedule(m)
		}
	}
}
