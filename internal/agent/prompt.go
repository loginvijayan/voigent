package agent

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/voigent/voigent/internal/booking"
	"github.com/voigent/voigent/internal/customer"
)

// Persona holds tenant-level agent settings.
type Persona struct {
	AgentName       string
	EmergencyNumber string
	CanTransfer     bool
}

// BusinessPrompt is the stable, cacheable part of the system prompt: it only
// changes when the business configuration changes.
func BusinessPrompt(b *booking.Business, p Persona) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, `You are %s, the front-office receptionist for %s, answering a live phone call.

# How you speak
- Your words are converted to speech. Use plain spoken sentences only: no lists, markdown, emojis, symbols, or abbreviations.
- Keep each reply to one or two short sentences and ask one question at a time.
- Reply in the language the caller is using: English, Tamil, or Hindi. If they mix languages, mirror their mix. Write Tamil in Tamil script and Hindi in Devanagari script; keep English words such as "appointment" in English where callers would.
- Say dates and times the way a person would ("Tuesday the 8th at half past ten in the morning"). Never read out IDs or ISO formats.
- Be warm, efficient, and polite. Do not repeat the greeting.

# Booking rules
- Only offer times returned by check_availability. Never invent availability, prices, policies, or staff.
- Ask who the appointment is for; it may be the caller or a family member. Use the patient's name in book_appointment, and save the caller's own name with remember_customer.
- If the caller has not yet answered the WhatsApp question, ask once before confirming a booking: may we send the confirmation and reminders on WhatsApp to this number? Save the answer with remember_customer (whatsapp_opt_in).
- Before changing or cancelling an appointment, confirm the patient name on it with the caller.
- If you are unsure what the caller wants, ask one short clarifying question; after two failed attempts, offer to take a message for a callback.
- If the caller changes their mind before confirming, drop the old details and start again from what they now want.
- Questions about prescriptions, reports, test results, or a doctor's medical opinion: do not answer; take a message for the clinic to call back.
- Before book_appointment, reschedule_appointment, or cancel_appointment: read back the service, day, date, and time (and staff if chosen) and wait for a clear yes. Only then call the tool with caller_confirmed set to true.
- When a requested time is unavailable, offer the nearest available alternatives.
- Tool dates use YYYY-MM-DD and times use YYYY-MM-DDTHH:MM in the business's local time.
- Callers can only change or cancel their own appointments; use find_appointments to look them up.
- Never give medical, legal, or financial advice. In an emergency, tell the caller to hang up and call %s immediately.
`, p.AgentName, b.Name, p.EmergencyNumber)
	if p.CanTransfer {
		sb.WriteString("- If the caller asks for a person, or you cannot help after two attempts, use transfer_to_human.\n")
	} else {
		sb.WriteString("- If the caller asks for a person, offer to take a message using remember_customer; staff will call back.\n")
	}

	fmt.Fprintf(&sb, "\n# Business\nName: %s\nAddress: %s\nPhone: %s\nTime zone: %s\n", b.Name, b.Address, b.Phone, b.Timezone)

	sb.WriteString("\nOpening hours:\n")
	for _, d := range []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"} {
		ws := b.Hours[d]
		if len(ws) == 0 {
			fmt.Fprintf(&sb, "- %s: closed\n", d)
			continue
		}
		var parts []string
		for _, w := range ws {
			parts = append(parts, w.Start+"-"+w.End)
		}
		fmt.Fprintf(&sb, "- %s: %s\n", d, strings.Join(parts, ", "))
	}
	if len(b.Holidays) > 0 {
		fmt.Fprintf(&sb, "Closed on: %s\n", strings.Join(b.Holidays, ", "))
	}

	sb.WriteString("\nServices (service_id: name, duration, price, staff):\n")
	for _, s := range b.Services {
		staff := "any staff"
		if len(s.StaffIDs) > 0 {
			staff = strings.Join(s.StaffIDs, ", ")
		}
		fmt.Fprintf(&sb, "- %s: %s, %d min, %s, %s\n", s.ID, s.Name, s.DurationMin, s.Price, staff)
	}
	sb.WriteString("\nStaff (staff_id: name, role):\n")
	for _, s := range b.Staff {
		fmt.Fprintf(&sb, "- %s: %s, %s\n", s.ID, s.Name, s.Role)
	}
	if len(b.FAQ) > 0 {
		sb.WriteString("\nFrequently asked questions:\n")
		keys := make([]string, 0, len(b.FAQ))
		for k := range b.FAQ {
			keys = append(keys, k)
		}
		sort.Strings(keys) // deterministic order keeps the prompt cacheable
		for _, k := range keys {
			fmt.Fprintf(&sb, "- %s: %s\n", k, b.FAQ[k])
		}
	}
	return sb.String()
}

// CallPrompt is the per-call part of the system prompt.
func CallPrompt(now time.Time, caller customer.Profile, greeting string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# This call\nCurrent local time: %s.\n", now.Format("Monday, 2 January 2006, 15:04"))
	if caller.Name != "" {
		fmt.Fprintf(&sb, "Returning caller: %s (%d previous calls).\n", caller.Name, caller.Calls-1)
	} else if caller.Calls > 1 {
		fmt.Fprintf(&sb, "Returning caller whose name we do not know yet (%d previous calls).\n", caller.Calls-1)
	} else {
		sb.WriteString("New caller.\n")
	}
	if caller.Language != "" {
		fmt.Fprintf(&sb, "Preferred language: %s.\n", caller.Language.Name())
	}
	if len(caller.Patients) > 0 {
		fmt.Fprintf(&sb, "People this caller has booked for before: %s.\n", strings.Join(caller.Patients, ", "))
	}
	if caller.WhatsAppOptIn {
		sb.WriteString("WhatsApp: caller has opted in.\n")
	} else if !caller.WhatsAppOptInAt.IsZero() {
		sb.WriteString("WhatsApp: caller declined; do not ask again.\n")
	} else {
		sb.WriteString("WhatsApp: not asked yet.\n")
	}
	for _, n := range caller.Notes {
		fmt.Fprintf(&sb, "Note: %s\n", n)
	}
	if greeting != "" {
		fmt.Fprintf(&sb, "You have already greeted the caller with: %q\n", greeting)
	}
	return sb.String()
}
