package booking

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

// Status of an appointment.
type Status string

const (
	StatusBooked    Status = "booked"
	StatusCancelled Status = "cancelled"
)

// Appointment is a booked slot.
type Appointment struct {
	ID            string    `json:"id"`
	BusinessID    string    `json:"business_id"`
	ServiceID     string    `json:"service_id"`
	StaffID       string    `json:"staff_id"`
	CustomerPhone string    `json:"customer_phone"`
	PatientName   string    `json:"patient_name"`
	Start         time.Time `json:"start"`
	End           time.Time `json:"end"`
	Status        Status    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Active reports whether the appointment still holds its slot.
func (a Appointment) Active() bool { return a.Status == StatusBooked }

// Slot is a bookable start time with the staff member who is free.
type Slot struct {
	Start   time.Time
	End     time.Time
	StaffID string
}

// Errors returned by the engine. They are safe to show to the agent.
var (
	ErrUnknownService  = errors.New("unknown service")
	ErrUnknownStaff    = errors.New("unknown staff member or staff does not provide this service")
	ErrInPast          = errors.New("requested time is in the past")
	ErrOutsideHours    = errors.New("requested time is outside opening hours or on a holiday")
	ErrSlotUnavailable = errors.New("requested time is no longer available")
	ErrNotFound        = errors.New("appointment not found")
	ErrNotActive       = errors.New("appointment is already cancelled")
)

// Store persists appointments. Implementations must be safe for concurrent use.
type Store interface {
	// ListActive returns active appointments overlapping [from, to).
	ListActive(ctx context.Context, businessID string, from, to time.Time) ([]Appointment, error)
	Get(ctx context.Context, businessID, id string) (Appointment, error)
	Save(ctx context.Context, a Appointment) error
	ListByCustomer(ctx context.Context, businessID, phone string) ([]Appointment, error)
}

// Engine applies business rules to bookings.
type Engine struct {
	biz   *Business
	store Store
	now   func() time.Time
	newID func() string
	mu    sync.Mutex // serialises writes; replace with DB transactions/row locks in Postgres
}

// Option configures an Engine.
type Option func(*Engine)

// WithClock overrides the clock (tests).
func WithClock(now func() time.Time) Option { return func(e *Engine) { e.now = now } }

// NewEngine builds an engine for one business. biz must have been validated.
func NewEngine(biz *Business, store Store, opts ...Option) *Engine {
	e := &Engine{biz: biz, store: store, now: time.Now, newID: randomID}
	for _, o := range opts {
		o(e)
	}
	return e
}

// Business returns the configuration the engine serves.
func (e *Engine) Business() *Business { return e.biz }

// Now returns the engine clock time in business local time.
func (e *Engine) Now() time.Time { return e.now().In(e.biz.Location()) }

// Availability lists free start times for a service on the calendar day of date.
// If staffID is empty any eligible staff member is considered, and each start
// time is returned once.
func (e *Engine) Availability(ctx context.Context, serviceID, staffID string, date time.Time) ([]Slot, error) {
	return e.AvailabilityExcluding(ctx, serviceID, staffID, date, "")
}

// AvailabilityExcluding is Availability that ignores one appointment's own
// slot (used when rescheduling it, so overlapping times aren't hidden).
func (e *Engine) AvailabilityExcluding(ctx context.Context, serviceID, staffID string, date time.Time, ignoreID string) ([]Slot, error) {
	svc, staff, err := e.resolve(serviceID, staffID)
	if err != nil {
		return nil, err
	}
	day := startOfDay(date.In(e.biz.Location()))
	appts, err := e.store.ListActive(ctx, e.biz.ID, day, day.AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}
	now, dur := e.now(), svc.Duration()
	var slots []Slot
	for _, w := range e.biz.windows(day) {
		for t := w.start; !t.Add(dur).After(w.end); t = t.Add(e.biz.step()) {
			if !t.After(now) {
				continue
			}
			for _, s := range staff {
				if staffFree(appts, s, t, t.Add(dur), ignoreID) {
					slots = append(slots, Slot{Start: t, End: t.Add(dur), StaffID: s})
					break
				}
			}
		}
	}
	return slots, nil
}

// BookRequest asks for a new appointment.
type BookRequest struct {
	ServiceID     string
	StaffID       string // optional
	CustomerPhone string
	PatientName   string
	Start         time.Time
}

// Book creates an appointment. Booking the same service at the same time for
// the same caller is idempotent and returns the existing appointment.
func (e *Engine) Book(ctx context.Context, req BookRequest) (Appointment, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	svc, staff, err := e.resolve(req.ServiceID, req.StaffID)
	if err != nil {
		return Appointment{}, err
	}
	existing, err := e.store.ListByCustomer(ctx, e.biz.ID, req.CustomerPhone)
	if err != nil {
		return Appointment{}, err
	}
	for _, a := range existing {
		if a.Active() && a.ServiceID == svc.ID && a.Start.Equal(req.Start) {
			return a, nil
		}
	}
	staffID, err := e.pickStaff(ctx, svc, staff, req.Start, "")
	if err != nil {
		return Appointment{}, err
	}
	now := e.now()
	a := Appointment{
		ID:            e.newID(),
		BusinessID:    e.biz.ID,
		ServiceID:     svc.ID,
		StaffID:       staffID,
		CustomerPhone: req.CustomerPhone,
		PatientName:   req.PatientName,
		Start:         req.Start,
		End:           req.Start.Add(svc.Duration()),
		Status:        StatusBooked,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	return a, e.store.Save(ctx, a)
}

// Reschedule moves an appointment. With staffID set, it uses exactly that
// staff member (the one read back to the caller) or fails; with "", it keeps
// the current staff member when possible.
func (e *Engine) Reschedule(ctx context.Context, id string, newStart time.Time, staffID string) (Appointment, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	a, err := e.store.Get(ctx, e.biz.ID, id)
	if err != nil {
		return Appointment{}, err
	}
	if !a.Active() {
		return Appointment{}, ErrNotActive
	}
	svc, staff, err := e.resolve(a.ServiceID, "")
	if err != nil {
		return Appointment{}, err
	}
	if staffID != "" {
		if !slices.Contains(staff, staffID) {
			return Appointment{}, ErrUnknownStaff
		}
		staff = []string{staffID}
	} else { // prefer the current staff member
		staff = append([]string{a.StaffID}, slices.DeleteFunc(staff, func(s string) bool { return s == a.StaffID })...)
	}
	picked, err := e.pickStaff(ctx, svc, staff, newStart, a.ID)
	if err != nil {
		return Appointment{}, err
	}
	a.StaffID, a.Start, a.End, a.UpdatedAt = picked, newStart, newStart.Add(svc.Duration()), e.now()
	return a, e.store.Save(ctx, a)
}

// Cancel frees the appointment's slot.
func (e *Engine) Cancel(ctx context.Context, id string) (Appointment, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	a, err := e.store.Get(ctx, e.biz.ID, id)
	if err != nil {
		return Appointment{}, err
	}
	if !a.Active() {
		return Appointment{}, ErrNotActive
	}
	a.Status, a.UpdatedAt = StatusCancelled, e.now()
	return a, e.store.Save(ctx, a)
}

// Get returns one appointment.
func (e *Engine) Get(ctx context.Context, id string) (Appointment, error) {
	return e.store.Get(ctx, e.biz.ID, id)
}

// AllUpcoming lists every active future appointment, soonest first (owner view, K4).
func (e *Engine) AllUpcoming(ctx context.Context) ([]Appointment, error) {
	now := e.now()
	out, err := e.store.ListActive(ctx, e.biz.ID, now, now.AddDate(1, 0, 0))
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b Appointment) int { return a.Start.Compare(b.Start) })
	return out, nil
}

