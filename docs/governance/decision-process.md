# Decision review process (D-012)

**Status:** approved by CA and CPO (round 2) · awaiting founder confirmation

**Rule:** no decision is final until the department chief who owns its area has reviewed it, and the
founder has confirmed it where needed. Chief personas and approval criteria are in
`docs/review/personas.md`. The decision register is `docs/decisions/README.md`.

## 1. What needs review: triggers

A decision needs review if **any** of these apply:

**Product and commercial**
- Changes MVP scope or priority (MoSCoW), acceptance criteria, journeys, metrics, or go/no-go criteria.
- Changes the ICP, messaging, or a public or marketing claim.
- Changes pricing or packaging, sets terms for one clinic, makes an exception to standard terms, or changes the pilot agreement.
- **Promises anything to a clinic or prospect**: features, dates, turnaround times.

**Technical**
- Adds or replaces a vendor or sub-processor, or signs vendor contract terms (DPA, data residency, SLA, minimum commit).
- Adds a new kind of personal data, or changes retention, consent, or recording.
- Changes authentication, tenant isolation, row-level security, or secrets handling.
- A destructive or non-additive database migration.
- Moves the latency budget or unit cost by more than 10%.
- Accepts a known risk or makes a security exception (e.g. Multi-AZ off, running a single app task).
- Contradicts an ADR or an approved section of `docs/MVP.md`.

**Organisational**
- Timeline, team, headcount, or this process itself.

**Routine (no review needed):** anything else inside an approved design, for example normal code, refactors, additive migrations, bug fixes, and changes to one clinic's own settings (hours, fees, doctors, holidays). Routine changes are described in the PR or change note.

## 2. Who reviews what

| Decision area | Reviewer(s) | Founder `[confirm]`? |
|---|---|---|
| Architecture, technology, data model | **CA** | No |
| Vendors and sub-processors (technical choice) | **CA** (CPO consulted if cost or UX changes) | No |
| **Vendor contract terms**: DPAs, residency, SLAs, minimum commits | **CA** | **Yes** |
| Security, privacy, compliance, retention, consent | **CA** (plus legal counsel before go-live) | Yes, if the change is legal or public |
| **Risk acceptances and security exceptions** (each must have an owner and an **expiry date**) | **CA** | Yes |
| **Incidents and postmortems** (Sev-1/Sev-2) | **CA** (CPO, if customers are affected) | Sev-1: yes |
| Product scope, priority, acceptance criteria, journeys | **CPO** | No |
| Customer, market, ICP, pilot partners | **CPO** | No |
| Messaging and marketing claims | **CPO** (CA consulted on privacy or technical claims) | No |
| Pricing, packaging, standard pilot agreement | **CPO** (CA consulted on unit cost) | **Yes** |
| **Customer commitments**: per-clinic terms, pricing exceptions, promises of features or dates | **CPO** (fast path in §4) | **Yes** (money, contract, or promise) |
| **Feature requests** from clinics or prospects | **CPO**, through the intake in §5 | Only if promised |
| Metrics and go/no-go | **CPO** | No |
| Timeline, team | **Both** | Yes |
| Process and governance (including this document) | **Both** | Yes |

If a decision fits no row, the founder assigns a reviewer.

## 3. Standard path
1. **Propose.** Add a register row with status `proposed`. Write `docs/decisions/D-NNN-title.md` covering:
   - context
   - the options considered
   - the recommendation
   - the impact on cost, timeline, and risk
2. **Review.** The owning chief(s) review it against their persona criteria and return `APPROVED` or `CHANGES REQUESTED`, with blocking and non-blocking items.
   - **Turnaround:** 2 working days by default; 1 working day until the go/no-go date; same day for week 1–2 evidence decisions.
   - If a review misses its deadline, the founder decides and the review happens afterwards.
3. **Revise** until every reviewing chief approves. Log each round in the decision record.
4. **Confirm.** For `[confirm]` items, the founder confirms explicitly. A reviewer's approval is never the founder's confirmation.
5. **Record.** Update the register and the affected documents (`MVP.md`, ADRs).

If the chiefs disagree, the founder decides and the dissent is recorded.

## 4. Commercial fast path (until go/no-go, 19 Feb 2027)

During a sale or demo, the founder may agree terms **on the spot** if they stay within these limits:

| Term | Limit |
|---|---|
| Monthly price | No lower than **₹3,499**; ₹2,999 only for clinics already quoted it (D-007a). Any price below ₹3,499 combined with an overage waiver needs a CA unit-cost check first |
| Discount duration | **No longer than 6 months** (the founding term) |
| Pilot length | Extended by **up to 14 days**. The go/no-go measurement window (days 8–30) is **unchanged** so results stay comparable; extension days are reported separately |
| Go-live date | Any date **within the delivery plan** (§9 of `MVP.md`) |
| Overage waiver | **Up to 3 months**, and **at most 1,500 min/month** |

- **Within the limits:** add a register row (no full record needed) with status `retro-review`. The CPO reviews it within **1 working day**. The founder agreeing the deal **counts as their `[confirm]`**, so there is no second confirmation step.
- **Outside the limits:** CPO review before agreeing, within 1 working day.
- **Feature or date promises** are **never** made on the fast path. They go through §5.

## 5. Feature-request intake
- Log every request from a clinic or prospect in `docs/decisions/feature-requests.md` with the clinic, the request, and the date.
- The CPO triages the log weekly: Must / Should / Could / Won't, or "already planned". **Until go/no-go, prospect requests that block a signing are triaged within 1 working day.**
- **Nothing is promised to a clinic before the CPO has triaged it.** The answer to the clinic is "noted, we'll confirm by <date>". The "Told clinic by" date is mandatory in the log.
- Some items are evidence-triggered. For example, C2 (Google Calendar sync) is promoted only if at least 2 partners need it. The CPO keeps the count.

## 6. Urgent decisions and incidents

**Severity:**
- **Sev-1:** a wrong booking that harmed a patient; personal data exposed or a cross-tenant leak; all calls failing for > 15 min.
- **Sev-2:** a wrong booking without harm; degraded service (> 10% of calls ending in fallback, or p95 latency > 2× budget) for > 30 min; WhatsApp reminders not sent for > 2 h.
- **Sev-3:** everything else.
- **Who may declare urgent:** the founder or the Engineering Lead (on-call).
- **What an urgent decision may cover:** only **reversible mitigations**, for example:
  - switching to a fallback vendor that is already approved
  - disabling a feature
  - forwarding calls to the staff mobile
  - rolling back a deploy

  An urgent decision is reviewed afterwards, within 2 working days, with status `retro-review`.
- **Changes to how data is handled are never unilateral**, even when urgent. This covers recording, retention, consent, tenant isolation, and new processors. They need **real-time agreement from both the founder and the CA**.
- **Sev-1 data breach** (personal data exposed or a cross-tenant leak):
  1. Contain the breach immediately.
  2. Notify the founder and CA within 1 hour.
  3. Notify **legal counsel the same day**.
  4. Notify affected clinics within 24 hours.
  5. Support the clinics' notifications to the Data Protection Board and the affected individuals without delay, as the DPDP Act requires.
  6. Write a postmortem (CA review) within 5 working days.
- **Evidence decisions that fail their criteria:** the approved fallback in `MVP.md` applies automatically, for example a DTMF-heavy flow, IndicConformer, or a SIP trunk. Any other response needs the standard path.

## 7. Reversals
Reversing or materially changing an approved decision goes through the same path, by the same reviewers.
