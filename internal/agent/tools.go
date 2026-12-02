package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/voigent/voigent/internal/booking"
	"github.com/voigent/voigent/internal/customer"
	"github.com/voigent/voigent/internal/followup"
	"github.com/voigent/voigent/internal/i18n"
)

const localTime = "2006-01-02T15:04"

// Toolbox holds the tools for one call. It is bound to the caller's phone
// number so a caller can only see and change their own appointments.
type Toolbox struct {
	Engine     *booking.Engine
	Customers  customer.Store
	Followups  *followup.Scheduler
	OnTransfer func(reason string) error // nil = transfer not available

	mu      sync.Mutex
	profile customer.Profile
}

// NewToolbox binds tools to a caller.
func NewToolbox(e *booking.Engine, cs customer.Store, fs *followup.Scheduler, caller customer.Profile) *Toolbox {
	return &Toolbox{Engine: e, Customers: cs, Followups: fs, profile: caller}
}

// SetLanguage records the caller's current language (from STT language ID).
func (t *Toolbox) SetLanguage(ctx context.Context, l i18n.Lang) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if l == "" || l == t.profile.Language {
		return
	}
	t.profile.Language = l
	_ = t.Customers.Save(ctx, t.profile)
}

// Profile returns the current caller profile.
func (t *Toolbox) Profile() customer.Profile {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.profile
}

type toolFunc func(ctx context.Context, raw json.RawMessage) (any, error)

type toolDef struct {
	param anthropic.ToolUnionParam
	run   toolFunc
}

func (t *Toolbox) defs() []toolDef {
	defs := []toolDef{
		{tool("check_availability",
			"List free appointment start times for a service on a date. Call this before offering any time to the caller.",
			props{
				"service_id": str("Service id from the services list."),
				"date":       str("Date in YYYY-MM-DD."),
				"staff_id":   str("Optional staff id if the caller wants a specific person."),
			}, "service_id", "date"), t.checkAvailability},
		{tool("book_appointment",
			"Book an appointment for the caller. Only call after reading the details back and getting a clear yes.",
			props{
				"service_id":       str("Service id."),
				"start":            str("Start time YYYY-MM-DDTHH:MM, local time, from check_availability."),
				"staff_id":         str("Optional staff id."),
				"patient_name":     str("Name of the person the appointment is for (may differ from the caller, e.g. a child or parent)."),
				"caller_confirmed": boolean("True only if the caller explicitly confirmed the read-back."),
			}, "service_id", "start", "patient_name", "caller_confirmed"), t.book},
		{tool("find_appointments",
			"List the caller's upcoming appointments.",
			props{}), t.findAppointments},
		{tool("reschedule_appointment",
			"Move one of the caller's appointments to a new start time. Check availability first and confirm with the caller.",
			props{
				"appointment_id":   str("Appointment id from find_appointments."),
				"new_start":        str("New start time YYYY-MM-DDTHH:MM, local time."),
				"caller_confirmed": boolean("True only if the caller explicitly confirmed the read-back."),
			}, "appointment_id", "new_start", "caller_confirmed"), t.reschedule},
		{tool("cancel_appointment",
			"Cancel one of the caller's appointments after confirming with them.",
			props{
				"appointment_id":   str("Appointment id from find_appointments."),
				"caller_confirmed": boolean("True only if the caller explicitly confirmed the cancellation."),
			}, "appointment_id", "caller_confirmed"), t.cancel},
		{tool("remember_customer",
			"Save the caller's name, preferred language, or a short note (e.g. a message for staff) for future calls.",
			props{
				"name":               str("Caller's own name."),
				"whatsapp_opt_in":    boolean("True if the caller agreed to receive WhatsApp confirmations and reminders on this number; false if they declined."),
				"preferred_language": str("en, ta, or hi."),
				"note":               str("A short factual note or message for staff."),
			}), t.remember},
	}
	if t.OnTransfer != nil {
		defs = append(defs, toolDef{tool("transfer_to_human",
			"Transfer the call to a staff member. Tell the caller you are transferring them first.",
			props{"reason": str("Why the caller needs a human.")}, "reason"), t.transfer})
	}
	return defs
}

// Params returns the tool definitions for the API request.
func (t *Toolbox) Params() []anthropic.ToolUnionParam {
	var out []anthropic.ToolUnionParam
	for _, d := range t.defs() {
		out = append(out, d.param)
	}
	return out
}

// Call runs a tool and returns its JSON result and whether it is an error.
func (t *Toolbox) Call(ctx context.Context, name string, input json.RawMessage) (string, bool) {
	for _, d := range t.defs() {
		if d.param.OfTool != nil && d.param.OfTool.Name == name {
			res, err := d.run(ctx, input)
			if err != nil {
				return err.Error(), true
			}
			b, err := json.Marshal(res)
			if err != nil {
				return err.Error(), true
			}
			return string(b), false
		}
	}
	return "unknown tool " + name, true
}

