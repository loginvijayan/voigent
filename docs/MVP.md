# VoiGent MVP — Front Office Voice Agent

> **PARKED** on 2026-12-01 by founder decision (D-018). Active work: `docs/LOCAL_FIRST.md`.
> The approvals below remain valid for when this plan is resumed; dates will be re-planned then.

**Version:** v3.1 (2026-12-01) · **Status: APPROVED by CA and CPO (round 3)** · **Reviewers:** Chief Architect (CA), Chief Product Owner (CPO) — see
`docs/review/personas.md`; review history in `docs/review/review-log.md`.

**Product:** an AI receptionist that answers a clinic's phone calls when staff can't. It books,
reschedules and cancels appointments, answers FAQs, and sends WhatsApp confirmations and reminders.
It works in **English, Tamil and Hindi**, including code-mixed speech (Tanglish, Hinglish).

Items marked **[confirm]** are proposals that the founder must confirm. Everything else is decided.

---

## 1. Customer

### 1.1 Ideal customer profile (beachhead — decided: clinics)
- **Clinic type:** independent **dental, dermatology and physiotherapy clinics** with **1–4 doctors**.
- **Location:** **Chennai** first, then Coimbatore.
- **Call volume:** **≥ 40 inbound calls/day**.
- **Front desk:** **1 receptionist** who is also handling walk-ins, billing and the phone. There are visible missed calls at peak hours (10–12, 17–20) and after hours.
- **Booking today:** a paper register, a spreadsheet or basic clinic software. No online booking that callers actually use.
- **Owner:** reachable on WhatsApp and can decide on ₹3–5k/month without a committee.
- **Disqualifiers:**
  - hospitals or chains with an IVR or call centre already
  - clinics that take walk-ins only
  - < 15 calls/day

### 1.2 Buyer, user, caller

| Role | Who | Main pain | What they need from VoiGent |
|---|---|---|---|
| **Buyer** | Owner-doctor | Lost patients from missed calls; no-shows waste chair time | Proof of recovered bookings and fewer no-shows, every week |
| **User** | Front-desk receptionist | Phone rings while serving patients at the desk; reminder calls take hours | Fewer interruptions, an accurate schedule, a clear callback list |
| **Caller** | Patient or family member (often booking for a child or parent) | Can't get through; language barriers | Quick booking in their language, any time, with a confirmation |

### 1.3 Pitch
*"Your receptionist that never misses a call, in Tamil, Hindi and English, 24/7, with WhatsApp
reminders that cut no-shows."*

## 2. Commercial plan

### 2.1 Pricing hypothesis [confirm]
- **Standard plan:** **₹4,999/month per location**, including **1,000 AI minutes**; **overage ₹4/min**.
  For comparison, a receptionist costs about ₹15,000/month.
- **Why 1,000 minutes:** at ≥ 40 calls/day, 30–40% forwarded and ~2 min per call, a clinic uses ~700–950 min/month. The plan includes that usage, so typical clinics don't pay overage.
- **Founding-partner price for pilot clinics:** **₹3,499/month for 6 months, overage waived for the first 3 months** up to a fair-use cap of 1,500 min/month. This is a deliberate customer-acquisition cost. Any clinic already quoted ₹2,999 keeps that price.
- **Pilot agreement:** signed **before go-live**. It covers a 30-day free pilot, the success targets in §5, and the clinic's commitment to:
  - share baseline data
  - enter walk-ins and desk bookings in VoiGent
  - convert at the founding price if the targets are met
- **Unit-cost ceiling:** variable cost **≤ ₹2.5 per AI minute** (see §7.10). That gives gross margin ≥ 50% at list price even at full usage, and ~52–65% at typical usage.

### 2.2 Sales motion
1. Prospect list of 40 clinics matching the ICP: personal network, dental associations, Google Maps.
2. **Demo number:** one number, which auto-detects the caller's language. The prospect calls it as a "patient".
3. **15-minute live demo:** the clinic's own services and doctors are loaded beforehand, using concierge setup.
4. Sign the pilot agreement.
5. Concierge onboarding (§4 S1).
6. Go-live.
7. **Day-25 conversion meeting** with the ROI report.

**Accountable:** the Founder, who signs **5 design partners by end of week 5 (Jan 3)**, with 2 more as backup.

