# Plan review log

## Round 1 — 2026-12-01 — MVP v1

| Reviewer | Verdict | Blocking items |
|---|---|---|
| Chief Architect | CHANGES REQUESTED | 8 |
| Chief Product Owner | CHANGES REQUESTED | 7 |

### Resolution in v2

| Item | Summary | Resolution |
|---|---|---|
| CA-B1 / CPO-B7 | Team size, long-lead procurement, timeline realism | §6 team (4.5 FTE, confirm); §9 three-track plan with KYC, WhatsApp verification and partner recruitment starting wk 1; go-live moved to Jan 18 |
| CA-B2 | Latency per stage, region, measurement | §7.3 per-stage budget, AWS Mumbai, OTel on real PSTN calls, India TTFT test wk 1 |
| CA-B3 | Telephony topology, transfer loop, provider check | §7.2 forwarding model, separate staff-mobile target + loop guard, provider check with exit criterion |
| CA-B4 | Failure handling, vendor fallbacks | §7.4 fallback ladder; Bedrock + secondary speech vendor. **Code:** fallback line + callback event on STT/agent failure |
| CA-B5 / CPO-B4 | Double booking, staff write path | §7.5 Postgres exclusion constraint + idempotency keys; M6 staff app with add/cancel/block; S2 rule |
| CA-B6 | Tenant routing, spoofable stream | §7.1 tenant from dialled number; **code:** signed single-use stream token binding call/caller/dialled number (tested) |
| CA-B7 | Privacy/compliance | `docs/compliance/dpdp.md`; recording claim removed from greetings; **code:** WhatsApp opt-in captured and enforced |
| CA-B8 | Risk owners, weeks, exit criteria | §8 rewritten |
| CPO-B1 | ICP, buyer/user/caller | §1 |
| CPO-B2 | MoSCoW, stories, acceptance criteria | §3 |
| CPO-B3 | Caller journeys and edge cases | §4.1 C1–C14 with eval scripts per language. **Code:** patient vs caller (family booking), edge-case prompt rules |
| CPO-B5 | Baselines, definitions, go/no-go | §5 |
| CPO-B6 | Price and sales motion | §2 |