// --- tool implementations ---

var errNeedConfirmation = errors.New("not done: read the details back to the caller, get an explicit yes, then call again with caller_confirmed=true")

type slotOut struct {
	Start string `json:"start"`
	Staff string `json:"staff"`
}

func (t *Toolbox) checkAvailability(ctx context.Context, raw json.RawMessage) (any, error) {
	var in struct {
		ServiceID string `json:"service_id"`
		Date      string `json:"date"`
		StaffID   string `json:"staff_id"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	b := t.Engine.Business()
	day, err := time.ParseInLocation(time.DateOnly, in.Date, b.Location())
	if err != nil {
		return nil, fmt.Errorf("date must be YYYY-MM-DD: %w", err)
	}
	for i := 0; i < 14; i++ { // look ahead up to two weeks for the next open day
		d := day.AddDate(0, 0, i)
		slots, err := t.Engine.Availability(ctx, in.ServiceID, in.StaffID, d)
		if err != nil {
			return nil, err
		}
		if len(slots) == 0 {
			continue
		}
		out := map[string]any{"date": d.Format(time.DateOnly), "weekday": d.Weekday().String(), "slots": t.slots(slots, 12)}
		if i > 0 {
			out["note"] = fmt.Sprintf("No availability on %s; showing the next available day.", in.Date)
		}
		return out, nil
	}
	return map[string]any{"slots": []slotOut{}, "note": "No availability in the next two weeks."}, nil
}

func (t *Toolbox) slots(slots []booking.Slot, max int) []slotOut {
	b := t.Engine.Business()
	if len(slots) > max {
		slots = slots[:max]
	}
	out := make([]slotOut, 0, len(slots))
	for _, s := range slots {
		st, _ := b.StaffByID(s.StaffID)
		out = append(out, slotOut{Start: s.Start.Format(localTime), Staff: st.Name})
	}
	return out
}

func (t *Toolbox) book(ctx context.Context, raw json.RawMessage) (any, error) {
	var in struct {
		ServiceID       string `json:"service_id"`
		Start           string `json:"start"`
		StaffID         string `json:"staff_id"`
		PatientName     string `json:"patient_name"`
		CallerConfirmed bool   `json:"caller_confirmed"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	if !in.CallerConfirmed {
		return nil, errNeedConfirmation
	}
	start, err := t.parseLocal(in.Start)
	if err != nil {
		return nil, err
	}
	p := t.Profile()
	a, err := t.Engine.Book(ctx, booking.BookRequest{
		ServiceID: in.ServiceID, StaffID: in.StaffID, CustomerPhone: p.Phone, PatientName: in.PatientName, Start: start,
	})
	if err != nil {
		return nil, err
	}
	t.addPatient(ctx, in.PatientName)
	out := t.describe(a)
	t.Followups.CancelFor(a.ID) // Book is idempotent: re-planning must not duplicate reminders (review #7)
	out["whatsapp"] = t.planFollowups(a)
	return out, nil
}

var errAnonymous = errors.New("the caller's number is withheld: existing appointments can't be looked up or changed; offer a staff callback")

func (t *Toolbox) findAppointments(ctx context.Context, _ json.RawMessage) (any, error) {
	if customer.IsAnonymous(t.Profile().Phone) {
		return nil, errAnonymous
	}
	appts, err := t.Engine.Upcoming(ctx, t.Profile().Phone)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]string, 0, len(appts))
	for _, a := range appts {
		out = append(out, t.describe(a))
	}
	return map[string]any{"appointments": out}, nil
}