## 3. MVP scope (MoSCoW)

| ID | Feature | Priority |
|---|---|---|
| M1 | Answer forwarded calls 24/7 with the clinic's name; EN/TA/HI auto-detected, with switching mid-call | **Must** |
| M2 | Book, reschedule and cancel, with read-back confirmation; FAQs (hours, address, fees, services) | **Must** |
| M3 | Recognise returning callers: caller name, language, and the patients they book for | **Must** |
| M4 | WhatsApp confirmation, plus reminders 24 h and 2 h before, **only with consent given on the call** | **Must** |
| M5 | Handoff: live transfer during hours, otherwise a callback task with the reason | **Must** |
| M6 | Staff web app (mobile-friendly): today's schedule, add/cancel booking, block slots or leave, callback queue, call log with summary and transcript | **Must** |
| M7 | Daily 8:00 WhatsApp digest to front desk and owner: today's bookings, callbacks, repeat no-shows | **Must** |
| M8 | Weekly owner ROI report: calls answered, bookings made, after-hours bookings, no-show trend | **Must** |
| M9 | Demo number with language auto-detect | **Must** |
| S1 | Post-visit Google review request on WhatsApp (marketing template, opt-in only) | Should |
| S2 | Post-call one-tap CSAT on WhatsApp (1–5) | Should |
| C1 | Self-serve onboarding wizard (concierge setup for the pilot instead) | Could |
| C2 | Google Calendar two-way sync | Could (only if ≥ 2 partners require it) |
| W | Outbound calls, payments, EMR/PMS integration, multi-location, voice cloning, mobile app, prescription/report/test-result queries, medical advice, next-visit recall campaigns | **Won't** |

### 3.1 User stories and acceptance criteria (Musts)

**M1 Answer.** *As a caller, I want my call answered at once in my language.*
- AC1: A forwarded call is answered within 2 rings. The greeting names the clinic.
- AC2: If the caller speaks Tamil or Hindi, the agent replies in that language from the next turn. Code-mixed speech is answered in the same mix.
- AC3: p95 time from the caller's end of speech to the first agent audio is ≤ 1.5 s on simple turns and ≤ 2.5 s on turns that use a tool, with a filler phrase at 0.7 s (§7.3).

**M2 Book / reschedule / cancel.** *As a caller, I want to book, change or cancel without waiting for staff.*
- AC1: The agent offers only slots returned by `check_availability`. Example: a Tamil caller says "நாளைக்கு சாயங்காலம்" ("tomorrow evening"); the agent offers ≤ 3 evening slots for tomorrow.
- AC2: Before any change, the agent reads back the patient name, service, doctor, day, date and time. It commits only after an explicit yes.
- AC3: A booking appears on the staff schedule within 5 s. If the caller opted in, a WhatsApp confirmation arrives within 60 s.
- AC4: Reschedule and cancel apply only to appointments made from the caller's number, after the patient name is confirmed. The freed slot is bookable again at once.
- AC5: An FAQ answer comes only from the clinic's configured facts. Otherwise the agent offers a callback.

**M3 Memory.** *As a returning caller, I don't want to repeat myself.*
- AC1: On a repeat call, the agent greets in the caller's last language and uses the caller's name.
- AC2: When a caller books for a family member, the caller's own name is unchanged. The agent offers known patients: "Is this for Meena again?"

**M4 WhatsApp.** *As an owner, I want automatic reminders so fewer patients miss appointments.*
- AC1: Consent is captured once per patient phone number, with a timestamp and its source. The source is either the agent on a call or a staff member when entering a desk booking (M6 AC1). No message is sent without it.
- AC1b: Marketing messages (S1 review request) need a **separate** consent. Reminder consent never covers them.
- AC2: Confirmation within 60 s; reminders at T-24 h and T-2 h (skipped if already past). A reschedule replaces them and a cancel removes them.
- AC3: Templates are approved in EN/TA/HI. The patient can reply "1 = confirm, 2 = reschedule (callback)".