Non-blocking items adopted: CA-N1 (§7.10), CA-N2 (river), CA-N3 (DTMF), CA-N4 (provider endpointing), CA-N5 (patient-name check),
CA-N6 (Go server-rendered), CA-N7 / CPO-N2 (naming), CPO-N1, N3, N4, N5, N6 (S6), N7 (Won't list).

## Round 2 — 2026-12-01 — MVP v2

| Reviewer | Verdict | Prior blocking | New blocking |
|---|---|---|---|
| Chief Architect | CHANGES REQUESTED | 7 resolved, 1 partial (B2) | CA-B9, CA-B10 |
| Chief Product Owner | CHANGES REQUESTED | 7 resolved | CPO-B8 |

### Resolution in v3

| Item | Summary | Resolution |
|---|---|---|
| CA-B9 | Caller ID on forwarded calls; unanswered transfer must return to agent | §7.2: both added to week-1 provider exit criteria; DTMF caller-number fallback when `From` is withheld or is a clinic number; voicemail + callback fallback for transfers; new risk row in §8 |
| CA-B10 | Latency stages exceed total; no first-sentence stage | §7.3: end-to-end p95 ≤ 1.5 s is the acceptance target, measured directly; stage budgets now sum to 1,500 ms, including a "time to first speakable sentence" span |
| CPO-B8 | Desk bookings get no reminders | M6 AC1 captures patient mobile, language and staff-recorded WhatsApp consent; M4 AC1 allows both consent sources; `dpdp.md` §3 updated; no-show reported for AI-booked vs desk-booked; reminder-coverage metric added |

Non-blocking items adopted:
- **CA:**
  - CA-N1: the stream token is now **single-use in code** (replay test); persisted in Postgres in wk 4; startup checks.
  - CA-N2: the **post-visit message now requires separate marketing consent, in code**.
  - CA-N3: semantic idempotency key.
  - CA-N4: deregistration delay and deploy window.
  - CA-N5: `SET LOCAL` row-level security plus a CI test.
  - CA-N6: block rows covered by the constraint, pre-recorded fallback audio, §7.4 reference fixed.
- **CPO:**
  - CPO-N8: Oct–Nov baseline.
  - CPO-N9: forwarding health line in the digest, Google Business Profile number by default, carrier check before signing.
  - CPO-N10: 1,000 included minutes at ₹4,999 list; founding price ₹3,499 with 3 months' overage waived.
  - CPO-N11: no-show reported but not gating.
  - CPO-N12: day-25 figures labelled partial.

## Round 3 — 2026-12-01 — MVP v3

| Reviewer | Verdict | Notes |
|---|---|---|
| Chief Architect | **APPROVED** | CA-B9 and CA-B10 resolved; all 10 blocking items closed |
| Chief Product Owner | **APPROVED** | CPO-B8 resolved; all 8 blocking items closed; pricing change accepted |

Non-blocking items folded into v3.1:
- **CA-N8:** keyed-in numbers are verified by a WhatsApp reply.
- **CA-N9:** single app task until the replay row is persisted.
- **CA-N10:** scheduler comment fixed.
- **CA-N11:** tool-turn p95 is reported.
- **CPO-N13:** 1,500-minute fair-use cap.
- **CPO-N14:** earlier ₹2,999 quotes are honoured.
- **CPO-N15:** WhatsApp cost is tracked.
- **CPO-N16:** margin wording fixed.
- **CPO-N17:** low reminder coverage is handled with training.

**Plan status: APPROVED.** Items awaiting the founder's confirmation: team (§6), pricing (§2.1).

## D-012 decision review process — 2026-12-01

| Round | Chief Architect | Chief Product Owner |
|---|---|---|
| 1 | CHANGES REQUESTED (3 blocking: routing gaps, urgent-path guardrails, review triggers) | CHANGES REQUESTED (3 blocking: commercial fast path, customer commitments and feature intake, missing commitments in the register) |
| 2 | **APPROVED** | **APPROVED** |

Non-blocking items folded in:
- **CA:**
  - CA-D12-N8: D-003 criterion now matches MVP §7.3.
  - CA-D12-N9: risk acceptances need `[confirm]`.
  - CA-D12-N10: R-001 expiry covers pilot extensions.
  - CA-D12-N11: price floor ₹3,499, with ₹2,999 only for clinics under D-007a, and a CA unit-cost check whenever a discount is combined with a waiver.
  - CA-D12-N12: severity levels defined.
- **CPO:**
  - CPO-D12-N6: discount lasts at most 6 months.
  - CPO-D12-N7: a fast-path deal counts as the founder's confirmation.
  - CPO-D12-N8: prospect requests triaged within 1 working day.
  - CPO-D12-N9: "Told clinic by" date is mandatory.
  - CPO-D12-N10: the measurement window is fixed.

**Status: APPROVED.** Awaiting founder confirmation.

## D-019 local-first plan — 2026-12-01

### Round 1 (v1)
| Reviewer | Verdict | Blocking |
|---|---|---|
| Chief Architect | CHANGES REQUESTED | CA-L-B1 (Gemma 3 can't call tools in Ollama), CA-L-B2 (latency budget not credible), CA-L-B3 (no echo cancellation; 8 kHz), CA-L-B4 (Tamil STT/TTS path undefined) |
| Chief Product Owner | CHANGES REQUESTED | CPO-L-B1 (journey × language matrix), CPO-L-B2 (caller-facing and safety targets), CPO-L-B3 (step-5 decision undefined; no un-park date) |

**Resolution in v2:**
- CA-L-B1 → Qwen3 1.7B/4B with native tools on llama-server (§3.1).
- CA-L-B2 → per-stage budget, plain vs tool targets, ≤ 800-token prompt, prefix slot, fillers (§4, §5.2).
- CA-L-B3 → browser client with echo cancellation at 16 kHz, `SampleRate()` (§3.1, §4).
- CA-L-B4 → IndicConformer, language rule, CER, Tamil TTS shortlist plus step-0 format check (§3.1, §4, §7).
- CPO-L-B1 → §6.1 matrix and §6.2 scenarios.
- CPO-L-B2 → §5.1.
- CPO-L-B3 → §8 options, thresholds, 15 Dec checkpoint and 22 Dec decision.

Non-blocking items adopted: CA-L-N1 to N7 (refactor scope, llama-server, licence register, thread budget, benchmark design, bridge as last resort, 3 weeks) and CPO-L-N1 to N6 (owner page, SQLite, demo script and videos, speaker diversity, privacy wording, latency explanation).

### Round 2 (v2)
| Reviewer | Verdict |
|---|---|
| Chief Architect | **APPROVED** (CA-L-B1 to B4 resolved) |
| Chief Product Owner | **APPROVED** (CPO-L-B1 to B3 resolved) |

All non-blocking items are recorded in `LOCAL_FIRST.md` §11 (v2.1). **D-019 status: approved.**

## D-020 "local open-source is the MVP": consequences review — 2026-12-02
| Round | CA | CPO |
|---|---|---|
| 1 (§12 v2.1) | CHANGES REQUESTED (B5 GPL espeak-ng bundled, B6 licence completeness, B7 no caller channel, B8 reference hardware) | CHANGES REQUESTED (B1 no phone, B2 clinic journeys, B3 offer unclear, B4 hybrid breaks privacy) |
| Founder | D-021 demo MVP + phone milestone in mid-January · D-022 hardware chosen at the 15 Dec checkpoint · D-023 EN + TA | |
| 2 (§12 v2.2) | **APPROVED** | **APPROVED** |

Non-blocking items are recorded in `LOCAL_FIRST.md` §12.7 (v2.3).

## D-024 templated replies — 2026-12-02
| Round | CA | CPO |
|---|---|---|
| 1 | APPROVED with conditions B9 (one structured action per turn, no second LLM round) and B10 (gated fallback) | CHANGES REQUESTED: B1 (no generated Tamil fallback), B2 (named Tamil owners and dates) |
| 2 (§13) | conditions written in | **APPROVED**, on condition the Tamil writer and reviewer are named by 4 Dec |

## D-025 pre-rendered reply audio — 2026-12-02
| Round | CA | CPO |
|---|---|---|
| 1 | APPROVED with conditions B11 (voice consistency, Tamil inflection) and B12 (patient-name path) | CHANGES REQUESTED: B1 (read-back must speak the name in Tamil), B2 (test stitched audio) |
| 2 (§14) | **APPROVED** | **APPROVED** |

Non-blocking items are recorded in `LOCAL_FIRST.md` §14.7.

## D-027 real-time interactive pipeline — 2026-12-02
| Round | CA | CPO |
|---|---|---|
| 1 | CHANGES REQUESTED: B13 (short end of turn could commit on "yes… but"), B14 (speculation must be cancellable and keyed to dialogue state) | CHANGES REQUESTED: B1 (early answers while the agent speaks), B2 (0.35 s cuts off names and hesitations) |
| 2 (§15.1) | **APPROVED** | **APPROVED** |

## D-030 — Tamil tone and wording ownership (2026-12-03)
**Reviewer:** Chief Product Owner (persona, `docs/review/personas.md`). **Verdict: APPROVED with conditions.**

- **Customer fit (criteria 1, 3):** neutral, polite spoken Tamil suits the ICP's mixed callers (elderly patients,
  parents booking for children, working adults), and it is the register they already hear from hospitals and banks.
  Made-up slang risks sounding mocking, which is worse than slightly formal. Keeping English loanwords
  (அப்பாயின்ட்மென்ட், டாக்டர்) matches how callers actually speak (founder recordings, D-029). Correct choice.
- **Acquisition (criterion 7):** clinic owners judge the demo on how the receptionist *sounds*. Letting the founder
  or the clinic edit wording without a developer directly serves the demo and onboarding (journey 4: clinic setup).
- **Behaviour changes:** the short re-ask, "yes, 9 is free", naming the doctor and treating a time question as
  availability all fix real failures from the founder's test. They are in scope and need no new journey.
- **Non-blocking risks:**
  - Some written forms ("செய்யட்டுமா", "அழைப்பார்கள்", "உறுதி செய்கிறேன்") may sound bookish when spoken.
    The native writer decides.
  - The editor has no history. Commit `config/templates/ta.yaml` after each accepted edit.
- **Conditions (acceptance criteria):**
  1. D-024 §13.4 is unchanged: the founder names the native writer and reviewer by 4 Dec. Both sign off every line
     before the 22 Dec demo.
  2. The founder runs 5 Tamil journeys (book, reschedule, cancel, FAQ, emergency) after the native edit. No line may
     be marked "unnatural".
  3. The demo uses a demo-grade Tamil voice. MMS stays internal-only (licence). The wording edit doesn't change that.
