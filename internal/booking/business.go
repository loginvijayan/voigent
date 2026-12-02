// Package booking is the deterministic scheduling engine. It is the single
// source of truth for availability and appointments; the LLM only calls it.
package booking

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Business is a tenant's front-office configuration.
type Business struct {
	ID          string              `yaml:"id"`
	Name        string              `yaml:"name"`
	Phone       string              `yaml:"phone"`
	Address     string              `yaml:"address"`
	Timezone    string              `yaml:"timezone"`
	SlotStepMin int                 `yaml:"slot_step_min"`
	Hours       map[string][]Window `yaml:"hours"`    // keys: mon, tue, ... sun
	Holidays    []string            `yaml:"holidays"` // YYYY-MM-DD
	Services    []Service           `yaml:"services"`
	Staff       []Staff             `yaml:"staff"`
	FAQ         map[string]string   `yaml:"faq"`
	FAQTA       map[string]string   `yaml:"faq_ta"` // Tamil answers (clinic-written; K1)

	loc *time.Location
}

// Window is an opening period within a day, "HH:MM" in business local time.
type Window struct {
	Start string `yaml:"start"`
	End   string `yaml:"end"`
}

// Service is a bookable offering.
type Service struct {
	ID          string   `yaml:"id"`
	Name        string   `yaml:"name"`
	DurationMin int      `yaml:"duration_min"`
	Price       string   `yaml:"price"`
	StaffIDs    []string `yaml:"staff_ids"` // empty = any staff
	NameTA      string   `yaml:"name_ta"`   // spoken Tamil name (Tamil script)
	Aliases     []string `yaml:"aliases"`   // words callers use (any language)
}

// Staff is a person appointments are booked with.
type Staff struct {
	ID      string   `yaml:"id"`
	Name    string   `yaml:"name"`
	Role    string   `yaml:"role"`
	NameTA  string   `yaml:"name_ta"`
	Aliases []string `yaml:"aliases"`
}

// Duration of the service.
func (s Service) Duration() time.Duration { return time.Duration(s.DurationMin) * time.Minute }

// Validate checks the configuration and prepares derived fields. Call it once after loading.
func (b *Business) Validate() error {
	var errs []error
	if b.ID == "" || b.Name == "" {
		errs = append(errs, errors.New("business id and name are required"))
	}
	loc, err := time.LoadLocation(b.Timezone)
	if err != nil {
		errs = append(errs, fmt.Errorf("timezone %q: %w", b.Timezone, err))
	}
	b.loc = loc
	if b.SlotStepMin <= 0 {
		b.SlotStepMin = 15
	}
	for day, ws := range b.Hours {
		if !validDay(day) {
			errs = append(errs, fmt.Errorf("hours: unknown day %q (use mon..sun)", day))
		}
		for _, w := range ws {
			s, e1 := parseClock(w.Start)
			e, e2 := parseClock(w.End)
			if e1 != nil || e2 != nil || e <= s {
				errs = append(errs, fmt.Errorf("hours %s: invalid window %s-%s", day, w.Start, w.End))
			}
		}
	}
	for _, h := range b.Holidays {
		if _, err := time.Parse(time.DateOnly, h); err != nil {
			errs = append(errs, fmt.Errorf("holiday %q: want YYYY-MM-DD", h))
		}
	}
	staff := map[string]bool{}
	for _, s := range b.Staff {
		if staff[s.ID] {
			errs = append(errs, fmt.Errorf("duplicate staff id %q", s.ID))
		}
		staff[s.ID] = true
	}
	if len(b.Staff) == 0 {
		errs = append(errs, errors.New("at least one staff member is required"))
	}
	svcs := map[string]bool{}
	for _, s := range b.Services {
		if svcs[s.ID] {
			errs = append(errs, fmt.Errorf("duplicate service id %q", s.ID))
		}
		svcs[s.ID] = true
		if s.DurationMin <= 0 {
			errs = append(errs, fmt.Errorf("service %q: duration_min must be > 0", s.ID))
		}
		for _, id := range s.StaffIDs {
			if !staff[id] {
				errs = append(errs, fmt.Errorf("service %q: unknown staff %q", s.ID, id))
			}
		}
	}
	return errors.Join(errs...)
}

// Location is the business time zone.
func (b *Business) Location() *time.Location {
	if b.loc == nil {
		return time.UTC
	}
	return b.loc
}

// Service looks up a service by id.
func (b *Business) Service(id string) (Service, bool) {
	for _, s := range b.Services {
		if s.ID == id {
			return s, true
		}
	}
	return Service{}, false
}

// StaffByID looks up a staff member.
func (b *Business) StaffByID(id string) (Staff, bool) {
	for _, s := range b.Staff {
		if s.ID == id {
			return s, true
		}
	}
	return Staff{}, false
}

// IsOpenAt reports whether t falls inside opening hours.
func (b *Business) IsOpenAt(t time.Time) bool { return b.within(t, t) }

func (b *Business) step() time.Duration { return time.Duration(b.SlotStepMin) * time.Minute }

type span struct{ start, end time.Time }

// windows returns the concrete opening spans for the calendar day containing day.
func (b *Business) windows(day time.Time) []span {
	day = startOfDay(day.In(b.Location()))
	if b.isHoliday(day) {
		return nil
	}
	var out []span
	for _, w := range b.Hours[dayKey(day.Weekday())] {
		s, _ := parseClock(w.Start)
		e, _ := parseClock(w.End)
		out = append(out, span{day.Add(s), day.Add(e)})
	}
	return out
}

// within reports whether [start, end] lies inside a single opening window.
func (b *Business) within(start, end time.Time) bool {
	for _, w := range b.windows(start) {
		if !start.Before(w.start) && !end.After(w.end) {
			return true
		}
	}
	return false
}

func (b *Business) isHoliday(day time.Time) bool {
	d := day.In(b.Location()).Format(time.DateOnly)
	for _, h := range b.Holidays {
		if h == d {
			return true
		}
	}
	return false
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func dayKey(d time.Weekday) string { return strings.ToLower(d.String()[:3]) }

func validDay(k string) bool {
	switch k {
	case "mon", "tue", "wed", "thu", "fri", "sat", "sun":
		return true
	}
	return false
}

func parseClock(s string) (time.Duration, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, err
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, nil
}