**M5 Handoff.** *As a caller, I can reach a person when I need one.*
- AC1: "I want to talk to someone" during hours transfers to the staff mobile within 10 s. The caller hears "connecting you".
- AC2: If the transfer is unanswered for 25 s, or it is after hours, the agent takes a message and creates a callback task: caller, patient, reason, language, transcript link. Staff get a WhatsApp alert.
- AC3: The transfer target can never be the clinic's own number, because that forwards back to VoiGent. Config validation rejects it.

**M6 Staff app.** *As a receptionist, I keep one accurate schedule without extra work.*
- AC1: Adding a walk-in or desk booking takes ≤ 15 s and ≤ 4 taps on a phone. The booking captures:
  - patient name
  - patient mobile number
  - language (EN/TA/HI, defaults to the clinic's usual language)
  - **"Patient agreed to WhatsApp reminders"** (Y/N). Staff ask the patient. The box is unticked by default and is stored with the staff member's ID and a timestamp.

  Desk bookings get the same confirmation and reminders as AI bookings when consent is Y.
- AC2: Blocking a doctor's leave or a slot removes it from AI availability at once.
- AC3: The callback queue shows open tasks oldest first. Marking one done records who and when.
- AC4: Each call shows a 2-line summary, the outcome (booked / rescheduled / cancelled / FAQ / callback / transfer / abandoned) and the transcript.
- AC5: Login is passwordless. There are 2 roles: owner (everything) and staff (no billing or settings).

**M7 Digest.** AC: sent at 08:00 local time on working days. It lists:
- today's appointments by doctor
- open callbacks
- patients with ≥ 2 no-shows in 90 days (flagged, never auto-blocked)
- a **forwarding health line**: "No after-hours calls reached VoiGent last night — please check call forwarding" when that happens on a day after a normal working day.

**M8 ROI report.** AC: every Monday 09:00 the owner receives:
- answered calls vs. baseline missed calls
- bookings made by the AI, and how many were after hours
- no-show rate vs. baseline
- callback count
- estimated hours saved

**M9 Demo.** AC: one public number. The caller's language is auto-detected. The clinic used is the "Demo Dental Care" profile; it resets nightly.

## 4. Journeys

### 4.1 Caller journeys
Each row is an eval script in EN, TA and HI (`ml/evals/journeys/`), run in CI against the text agent
and in a weekly sample of real calls.

| # | Journey | Expected agent behaviour | Recorded outcome | Staff follow-up |
|---|---|---|---|---|
| C1 | New caller books for self | Gets name, service, preferred time → offers slots → read-back → books → asks WhatsApp consent | booked | none |
| C2 | Booking for a family member | Asks who it is for → books under the patient's name → caller profile unchanged | booked | none |
| C3 | Returning caller | Greets in the stored language and uses the name; offers known patients | booked / other | none |
| C4 | Reschedule / cancel | find → confirm patient name → read-back → change → WhatsApp updated | rescheduled / cancelled | none |
| C5 | Requested time is full | Offers ≤ 3 nearest alternatives, then the next open day | booked / callback | callback if none fit |
| C6 | Unclear request / poor audio | One clarifying question; 2nd failure → offers a callback; digits can be keyed on the phone keypad (DTMF) | callback | call back |
| C7 | Changes mind mid-booking | Drops the earlier details and restarts the read-back with the new ones | booked / abandoned | none |
| C8 | Wrong number / not a clinic matter | States the clinic name and offers help; ends politely | wrong_number | none |
| C9 | Emergency (pain, bleeding, accident) | Immediately: "please call 108 now"; offers an urgent callback; **no triage** | emergency | **urgent WhatsApp alert** |
| C10 | Wants a human, during hours | Transfers; if unanswered for 25 s → takes a message | transfer / callback | answer or call back |
| C11 | Wants a human, after hours | "The clinic opens at 9." Takes a message with the reason | callback | call back at opening |
| C12 | Medical / prescription / report question | Doesn't answer; takes a message for the doctor | callback | doctor calls back |
| C13 | Repeat no-show books again | Books normally; flagged in the digest | booked | front desk decides |
| C14 | System failure mid-call | Fallback ladder (§7.4): apology in the caller's language → transfer, or callback task | failed | **call back within 30 min** |

### 4.2 Clinic journeys
| # | Journey | Definition |
|---|---|---|
| S1 | **Onboarding (concierge, ≤ 2 h of clinic time)** | 1) A 30-min call to collect doctors, services, durations, fees, hours, holidays and FAQs → our team configures it. 2) Assign the clinic's VoiGent number. 3) Set up call forwarding with the clinic, following our guide for each carrier (Jio/Airtel/BSNL landline or mobile): **forward on busy, on no answer after 20 s, and when unreachable**; after hours, the default is to **publish the VoiGent direct number on Google Business Profile as the after-hours line**, with unconditional forwarding by the receptionist as the alternative. Before signing, confirm the clinic's carrier supports conditional forwarding (this is especially uncertain on BSNL landlines). 4) A test call in each language with the owner. 5) Staff training in 15 min: add/cancel booking, block a slot, callback queue. 6) Collect baseline data (§5.1). |
| S2 | **Daily use** | 08:00 digest. Desk bookings and walk-ins go into the staff app. AI bookings appear live. The callback queue is cleared twice a day. **Rule: the VoiGent schedule is authoritative for bookable slots.** |
| S3 | **Handoff** | Transfers ring the staff mobile. Missed transfers and after-hours requests become callback tasks with a WhatsApp alert. |
| S4 | **Weekly owner review** | The Monday ROI report, plus a 10-minute check-in call with us during the pilot. |
| S5 | **Change settings** | During the pilot, the owner sends changes (fees, hours, leave) to us on WhatsApp; we apply them within 4 working hours. Leave and slot blocks are self-serve in the staff app. |
| S6 | **Pilot close** | Day 25: ROI report, owner interview (5 questions plus NPS), conversion decision. |