func (t *Toolbox) reschedule(ctx context.Context, raw json.RawMessage) (any, error) {
	var in struct {
		AppointmentID   string `json:"appointment_id"`
		NewStart        string `json:"new_start"`
		CallerConfirmed bool   `json:"caller_confirmed"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	if !in.CallerConfirmed {
		return nil, errNeedConfirmation
	}
	if _, err := t.owned(ctx, in.AppointmentID); err != nil {
		return nil, err
	}
	start, err := t.parseLocal(in.NewStart)
	if err != nil {
		return nil, err
	}
	a, err := t.Engine.Reschedule(ctx, in.AppointmentID, start, "")
	if err != nil {
		return nil, err
	}
	t.Followups.CancelFor(a.ID)
	out := t.describe(a)
	out["whatsapp"] = t.planFollowups(a)
	return out, nil
}

func (t *Toolbox) cancel(ctx context.Context, raw json.RawMessage) (any, error) {
	var in struct {
		AppointmentID   string `json:"appointment_id"`
		CallerConfirmed bool   `json:"caller_confirmed"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	if !in.CallerConfirmed {
		return nil, errNeedConfirmation
	}
	if _, err := t.owned(ctx, in.AppointmentID); err != nil {
		return nil, err
	}
	a, err := t.Engine.Cancel(ctx, in.AppointmentID)
	if err != nil {
		return nil, err
	}
	t.Followups.CancelFor(a.ID)
	if t.Profile().WhatsAppOptIn {
		t.Followups.Schedule(followup.Message{
			BusinessID: a.BusinessID, AppointmentID: a.ID, To: a.CustomerPhone, Lang: t.lang(),
			Kind: followup.Cancelled, SendAt: t.Engine.Now(), Params: t.describe(a),
		})
	}
	return t.describe(a), nil
}

func (t *Toolbox) remember(ctx context.Context, raw json.RawMessage) (any, error) {
	var in struct {
		Name              string `json:"name"`
		PreferredLanguage string `json:"preferred_language"`
		Note              string `json:"note"`
		WhatsAppOptIn     *bool  `json:"whatsapp_opt_in"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if n := strings.TrimSpace(in.Name); n != "" {
		t.profile.Name = n
	}
	if l, ok := i18n.Parse(in.PreferredLanguage); ok {
		t.profile.Language = l
	}
	if in.WhatsAppOptIn != nil {
		t.profile.WhatsAppOptIn = *in.WhatsAppOptIn
		t.profile.WhatsAppOptInAt = t.Engine.Now()
	}
	if n := strings.TrimSpace(in.Note); n != "" {
		t.profile.Notes = append(t.profile.Notes, t.Engine.Now().Format(time.DateOnly)+": "+n)
	}
	if err := t.Customers.Save(ctx, t.profile); err != nil {
		return nil, err
	}
	return map[string]string{"status": "saved"}, nil
}

func (t *Toolbox) transfer(_ context.Context, raw json.RawMessage) (any, error) {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	if !t.Engine.Business().IsOpenAt(t.Engine.Now()) {
		return nil, errors.New("staff are not available outside opening hours; offer to take a message instead")
	}
	if err := t.OnTransfer(in.Reason); err != nil {
		return nil, fmt.Errorf("transfer failed (%v); offer to take a message instead", err)
	}
	return map[string]string{"status": "transferring"}, nil
}

// --- helpers ---

func (t *Toolbox) owned(ctx context.Context, id string) (booking.Appointment, error) {
	if customer.IsAnonymous(t.Profile().Phone) { // review #5
		return booking.Appointment{}, errAnonymous
	}
	a, err := t.Engine.Get(ctx, id)
	if err != nil || a.CustomerPhone != t.Profile().Phone {
		return booking.Appointment{}, booking.ErrNotFound
	}
	return a, nil
}

func (t *Toolbox) parseLocal(s string) (time.Time, error) {
	ts, err := time.ParseInLocation(localTime, s, t.Engine.Business().Location())
	if err != nil {
		return time.Time{}, fmt.Errorf("time must be YYYY-MM-DDTHH:MM: %w", err)
	}
	return ts, nil
}

func (t *Toolbox) lang() i18n.Lang {
	if l := t.Profile().Language; l != "" {
		return l
	}
	return i18n.English
}

func (t *Toolbox) describe(a booking.Appointment) map[string]string {
	b := t.Engine.Business()
	svc, _ := b.Service(a.ServiceID)
	st, _ := b.StaffByID(a.StaffID)
	return map[string]string{
		"appointment_id": a.ID,
		"status":         string(a.Status),
		"service":        svc.Name,
		"staff":          st.Name,
		"start":          a.Start.In(b.Location()).Format(localTime),
		"weekday":        a.Start.In(b.Location()).Weekday().String(),
		"patient_name":   a.PatientName,
		"business":       b.Name,
	}
}

// planFollowups schedules WhatsApp messages only if the caller opted in (DPDP consent).
func (t *Toolbox) planFollowups(a booking.Appointment) string {
	if !t.Profile().WhatsAppOptIn {
		return "not sent: caller has not opted in to WhatsApp"
	}
	p := t.Profile()
	t.Followups.Schedule(followup.Plan(a, t.lang(), t.describe(a), t.Engine.Now(), p.MarketingOptIn)...)
	return "confirmation and reminders scheduled"
}

// addPatient remembers people this caller books for (family members).
func (t *Toolbox) addPatient(ctx context.Context, name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range t.profile.Patients {
		if strings.EqualFold(p, name) {
			return
		}
	}
	t.profile.Patients = append(t.profile.Patients, name)
	_ = t.Customers.Save(ctx, t.profile)
}

// --- schema helpers ---

type props map[string]any

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func tool(name, desc string, p props, required ...string) anthropic.ToolUnionParam {
	t := anthropic.ToolParam{
		Name:        name,
		Description: anthropic.String(desc),
		InputSchema: anthropic.ToolInputSchemaParam{Properties: map[string]any(p), Required: required},
	}
	return anthropic.ToolUnionParam{OfTool: &t}
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
