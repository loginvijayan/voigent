# Decision register

Process: `docs/governance/decision-process.md`.

**Status** (one value per row):
- `proposed`
- `in review`
- `approved`
- `confirmed` (approved, and confirmed by the founder)
- `pending evidence` (criteria approved; the result is due by the date in Conditions)
- `retro-review` (taken on the fast or urgent path; review due)

**Conditions** lists anything still required: founder `[confirm]`, legal review, evidence due, expiry.

| ID | Decision | Owner | Status | Conditions | Reference |
|---|---|---|---|---|---|
| D-001 | Beachhead: independent clinics with 1–4 doctors, Chennai first | CPO | approved | — | MVP §1.1 |
| D-002 | Go modular monolith; server-side voice; Rust edge core deferred to Phase 3 | CA | approved | — | ADR-0001, MVP §7 |
| D-003 | LLM: Claude Haiku 5.5 at low effort; Claude API primary, Bedrock fallback | CA | approved | Primary endpoint: **evidence due wk 1**. If India TTFT p95 > 600 ms, the fallback becomes primary (MVP §7.3) | MVP §7.1, §7.3 |
| D-004 | Own booking engine plus a staff-app write path; Google Calendar sync is a Could (promoted if ≥ 2 partners need it) | CA + CPO | approved | — | MVP §3, §7.5 |
| D-005 | AWS Mumbai, Fargate, Postgres, river jobs, server-rendered Go staff app | CA | approved | — | MVP §7.1 |
| D-006 | Concierge onboarding for the pilot | CPO | approved | — | MVP §4.2 S1 |
| D-007 | Pricing: ₹4,999/month including 1,000 min, ₹4/min overage; founding price ₹3,499 for 6 months, with overage waived for 3 months (≤ 1,500 min) | CPO (CA on unit cost) | approved | **[confirm] founder** | MVP §2.1 |
| D-007a | Clinics already quoted ₹2,999 keep that price (external commitment) | CPO | approved | **[confirm] founder** | MVP §2.1, CPO-N14 |
| D-008 | Team of 4.5 FTE: founder, eng lead, backend, full-stack/devops, 0.5 speech/ML | CA + CPO | approved | **[confirm] founder** | MVP §6 |
| D-009 | Speech vendor | CA | pending evidence | Due wk 2: Tamil CER ≤ 15%, slot-filling ≥ 90%, TTS MOS ≥ 3.8; fallback per MVP §8 | MVP §8 |
| D-010 | Telephony provider: Exotel, Plivo, or SIP trunk | CA | pending evidence | Due wk 2: the 6 exit criteria in MVP §7.2 | MVP §7.2 |
| D-011 | Privacy baseline: no audio recording, 90-day transcript retention, separate marketing consent | CA | approved | **Legal counsel review wk 5** (before go-live) | `docs/compliance/dpdp.md` |
| D-012 | This decision review process | CA + CPO | approved | **[confirm] founder** | `docs/governance/decision-process.md` |
| D-013 | WhatsApp BSP: choice of vendor and contract terms | CA (CPO consulted) | proposed | Verification starts wk 1; contract terms **[confirm] founder** | MVP §7.1 |
| D-014 | MVP scope: MoSCoW priorities and acceptance criteria | CPO | approved | — | MVP §3 |
| D-015 | Pilot targets and go/no-go criteria (19 Feb 2027) | CPO | approved | — | MVP §5 |
| D-016 | Sales motion: 5 design partners signed by 3 Jan, accountable owner is the founder | CPO | approved | — | MVP §2.2 |
| D-017 | Standard pilot agreement: 30-day free pilot, the clinic's obligations, conversion at the founding price | CPO | approved | **[confirm] founder**; legal review with D-011 | MVP §2.1 |
| R-001 | Risk acceptance: RDS Multi-AZ off during the pilot (daily snapshots + PITR) | CA | approved | Owner: Eng Lead; **expires at the later of go/no-go (19 Feb 2027) and the end of the last pilot**; **[confirm] founder** | MVP §7.1 |
| R-002 | Risk acceptance: single app task until the stream-token replay row is in Postgres | CA | approved | Owner: Eng Lead; **expires wk 4**; **[confirm] founder** | MVP §7.6 |
| D-018 | **Park** the cloud/commercial pilot plan (MVP v3.1); its pending vendor, pricing and pilot decisions are suspended | Founder | confirmed | Founder instruction 2026-12-01. D-003, D-007–D-011, D-013, D-016, D-017, R-001 and R-002 are suspended until it is un-parked | `docs/MVP.md` |
| D-019 | Local-first, open-source voice agent prototype on the 16 GB Intel Mac | CA + CPO | approved | Stack picks are confirmed by the step-1 benchmark (CA); checkpoint 15 Dec, decision by 22 Dec | `docs/LOCAL_FIRST.md` |
| D-020 | **The VoiGent MVP is local and open-source**: an offline voice receptionist built only on open-source models and tools, positioned on privacy and on-prem. The cloud plan stays parked as an option | Founder (CA + CPO review the consequences) | confirmed | Founder instruction 2026-12-02. Plan changes in `LOCAL_FIRST.md` §12 are in review | `docs/LOCAL_FIRST.md` §12 |
| D-021 | Demo MVP by 22 Dec via browser/kiosk; on-prem phone-line milestone mid-Jan 2027 (planned separately) | Founder | confirmed | Phone milestone needs its own CA + CPO review | `LOCAL_FIRST.md` §12.1 |
| D-022 | Reference clinic hardware chosen at the 15 Dec checkpoint (Mac mini M4 or Ryzen mini PC, ≤ ₹60k), then measured | Founder | confirmed | Purchase **[confirm] founder** at the checkpoint | `LOCAL_FIRST.md` §12.1 |
| D-023 | Launch languages English + Tamil; Hindi is a Should; Tamil is fixed, never sent to the cloud | Founder | confirmed | **Explicitly confirmed by the founder on 2026-12-02** | `LOCAL_FIRST.md` §12.1 |
| D-024 | **Templated spoken replies**: the LLM makes one structured action per turn; code renders EN/TA templates; fallback is gated (no generated Tamil); relative dates are resolved in code | CA + CPO | approved | **Condition: the founder names the Tamil writer and reviewer by 4 Dec** (§13.4) | `docs/bench/step0.md` |
| D-025 | **Pre-rendered reply audio**: render the templated phrases and finite slot values (times, dates, doctors, services, FAQs) at setup and stitch them at runtime; live TTS only for open slots. Lets Tamil use a slow high-quality permissive TTS offline | CA + CPO | approved | Evidence: Kokoro first audio ~2 s vs a 400 ms budget (`docs/bench/step0.md`) | `docs/bench/step0.md` |
| D-026 | **Reorder:** build the English end-to-end loop (steps 2–3) now, before the step-1 benchmarks, which wait on the founder's recordings | Founder (CA + CPO informed, retro-review) | confirmed | Founder instruction 2026-12-02. Benchmarks run when recordings arrive; 15 Dec checkpoint unchanged | `LOCAL_FIRST.md` §7 / §12.7 |
| D-027 | **Real-time interactive pipeline**: streaming STT, adaptive end of turn, speculative NLU (never speculative commits), instant clip audio, backchannel vs barge-in, cancelling stale turns, acknowledgements | CA + CPO | approved | Founder requested 2026-12-02; approved in round 2 (§15.1–15.2) | `LOCAL_FIRST.md` §15 |
| D-028 | **Front-desk persona** (founder test feedback): speak as the clinic's own receptionist ("we", "our doctor"), never as an intermediary. Answer availability, hours, fees, doctors and services from clinic data. Take a message only on an explicit request; *offer* a callback after two misunderstandings. End the call on "no thanks", "nothing else", "bye" (EN/TA) | Founder (CPO retro-review) | confirmed | Founder instruction 2026-12-02. Tamil wording is still a draft pending native review (D-024 §13.4) | `internal/dialog`, `internal/nlg` |
| D-029 | **Tamil listener: parakeet-tamil-kili** replaces IndicConformer (Tanglish output; 10/11 vs 7/11 founder requests understood; 46.6% vs 62.5% WER; 3.5× faster) | CA | proposed | Open: Sarvam comparison (**[confirm] founder**: API key and sending test audio), legal review of CC BY-SA 4.0 weights, Go-native runner | `docs/bench/tamil-asr-2026-12-03.md` |
| D-030 | **Tamil tone and wording ownership**: neutral, polite spoken Tamil (call-centre register, English loanwords in Tamil script); no attempted slang. All Tamil wording lives in `config/templates/ta.yaml`, edited and auditioned on `/templates.html`; edits are validated (placeholders, Tamil script only) and go live without a restart | Founder (CPO review) | confirmed | Founder chose tone and editor 2026-12-03 after "slang is not natural". Native review per D-024 §13.4 still required before any demo | `docs/decisions/D-030-tamil-tone.md` |