## 5. Success metrics and pilot

### 5.1 Baseline (from each clinic, collected at signing)
The pilot weeks run over Christmas, New Year and Pongal, which distort call volume and no-shows, so the baseline uses **October–November 2026** data:
- **Missed-call rate**, from November carrier or phone call logs (missed ÷ total inbound). Where logs are unavailable, use 2 weeks of live counting.
- **No-show rate**, from 8 weeks of the register (Oct–Nov): no-shows ÷ booked appointments.
- **Receptionist phone time**, self-reported in hours per day.

### 5.2 Pilot targets (measured over days 8–30, after a 1-week settling period)

| Metric | Definition | Target |
|---|---|---|
| Answer rate | Forwarded calls answered by VoiGent ÷ forwarded calls | ≥ 98% |
| **North-star: booking-intent calls completed without staff** | Calls with intent book/reschedule/cancel that ended in that outcome with no transfer or callback ÷ all booking-intent calls (intent labelled by the summary, with 10% human-audited) | **≥ 70%** |
| Wrong bookings | Wrong patient, doctor, date or time, found by staff or patient ÷ AI bookings | < 2% |
| No-show reduction | Relative change vs. baseline for **all reminded appointments**, reported separately for AI-booked and desk-booked | ≥ 25% |
| Reminder coverage | Appointments with WhatsApp consent ÷ all appointments (AI + desk) | ≥ 60%. If below this in pilot week 1, re-train staff at the weekly check-in |
| Caller CSAT | WhatsApp 1–5, of those who respond | ≥ 4.0 |
| Owner time saved | Owner/receptionist reported, weekly | ≥ 5 h/week |
| Latency | p95 end of speech → first audio, simple turns | ≤ 1.5 s |

### 5.3 Go / no-go (Feb 19, 2027)
- **Go** (scale to 25 clinics):
  - ≥ 3 of 5 clinics meet the answer-rate, north-star and wrong-booking targets, **and**
  - ≥ 3 sign at the founding price, **and**
  - no unresolved Sev-1 incident (wrong booking that harmed a patient, or a data leak).
  - The no-show reduction is **reported but does not gate** the decision. One month on 5 clinics is too small a sample to gate on, but the result is the centrepiece of each day-25 conversion meeting.
- The figures shown at the day-25 meeting (Feb 11–12) are **partial** (days 8–25). Final numbers are confirmed at go/no-go on Feb 19.
- **Iterate:** targets missed but the clinics still want to continue → 3-week fix cycle, then re-measure.
- **No-go:** fewer than 2 clinics would pay → revisit the ICP (e.g. salons) or the value proposition.