// Upcoming lists a caller's active future appointments, soonest first.
func (e *Engine) Upcoming(ctx context.Context, phone string) ([]Appointment, error) {
	all, err := e.store.ListByCustomer(ctx, e.biz.ID, phone)
	if err != nil {
		return nil, err
	}
	now := e.now()
	out := slices.DeleteFunc(all, func(a Appointment) bool { return !a.Active() || !a.End.After(now) })
	slices.SortFunc(out, func(a, b Appointment) int { return a.Start.Compare(b.Start) })
	return out, nil
}

func (e *Engine) resolve(serviceID, staffID string) (Service, []string, error) {
	svc, ok := e.biz.Service(serviceID)
	if !ok {
		return Service{}, nil, fmt.Errorf("%w: %q", ErrUnknownService, serviceID)
	}
	eligible := svc.StaffIDs
	if len(eligible) == 0 {
		for _, s := range e.biz.Staff {
			eligible = append(eligible, s.ID)
		}
	}
	if staffID == "" {
		return svc, slices.Clone(eligible), nil
	}
	if !slices.Contains(eligible, staffID) {
		return Service{}, nil, fmt.Errorf("%w: %q", ErrUnknownStaff, staffID)
	}
	return svc, []string{staffID}, nil
}

func (e *Engine) pickStaff(ctx context.Context, svc Service, staff []string, start time.Time, ignoreID string) (string, error) {
	if !start.After(e.now()) {
		return "", ErrInPast
	}
	end := start.Add(svc.Duration())
	if !e.biz.within(start, end) {
		return "", ErrOutsideHours
	}
	appts, err := e.store.ListActive(ctx, e.biz.ID, start, end)
	if err != nil {
		return "", err
	}
	for _, s := range staff {
		if staffFree(appts, s, start, end, ignoreID) {
			return s, nil
		}
	}
	return "", ErrSlotUnavailable
}

func staffFree(appts []Appointment, staffID string, start, end time.Time, ignoreID string) bool {
	for _, a := range appts {
		if a.ID != ignoreID && a.StaffID == staffID && a.Start.Before(end) && a.End.After(start) {
			return false
		}
	}
	return true
}

func randomID() string {
	b := make([]byte, 5)
	_, _ = rand.Read(b)
	return "apt_" + hex.EncodeToString(b)
}