## 6. Team [confirm]
- **Founder / Product Owner** (1.0): partners, sales, onboarding, pilot success.
- **Engineering Lead** (1.0): Go core, telephony, latency, reliability.
- **Backend engineer** (1.0): booking engine, Postgres, agent tools, WhatsApp.
- **Full-stack / DevOps engineer** (1.0): staff app, infrastructure, observability, security.
- **Speech/ML engineer** (0.5, contract): bake-off, evals, prompt tuning.

That is 4.5 FTE in total, using Claude Code for implementation. If there are only 2 engineers, the go-live
date moves out by 3 weeks (§9) and M8 moves to week 2 of the pilot.

## 7. Architecture

### 7.1 Components
| Concern | Decision |
|---|---|
| Core | **Go modular monolith**, one binary, **multi-tenant**: tenant resolved from the dialled number (`To`) → `tenants` table |
| Hosting | **AWS ap-south-1 (Mumbai)**: ECS Fargate ×2 tasks behind an ALB, RDS Postgres 16 (Multi-AZ off for the pilot, daily snapshots + PITR) |
| Telephony | Adapter interface. **Indian DIDs: Exotel or Plivo**, decided by week 2 (§7.2). Twilio for development only |
| LLM | **Claude Haiku 5.5**, effort `low`, prompt caching on business prompt and tools. Primary: Claude API. **Fallback: Claude on Amazon Bedrock** (verify model and regional availability in week 1) |
| Speech | `speech.STT`/`TTS` interfaces. Primary is the Indic streaming vendor that wins the bake-off; secondary is the runner-up vendor, switched by health checks |
| Data | Postgres: tenants, staff, services, schedules, appointments (exclusion constraint), customers, consents, calls, transcripts, callbacks, audit_log, jobs |
| Jobs | **Postgres-backed durable queue (`river`)**, unique on `(appointment_id, kind)`. No NATS in the MVP |
| WhatsApp | Meta WhatsApp Cloud API via a BSP. Utility templates (confirmation, reminder, cancel), marketing template (review request, S1) |
| Staff app | **Go server-rendered (`html/template` + htmx)**, mobile-first. No separate Next.js stack for the pilot |
| Observability | OpenTelemetry traces (spans: endpointing, STT, LLM round, tool, TTS, transport) → Grafana Cloud; structured logs with PII redaction |
| Evals | Python, offline: speech bake-off, journey scripts C1–C14, latency reports |

### 7.2 Telephony topology
- **Clinic number:** each clinic keeps its existing number. Calls reach VoiGent by conditional forwarding (S1 step 3) to a **dedicated VoiGent DID per clinic**. The DID identifies the tenant.
- **Transfer:** VoiGent calls the configured **staff mobile**, which must not be forwarded to VoiGent. Config rejects transfer numbers equal to the clinic's numbers, and every transferred leg carries a loop-guard marker. Implementation is the provider's call-transfer API (Exotel/Plivo transfer, or a Twilio REST call update with `<Dial>`).
- **DTMF:** keypad events are passed into `voice.Call`. Used as a fallback for digits and yes/no confirmations.
- **Provider check in week 1** (exit criterion end of week 2). Choose the provider that meets all 6:
  1. bidirectional media streaming
  2. mid-call transfer
  3. DTMF events
  4. DID allocation time after KYC
  5. **the original caller's number arrives on forwarded calls**, tested on Jio, Airtel and BSNL, mobile and landline, for each carrier used by signed clinics
  6. **an unanswered transfer returns to the agent with a new media stream**

  If neither meets all 6: use a SIP trunk (Indian carrier) into LiveKit SIP, which adds 1 week.
- **Fallback when caller ID is missing or wrong:** applies when `From` is withheld or equals any of the clinic's own numbers. The agent asks the caller to key in their mobile number (DTMF) and reads it back. Only then does it look up the caller, run ownership checks or send WhatsApp. These calls are flagged in metrics per carrier.
- **Keyed-in numbers are unverified:** the first WhatsApp message to such a number asks for a "1 = yes, this is my number" reply, and reminders start only after that reply.
- **Fallback for unanswered transfers:** if the provider cannot return the call to the agent, the transfer goes to the staff mobile's voicemail. A callback task is created with the reason (M5 AC2 still holds through the callback task).

### 7.3 Latency budget (measured with OTel on real Indian PSTN calls from week 3)
**Acceptance target (M1 AC3):** p95 end to end, from the caller's end of speech to the first outbound audio frame, **≤ 1.5 s** for simple turns. It is measured directly as one span. The stage budgets below **add up to 1.5 s** and act as diagnostic targets for finding which stage to fix.

| Stage (each an OTel span) | Budget |
|---|---|
| End-of-speech detection (provider endpointing) | 350 ms |
| STT final transcript after endpoint | 200 ms |
| LLM time to first token (Haiku, cached prompt) | 500 ms |
| **Time to first speakable sentence** (chunker, first clause ≥ 12 chars) | 150 ms |
| TTS first audio byte | 200 ms |
| Transport (Mumbai → carrier → caller) | 100 ms |
| **Total** | **1,500 ms** |

**Tool turns** add a tool call (≤ 50 ms, local DB) plus a 2nd LLM round: an extra ≤ 1.0 s, so the end-to-end target is ≤ 2.5 s, with a **filler phrase at 0.7 s**. Latency reports show p95 for simple turns and tool turns side by side, per language.

**Levers if a stage is over budget:**
- Endpointing: provider tuning, shorter silence window.
- LLM: effort low, shorter prompt, Bedrock endpoint.
- First sentence: the prompt asks the agent to lead with a short clause.
- TTS: a faster voice/vendor, or cached audio for common phrases.

**Week-1 measurement:** India → LLM time to first token (TTFT) for the Claude API and for Bedrock.
If p95 is > 600 ms, the fallback becomes primary, or effort drops and the prompt is trimmed.

### 7.4 Failure handling (fallback ladder)
| Failure | Handling |
|---|---|
| LLM error or timeout (> 3 s) | Retry once on the fallback endpoint → spoken fallback line in the caller's language → transfer during hours, or callback task + staff WhatsApp alert |
| STT/TTS vendor down | Health check switches to the secondary vendor. If both are down: a pre-recorded line, then forward the call to the staff mobile (hours) or record a voicemail and create a callback task |
| Call dropped mid-flow | The call record keeps the partial intent and slots heard. A callback task with "dropped during booking" is created and staff are alerted |
| Double booking | Prevented in the database (§7.5). On conflict at commit, the agent re-offers slots |
| WhatsApp send failure | Retry with backoff for 1 h, then flag in the digest |
| App instance crash | 2 Fargate tasks. Calls on the failed task drop and are handled as above. Jobs survive in Postgres |
| Deploys | ALB deregistration delay ≥ 15 min (the maximum call length) so live calls finish. Deploy windows are 22:00–07:00 IST |
| Fallback audio | Fallback lines are **pre-recorded per language** and played without TTS (the scaffold uses TTS until week 5) |

The scaffold already speaks the fallback line and raises a callback event on agent/STT failure
(`internal/voice/session.go`). Retry, vendor switching, transfer and persistence come in weeks 4–5.

### 7.5 Booking integrity
- **Database:** `EXCLUDE USING gist (business_id WITH =, staff_id WITH =, tstzrange(start_at, end_at) WITH &&) WHERE (status = 'booked')`, with the `btree_gist` extension. This is the guarantee. The in-process mutex is only for development.
- **Idempotency:** two layers.
  - `(call_id, tool_use_id)` covers retries.
  - A **semantic unique key** on active bookings, `(business_id, customer_phone, patient_name, service_id, start_at)`, covers re-issued tool calls after a barge-in rollback. The in-memory engine already treats same phone + service + start as idempotent.
- **Staff blocks:** slot and leave blocks are stored as rows of `kind = 'block'` with `status = 'booked'`, so the exclusion constraint applies to them too.
- **Caller-ID spoofing:** reschedule/cancel require the patient name on the booking to be confirmed (M2 AC4).

### 7.6 Security and privacy
Full note: `docs/compliance/dpdp.md`.
- **Webhook and stream security:**
  - Twilio-style webhook signatures are validated.
  - A **single-use signed stream token**, valid for 2 minutes, is minted by the voice webhook. It binds the call ID, caller and dialled number, so a forged WebSocket cannot assume a caller's identity (implemented + tested).
  - The Exotel/Plivo adapter uses the equivalent mechanism.
- **Tenant isolation:** `business_id` on every row, plus Postgres row-level security keyed by `SET LOCAL app.tenant` inside each transaction, which is safe with pooled connections. A CI test asserts that a session for tenant A reads 0 rows of tenant B.
- **Startup checks:** in production, the server refuses to start without `TWILIO_AUTH_TOKEN`/provider credentials and `STREAM_SIGNING_SECRET`.
- **Single-use stream token:** replays are rejected. This is implemented per process today; week 4 persists it as a unique row in Postgres so it holds across replicas. **Until then, run a single app task.**
- **Secrets:** stored in AWS Secrets Manager. Nothing goes in config files.
- **Audit log:** every booking change records the actor (agent/staff/user ID), call ID, tool input, before and after.
- **Retention and opt-in:**
  - Transcripts: 90 days. Audio is not recorded in the pilot, and the greeting does not claim recording.
  - WhatsApp opt-in is captured on the call with a timestamp (implemented in the agent tools).

### 7.7 Tenant and scale path
- **Week 4:** one deployment serves all pilot clinics and the demo number.
- **Scale path (no rewrite):**
  - split `speech`/`voice` into a separate media service when CPU-bound
  - read replicas
  - per-tenant model and vendor settings
  - the on-device/on-prem Rust core is Phase 3 for customers who require it

### 7.8 What exists in the repo today (scaffold v0.2)
**Implemented and tested:**
- booking engine (in memory)
- agent with read-back gate, ownership checks, patient vs caller, WhatsApp consent gating, marketing consent kept separate
- follow-up planning
- µ-law and VAD
- sentence chunking
- Twilio adapter with a signed, single-use stream token
- fallback line + callback event

**Not built yet** (scheduled in §9):
- Postgres
- tenant routing
- Indian provider adapter
- speech providers
- transfer
- DTMF
- staff app
- WhatsApp sender
- OTel
- durable jobs

### 7.9 Build vs buy
- **Buy:** telephony, speech, LLM, WhatsApp BSP, hosting.
- **Build:** booking engine, agent, orchestration, staff app. These are the product and the moat.
- **Not used in the MVP:**
  - Kubernetes (Fargate is enough)
  - NATS (Postgres queue)
  - Next.js (server-rendered Go)
  - a self-hosted GPU speech stack (evaluated, not deployed)

### 7.10 Unit-cost model (estimates; verify with vendor quotes in week 1)
| Item | Est. ₹ per AI minute |
|---|---|
| Carrier DID + inbound minutes | 0.6–1.0 |
| Streaming STT | 0.5–1.0 |
| TTS (≈ 40% of the call is agent speech) | 0.3–0.8 |
| LLM (Haiku 5.5, cached prompt, ~6 turns/min) | 0.1–0.3 |
| Infrastructure (amortised over pilot volume) | 0.2 |
| **Total** | **1.7–3.3, ceiling 2.5** |

Plus WhatsApp, about 4 utility messages per booking for both AI and desk bookings (vendor rates apply). This is tracked weekly alongside the per-minute cost.

Tracked weekly in the pilot. If the ceiling is breached, the fixes are: a cheaper TTS for long FAQs,
caching FAQ audio, and moving STT to self-hosted.

## 8. Risks
| Risk | Likelihood | Mitigation | Owner | When | Exit criterion / fallback |
|---|---|---|---|---|---|
| Tamil STT accuracy on 8 kHz code-mixed audio | High | Bake-off on **200 real clips** (EN/TA/HI/mixed) from consenting volunteers over phone lines; vocabulary hints; read-back; DTMF | Speech/ML eng | Wk 1–2 | **Tamil CER ≤ 15% and slot-filling ≥ 90%** → pick vendor. Otherwise: DTMF-heavy flow for date/time and evaluate self-hosted IndicConformer (+1 wk) |
| Tamil/Hindi TTS quality | Medium | Naturalness rated by 5 native speakers (MOS) | Speech/ML eng | Wk 2 | MOS ≥ 3.8, else next vendor |
| Indian DID / KYC delay | Medium | Apply to Exotel **and** Plivo in week 1 | Eng Lead | Wk 1 | DIDs by wk 4, else SIP trunk / partner reseller |
| Caller ID lost on forwarded calls | Medium | Test each carrier wk 1–2; DTMF number capture as fallback | Eng Lead | Wk 1–2 | Real caller ID on ≥ 95% of forwarded test calls for each partner's carrier, else that clinic goes live with DTMF capture enabled |
| WhatsApp Business verification / template rejection | Medium | Start Meta verification wk 1 via BSP; submit 12 utility templates (4 kinds × 3 languages) + 3 marketing templates wk 2 | Backend eng | Wk 1–3 | Approved by wk 5, else SMS DLT templates as fallback (also long lead: start in parallel) |
| Latency over budget | Medium | Mumbai hosting, streaming, caching, filler | Eng Lead | Wk 3 | p95 simple turn ≤ 1.5 s on 50 real calls, else switch LLM endpoint / vendor |
| Hallucinated availability or facts | Medium | Tool-only slots, FAQ-only facts, journey evals | Backend eng | Wk 2+ | 0 invented slots in 300 eval runs |
| Vendor outage during pilot | Low–Med | Secondary vendors + fallback ladder | Eng Lead | Wk 4–5 | Chaos test: kill each vendor in staging, calls still end in transfer or callback |
| Staff don't enter desk bookings → double booking | Medium | ≤ 15 s entry, training, digest, DB constraint | Founder | Pilot | < 2% wrong bookings; check-in calls weekly |
| Partners not signed in time | Medium | 40-clinic pipeline from wk 1; 7 targeted for 5 | Founder | Wk 1–5 | 5 signed by Jan 3, else go-live with ≥ 3 and add later |

## 9. Delivery plan
Week 1 starts Tue Dec 1, 2026. Christmas, New Year and Pongal (around Jan 14–16) are holiday weeks.

| Week | Engineering | Procurement / compliance | Commercial |
|---|---|---|---|
| 1 (Dec 1) | Provider API checks; LLM TTFT India test; bake-off harness; collect clips | **Apply Exotel + Plivo KYC; start Meta/BSP verification**; vendor quotes | ICP list of 40; start outreach |
| 2 (Dec 7) | **Bake-off decision**; Postgres schema + exclusion constraint; tenant routing | Telephony provider decision; submit WhatsApp templates; processor DPAs | 10 demos booked |
| 3 (Dec 14) | Indian provider adapter + speech providers; first real PSTN call (EN); OTel spans | DPDP notice text EN/TA/HI final | Demos; first LOIs |
| 4 (Dec 21) | TA/HI on calls; transfer + DTMF; durable jobs; audit log | DIDs live | Sign partners; baseline data starts |
| 5 (Dec 28) | Staff app (schedule, add/cancel, block, callbacks); WhatsApp sender; fallback ladder | Templates approved; **legal counsel review of DPDP note + pilot agreement (D-011, D-017)** | **5 partners signed** (Jan 3) |
| 6 (Jan 4) | Digest, ROI report, call summaries; journey evals C1–C14 in CI; chaos tests | Security checklist | Concierge onboarding ×5 (config, forwarding, test calls) |
| 7 (Jan 11, Pongal) | Hardening, latency tuning, load test (20 concurrent calls) | — | Training; baseline collection closes |
| **8 (Jan 18)** | **Go-live** at 5 clinics; on-call rota | — | Daily check-ins in week 1 |
| 9–11 | Fix cycle from pilot data | — | Weekly reports; day-25 meetings (Feb 11–12) |
| 12 (Feb 15) | — | — | Pilot ends Feb 16; **go/no-go Feb 19** |

## 10. Decisions
**Closed:**
1. Beachhead: clinics (ICP in §1.1).
2. Calendar: VoiGent's own engine + staff app write path. Google Calendar sync is Could-have.
3. Onboarding: concierge for the pilot.
4. Staff app: server-rendered Go.
5. Jobs: Postgres.
6. Hosting: AWS Mumbai.

**Decided by evidence on a fixed date:**
1. Speech vendor (wk 2, bake-off criteria in §8).
2. Telephony provider (wk 2, §7.2).
3. LLM primary endpoint (wk 1 TTFT test).

**Founder to confirm:**
1. Team and FTE (§6).
2. Pricing (§2.1).
