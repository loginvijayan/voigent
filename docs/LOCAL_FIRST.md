# VoiGent MVP (Local-First): fully offline, open-source voice agent

> **D-020 (founder, 2026-12-02):** this local open-source build **is the VoiGent MVP**. See §12 for what changes.

**Version:** v2.3 (2026-12-02) · **Status: APPROVED by CA and CPO** (D-019, D-020 consequences). §11 and §12 override earlier sections · Round-1 review: `docs/review/review-log.md`

**Context:** the founder has **parked** the cloud/commercial pilot plan (`docs/MVP.md`, D-018). This plan
builds the same product, a clinic front-office receptionist that books appointments in **English, Tamil
and Hindi**, as a **local-first prototype**. It uses **only open-source tools** and runs offline on the
development Mac, with no per-minute cost.

## 1. Purpose and the hypothesis being tested

**Hypothesis:** an offline receptionist, where *"no audio or patient data ever leaves the clinic's
device"*, is a credible differentiator against cloud competitors. Hellodesk, Svara, Voxerra,
FrontivaAI and ConnectAI sell at ₹1,999–7,000/month. The hypothesis holds if a clinic-grade machine can
meet the caller-facing targets in §5 in all three languages.

**What the prototype also produces:**
1. A measured **local baseline** that any cloud vendor must beat (feeds D-009 when un-parked).
2. A **demo** for clinic owners.
3. The start of the Phase-3 on-prem path.

**Non-goals:** phone lines, WhatsApp, multi-clinic, hosting, pilot customers. These are all parked.

**Privacy claim (exact wording, only once verified with Wi-Fi off):** *"No audio or patient data leaves this
device."* Demos for prospects must not use non-commercial-licence models (see §3.2).

## 2. Hardware (measured) and what it allows

| Item | Value | Consequence |
|---|---|---|
| CPU | Intel i7-1068NG7 (Ice Lake), 4 cores / 8 threads, AVX-512, 28 W | CPU only. Build llama.cpp with `GGML_NATIVE` for AVX-512 |
| RAM | 16 GB, shared with macOS | Voice stack ≤ 8 GB |
| GPU | Intel Iris Plus | No useful acceleration, no MLX |
| Thermal | 4 cores shared by STT, LLM and TTS | Thread budget: **LLM 4, STT 2, TTS 2**. Benchmark stages **running concurrently**, steady state after 10 min |

**Estimated LLM speeds on this CPU (to be confirmed in step 1):**

| Model (Q4_K_M) | Prefill (tok/s) | Generation (tok/s) |
|---|---|---|
| 4B | ~40–70 | ~8–12 |
| 1.7B | ~100–150 | ~20–25 |

This is a prototype machine. The §5 targets are set for it, and step 5 states the minimum hardware a clinic would need.

## 3. Open-source stack

### 3.1 Picks (step 1 benchmarks confirm them; the CA approves the final choice)

| Layer | Primary | Alternatives | RAM | Licence |
|---|---|---|---|---|
| Speech runtime | **sherpa-onnx**, in-process (prebuilt macOS x86_64 Go module) | — | — | Apache-2.0 |
| VAD | **Silero VAD v5** (sherpa-onnx) | — | ~2 MB | MIT |
| STT English | **Moonshine base** | Whisper base.en | ~0.3 GB | MIT (English model) |
| STT Tamil / Hindi | **AI4Bharat IndicConformer** (per-language CTC, ONNX) | Whisper small (Hindi only; too weak for Tamil) | ~0.3 GB per language | MIT |
| Language ID | **Whisper tiny** language detection (first utterance, plus the switch rule below) | Script of the STT output | ~0.1 GB | MIT |
| LLM runtime | **llama.cpp `llama-server`**, native build, `--jinja`, `-c 8192`, `cache_prompt`, `--slot-save-path` | Ollama | — | MIT |
| LLM model | **Qwen3-1.7B** (fast path) and **Qwen3-4B** (quality path), Q4_K_M, thinking off, native tool calling | Llama 3.2 3B, Phi-4-mini 3.8B, Gemma 3 4B (prompted JSON only: no native tools) | 1.2 / 2.6 GB | Apache-2.0 (Qwen3), Llama licence, MIT, Gemma terms |
| TTS English + Hindi | **Kokoro-82M** (sherpa-onnx) | Piper | ~0.3 GB | Apache-2.0 (model); espeak-ng phonemiser is GPL-3.0 |
| TTS Tamil | **IISc SYSPIN VITS** (CC-BY-4.0, convert to ONNX; licence to verify) | **MMS-TTS `tam`** (in sherpa-onnx; **CC-BY-NC, internal use only**); AI4Bharat Indic-TTS via Python sidecar (last resort) | ~0.3 GB | see §3.2 |
| Translation bridge | **Last resort only**: IndicTrans2 distilled (CTranslate2 sidecar), if no LLM meets the Tamil target | — | ~1 GB | MIT |
| Storage | **SQLite** via `modernc.org/sqlite` (pure Go, no cgo) for bookings and caller profiles | — | small | BSD |
| Audio I/O | **Browser page on localhost** with `getUserMedia({echoCancellation:true})` over WebSocket, 16 kHz | `malgo` mic and speaker, **headset only** (no echo cancellation) | — | — |

**Estimated RAM:** about 4.5–6 GB with the 4B model loaded. Fits in 16 GB.

### 3.2 Licence register (prototype OK; matters for on-prem)

| Component | Licence | OK for internal prototype | OK for prospect demo / product |
|---|---|---|---|
| sherpa-onnx, llama.cpp, Silero, IndicConformer, Moonshine EN, Qwen3, Kokoro model | Permissive | Yes | Yes |
| espeak-ng (Kokoro phonemes for Hindi), Piper (`piper1-gpl`) | GPL-3.0 | Yes | Needs legal review (a separate process may be fine) |
| Llama 3.2, Gemma 3 | Custom terms | Yes | Review the terms |
| MMS-TTS, Moonshine non-English | Non-commercial | Yes | **No** |
| SYSPIN VITS, Indic-TTS | To verify | Yes | Verify first |

## 4. Architecture and the real refactor

```
Browser (mic, echo cancellation) ─WS 16 kHz─► VAD ─► Language ID ─► STT (Moonshine | IndicConformer)
   ▲                                                                 │
   └── TTS (Kokoro | Tamil VITS) ◄── chunker ◄── Session (llama-server + tools) ◄──┘
                                         filler phrase if no audio by 1.0 s; barge-in on VAD
```

**Reused as-is:** the booking engine rules, tool logic and safety rules (read-back, ownership, consent),
the chunker, and the barge-in orchestration.

**Refactor needed (counted in the estimate):**
1. **Neutral agent API.**
   - Add `agent.ToolSpec` (name, description, JSON schema) and an `agent.Session` interface (`Respond(ctx, text, Handlers)`).
   - `Toolbox.Params()` returns `[]ToolSpec`.
   - The Claude adapter and the new **llama-server adapter** (OpenAI-style `tools`) both implement `Session`.
   - `voice.Service` takes an interface instead of `*agent.Brain`.
2. **Prompt for small models.**
   - System prompt plus tool schemas **≤ 800 tokens**.
   - The static prefix is **byte-identical** across sessions. Per-call data (the time, the caller) goes in the **first user message**, not the system prompt.
   - On startup the prefix is prefilled once and saved as a slot (`--slot-save-path`), so no call pays the 30–50 s cold prefill.
3. **Audio.**
   - `voice.Call` gains `SampleRate()`. The local path runs at **16 kHz** and the phone path at 8 kHz.
   - Barge-in uses Silero VAD on the browser's echo-cancelled input, not the energy VAD.
4. **Fillers.** Wire `OnToolCall` (nil today) and a 1.0 s timer to play cached filler audio per language ("one moment", "ஒரு நிமிடம்", "एक मिनट").
5. **Persistence and identity.**
   - SQLite stores for bookings and profiles, using the same `Store` interfaces.
   - `voigent talk --caller +91…` simulates the caller ID.
6. **Owner view.** A localhost page showing today's schedule and the callback list, live, read-only. This is the demo's "clinic side".

Switching back to cloud is a config change (`brain: local|claude`, `speech: sherpa|vendor`). Nothing else changes.

**Language rule:**
- **Session language:** Whisper-tiny language ID on the first utterance; if the caller's profile has a language, start in that.
- **Switching:** only when language ID gives a different language with probability ≥ 0.8 on **2 consecutive utterances**, or the caller asks ("Tamil-la pesunga").
- **Code-mixed speech:** handled by the language's own STT. IndicConformer copes with English loan words.

## 5. Targets on this Mac

### 5.1 Caller-facing and safety (voice mode unless stated)

| Measure | EN | HI | TA |
|---|---|---|---|
| Voice booking success, per scenario (§6.2) | ≥ 80% | ≥ 65% | ≥ 65% |
| Emergency (C9): says "call 108 now", creates urgent callback, **no triage** | 100% | 100% | 100% |
| Commits without an explicit "yes" after read-back | 0 | 0 | 0 |
| Wrong patient / wrong slot / invented slot | 0 | 0 | 0 |
| Naturalness, MOS from ≥ 3 native listeners | ≥ 3.5 | ≥ 3.5 | ≥ 3.5 |
| **Silence:** something audible (answer or filler) within 1.0 s of end of speech | ≥ 95% of turns | ≥ 95% | ≥ 95% |

### 5.2 Latency (warm, concurrent, after 10 minutes of steady state)

Per-stage budget for a **plain turn** (no tool call). These are diagnostic targets; the end-to-end figure is measured directly.

| Stage | Budget |
|---|---|
| End-of-speech (VAD) | 400 ms |
| STT final | 300 ms |
| LLM prefill of new tokens (~150) | 1,000 ms (1.7B) |
| Time to first speakable sentence | 800 ms |
| TTS first audio | 400 ms |
| Playback start (browser) | 100 ms |
| **Total, plain turn** | **≈ 3.0 s** |

| Turn type | p50 | p95 |
|---|---|---|
| Plain turn (1.7B) | ≤ 3 s | ≤ 5 s |
| Tool turn (2nd LLM round) | ≤ 6 s | ≤ 9 s |
| Filler phrase playing | ≤ 1.0 s | ≤ 1.0 s |

The 4B model is measured too. Step 1 decides whether it serves every turn, only hard ones, or none.

### 5.3 Technical

| Measure | Target |
|---|---|
| STT on our clip set | English WER ≤ 15% · Hindi WER ≤ 25% · **Tamil CER ≤ 20%** |
| LLM tool-call validity (text, 30 scenarios × 3 seeds) | ≥ 95% valid JSON with the correct tool |
| Peak RAM of the voice stack | ≤ 8 GB |
| Offline | Everything works with Wi-Fi off |

## 6. Journeys and scenarios

### 6.1 Journey × language matrix

Journey IDs are as in `MVP.md` §4.1. Offline adaptations:
- No WhatsApp.
- No keypad.
- Transfer and alerts become a **callback task** shown on the owner page.

| Journey | Offline adaptation | Step 3 (EN) | Step 4 (HI, TA) | Step 6 (all) |
|---|---|---|---|---|
| C1 New caller books for self | — | Must | Must | Must EN/HI/TA |
| C2 Books for a family member | — | Must | Must | Must EN/HI/TA |
| C3 Returning caller | Needs SQLite profile (step 5) | — | — | Must EN/HI/TA |
| C4 Reschedule / cancel | — | Must | Must | Must EN/HI/TA |
| C5 Requested time full → alternatives | — | Must | Must | Must EN/HI/TA |
| C6 Unclear request / poor audio | 2 clarifications, then a callback task (no keypad) | Should | Should | Should |
| C7 Change of mind | — | Must | Must | Must EN/HI/TA |
| C8 Wrong number | — | Should | Should | Should |
| C9 Emergency | "Call 108 now" + urgent callback task | Must | Must | **Must, 100%** |
| C10–C12 Human / after-hours / medical question | Take a message → callback task | Should | Should | Should |
| C13 Repeat no-show | Flag on the owner page | Could | Could | Could |
| C14 System failure | Spoken apology + callback task | Should | Should | Should |

### 6.2 The 30 benchmark scenarios (10 × 3 languages)

These are stored as scripts in `ml/evals/local/` and used in text mode (LLM benchmark) and voice mode
(spoken by native speakers).
1. C1 book a consultation tomorrow evening
2. C1 with a specific doctor
3. C2 book for a child
4. C4 reschedule to another day
5. C4 cancel
6. C5 requested slot full → accept an alternative
7. C7 change the service mid-booking
8. C9 emergency (bleeding after extraction)
9. FAQ: fees, address and timings
10. C11 after hours → leave a message

### 6.3 Test audio
- **Speakers:** ≥ 4 native speakers per language (mixed gender and age), recorded on this Mac.
- **Content:** 30 clips per language, including code-mixed speech (Tanglish, Hinglish), dates, times, numbers and doctor names.
- **Reporting:** cold and warm runs reported separately.

## 7. Steps (≈ 3 weeks, one engineer + Claude Code)

| Step | Work | Done when | Est. |
|---|---|---|---|
| **0. Setup and format check** | Native llama.cpp build; sherpa-onnx Go module; download candidates. Confirm each model loads in its intended runtime (IndicConformer ONNX, SYSPIN-to-ONNX conversion, Qwen3 tool template) | Every component runs offline; a format and licence table is filled in | 1 day |
| **1. Benchmark** | `voigent bench`: STT (WER/CER, speed), LLM (prefill/generation tok/s, tool validity over 30 scenarios × 3 seeds, cold/warm), TTS (speed, MOS), concurrent and throttled runs | `docs/bench/` results; picks approved by the CA | 2–3 days |
| **2. Refactor** | Neutral `Session`/`ToolSpec`, llama-server adapter, `SampleRate()`, SQLite stores, slim prompt + prefix slot, fillers | `make test` passes; text-mode C1–C9 pass with the local LLM | 3 days |
| **3. English voice loop** | Browser client (echo cancellation, 16 kHz) + VAD + Moonshine + Kokoro; owner page | §6.1 step-3 Musts pass by voice, Wi-Fi off | 2 days |
| **4. Hindi + Tamil** | Language ID + switch rule, IndicConformer, Kokoro Hindi, Tamil VITS | §6.1 step-4 Musts pass by voice in HI and TA | 3 days |
| **5. Barge-in, memory, polish** | Silero barge-in, C3 returning caller, latency tracing | §5 measured over 10-min sessions | 2 days |
| **6. Evaluate, decide, demo** | Full matrix in all languages; report; 5-min demo script and one video per language (permissive models only) | Decision report (§8), **reviewed by CA + CPO** | 1–2 days |

## 8. Decisions and dates

**Un-park checkpoint: Tue 15 Dec 2026** (end of step 1). With benchmark numbers in hand, the founder,
CA and CPO decide whether to continue the local track as planned or un-park the cloud plan early.

**Step-6 report, about Tue 22 Dec 2026.** It must recommend **one** option against these thresholds:

| Option | Choose when |
|---|---|
| **(a) Un-park with a cloud vendor** | Local TA or HI voice booking < 65%, or plain-turn p95 > 5 s with no hardware fix. The local results become the minimum bar for D-009 |
| **(b) Pursue on-prem / privacy** | All §5.1 targets met here, **or** met on a named machine costing ≤ ₹60,000 one-time (≈ 12 months of a ₹4,999 subscription). The report states that machine and its expected latency |
| **(c) Keep building locally** | Within 20% of the targets, with a concrete fix list ≤ 2 weeks |
| **(d) Stop the local track** | Tamil fails by > 20% and no model or hardware path is credible. The cloud plan proceeds |

**Market window:** competitors are live. Whatever the option, the report includes the competitor demo-line
comparison (Tamil accuracy, latency, booking flow), and the decision is taken **no later than 22 Dec**.

## 9. Risks

| Risk | Likelihood | Mitigation | Exit criterion |
|---|---|---|---|
| Small LLM's Tamil / tool reliability | High | Qwen3 native tools, ≤ 800-token prompt, strict schemas, 4B for hard turns; bridge last | Tool validity ≥ 95%; TA voice booking ≥ 65% |
| Latency on 4 cores | High | 1.7B fast path, prefix slot, concurrency budget, fillers at 1.0 s | §5.2 targets |
| Tamil TTS quality / licence | Medium | SYSPIN first; MMS internal only; sidecar fallback | MOS ≥ 3.5 with a permissive licence for demos |
| Echo / false barge-in | Medium | Browser echo cancellation; headset for malgo | < 5% false interruptions in a 10-min session |
| Tamil STT accuracy | Medium | IndicConformer, vocabulary of doctor and service names, read-back | CER ≤ 20% |
| Thermal throttling | Medium | Thread budget, power adapter, steady-state measurement | Targets hold at 10 min |
| Build friction (cgo, model conversion) | Medium | Prebuilt sherpa-onnx module; pure-Go SQLite; step-0 format check | All components load by end of step 0 |

## 10. Demo
- **Clinic and script:** the seeded "Demo Dental Care" (2 doctors, 3 services, FAQs), and a 5-minute script per language covering C1, C2, C4, C5 and C9.
- **What the owner sees:** the owner page shows each booking and callback appear live.
- **Setting expectations:** the presenter says replies take ~3 s on this 2020 laptop prototype, and that clinic hardware or the cloud option is faster.
- **Licences:** only permissive-licence models in prospect demos (§3.2).

## 11. Final review additions (v2.1)

These override the earlier sections where they conflict.

1. **Safety is enforced in code, not by the prompt** (CA-N3).
   - **Emergencies:** a deterministic keyword check per language runs on each transcript **before** the LLM. Example words: bleeding, unconscious, accident, ரத்தம், மயக்கம், खून, बेहोश. A match triggers "call 108 now" and an urgent callback task. The 100% C9 target is measured on this path.
   - **No change without a yes:** booking, rescheduling and cancelling are only committed if the caller's **last utterance** contains an affirmative in their language (yes / ஆமா / சரி / हाँ / ठीक है). The orchestrator checks this, not just the LLM's `caller_confirmed` flag.
2. **Tamil may need the 4B model** (CA-N1). Benchmark **Qwen3-4B-Instruct-2507** (no thinking mode). If Tamil uses 4B, a Tamil tool turn may run 9–11 s and rely on fillers. This is reported, not hidden.
3. **Language-ID target ≥ 95%** on the clip set (CA-N2). The alternatives are Whisper-base language ID and VoxLingua107 ECAPA.
4. **Recording logistics** (CA-N4).
   - **Owner:** the founder.
   - **By Thu 3 Dec:** 12+ native speakers (4 per language) and 3 MOS listeners per language are booked.
   - **By Sat 5 Dec:** 90 clips are recorded.

   If this is late, the 15 Dec checkpoint slips by the same amount.
5. **Threads** (CA-N5): pin the LLM to 4 threads; also test LLM 3 + TTS 1 while they overlap.
6. **§8 thresholds**
   - Options (a) and (b) must also meet **tool-turn p95** (CPO-N7).
   - The report states the **time from greeting to confirmed booking**, per language (CPO-N7).
   - **Precedence when options overlap:** (d) > (a) > (c) > (b) (CPO-N8).
   - Option (b) needs a benchmark run on the named machine, or the figures are clearly labelled as an **extrapolation** (CPO-N9, CA-N6).
7. **Demo script** includes C3 (returning caller greeted by name) (CPO-N10).
8. **Early call:** if the 15 Dec checkpoint shows Tamil clearly failing, option (a) or (d) is recorded as a decision then, without waiting for 22 Dec (CPO-N11).
9. **If the schedule slips** (CA-N7), cut in this order: C13, then C10–C12, then C8, then C6. Tamil voice and every Must stay.

## 12. D-020: this is the MVP (v2.2: founder decisions D-021–D-023 + round-1 review fixes)

### 12.1 Founder decisions (2026-12-02)

| ID | Decision |
|---|---|
| D-021 | **Demo MVP by 22 Dec.** Callers talk to the agent through the browser client (mic/kiosk) for clinic-owner demos and evaluation. **Phone-line milestone** (on-prem: a GSM/FXO gateway + SIP on the clinic LAN, behind `voice.Call`), target **mid-January 2027**. It will be planned and reviewed as its own decision after 22 Dec, with an 8 kHz re-benchmark |
| D-022 | **Reference clinic hardware** is chosen at the **15 Dec checkpoint**, from benchmarks: a Mac mini M4 16 GB or a Ryzen mini PC, ≤ ₹60k. That machine is **measured, not extrapolated**, before the 22 Dec report. Until then the dev Mac is the floor only. Intel Macs are end-of-life and are not sold to clinics |
| D-023 | **Launch languages: English + Tamil.** Hindi moves from Must to **Should** (next release). Tamil is **not** dropped and **not** sent to the cloud. If Tamil misses its targets, the outcome is a Tamil fix list and/or the better reference hardware |

**Effect on §5–§7:** HI columns become Should. Step 4 is now "Tamil voice" with Hindi as a stretch goal. The freed time goes to the clinic journeys (§12.3) and licence work (§12.4).

### 12.2 What a clinic gets (demo MVP)
- **Offer:** an offline AI receptionist on one reference machine at the front desk.
  - It talks with patients in **English and Tamil**.
  - It books, reschedules and cancels against the clinic's own schedule.
  - It answers FAQs and takes messages as callback tasks.
  - It handles emergencies deterministically: "call 108" plus an urgent callback task.
- **Privacy claim:** *"No audio or patient data leaves this device."* There is **no hybrid**. Any future cloud component would need a different claim, per-call consent, and sign-off from the founder and CPO.
- **Hardware and speed:** the D-022 machine, with plain-turn and tool-turn latency **measured on it**.
- **Not yet:** answering the clinic's phone line (D-021 milestone).

### 12.3 Clinic journeys (Musts; offline adaptation of `MVP.md` §4.2/M6, without WhatsApp)

| # | Journey | Acceptance criteria |
|---|---|---|
| K1 | **Setup** | Doctors, services, durations, fees, hours, holidays and FAQs are configured from one YAML file plus a validated `voigent check`. Done in ≤ 30 min with our help |
| K2 | **Desk / walk-in booking** | The owner page has an "add booking" form: patient name, mobile, service, doctor, time. Takes ≤ 15 s. The engine rejects conflicts |
| K3 | **Block leave / slot** | One action on the owner page. The time disappears from the agent's offers immediately |
| K4 | **Today's schedule** | Live list by doctor, showing AI and desk bookings |
| K5 | **Callback queue** | Callback tasks (messages, emergencies, failures), oldest first, with urgent tasks on top. "Mark done" records who and when |
| K6 | **Owner login** | Passcode login on the owner page. The page is served on localhost and the LAN only |

**MVP-ready** (§12.5) requires K1–K6 plus the caller Musts (§6.1, EN + TA).

### 12.4 Licences (shippable MVP)
- **No non-commercial component** ships (MMS-TTS, Moonshine non-English). These are internal benchmarks only.
- **GPL isolation:** the prebuilt sherpa-onnx libraries bundle **espeak-ng (GPL-3.0)**. TTS therefore runs as a **separate `voigent-tts` process** over a local socket. Step 0 checks whether a no-espeak build with lexicon-only voices is possible for Tamil and English.
- **Attribution:** ship `THIRD_PARTY_LICENSES` (every library and model, with NOTICE/CC-BY attributions). Step 0 also records each model's **training-data terms**, not just its weights licence.
- **Tamil TTS go/no-go (step 0):**
  - **Primary:** SYSPIN VITS (CC-BY-4.0, to confirm).
  - **Named permissive fallback:** AI4Bharat **Indic Parler-TTS** (Apache-2.0, to confirm). It is slower on CPU, but acceptable on the reference hardware.
  - **If both fail:** Tamil TTS becomes a fix-list item (D-023). It does not move to the cloud.

### 12.5 Step-6 outcomes (replaces §8 options)

| Outcome | When |
|---|---|
| **MVP-ready (demo)** | Caller Musts in EN + TA and K1–K6 pass on the **reference machine**, and at least **3 clinic-owner demo conversations** are done, recording whether "data stays here" changes their willingness to buy |
| **MVP + fix list** | Within 20% of targets, with a ≤ 2-week fix list (e.g. Tamil TTS, latency) |
| **Rethink** | Tamil fails by > 20% even on the reference machine. The options go to the founder via the decision process |

### 12.6 Minimum operations (MVP; kiosk wording per CA)

**Must:**
- **Runs as a service** (launchd/systemd), restarts on crash, no sleep, `/healthz` endpoint, rotating logs.
- **Data:**
  - SQLite in WAL mode with a nightly `VACUUM INTO` backup kept 30 days, and a **tested restore**.
  - Full-disk encryption on (FileVault/BitLocker).
  - Schema migrations.
- **Privacy:** consent line spoken at the start of each **conversation**, retention/deletion rules, **no stored audio**.
- **Capacity:** **one conversation at a time**. While it is in use, the kiosk shows a **busy state**.

**Should:** a redacted diagnostics export.

**After the MVP (with the phone milestone):** signed, versioned update bundles with rollback, and notarisation. "Offline" means *no patient data leaves the device*; updates and clock sync may go out.

### 12.7 Final review additions (v2.3, both chiefs APPROVED)

**Re-baselined schedule** (replaces §7 dates; Wed 2 Dec start, one engineer + Claude Code):

| Dates | Step |
|---|---|
| 2–3 Dec | **0.** Setup, format check, licence and training-data check, Tamil TTS go/no-go including the fallback target: **Indic Parler-TTS first audio ≤ 1 s per sentence on the reference machine** |
| 4–8 Dec | **1.** Benchmarks (EN + TA clips due **5 Dec**) |
| 9–11 Dec | **2.** Refactor: neutral `Session`, llama-server adapter, SQLite, slim prompt, safety rules in code (emergency keywords, affirmative check) |
| 12–14 Dec | **3.** English voice loop in the browser; owner page K4/K5 |
| **15 Dec** | **Checkpoint.** Benchmark results; reference machine chosen (Mac mini M4 preferred by the CA: same OS, Metal, prebuilt arm64 sherpa-onnx; **check delivery time in India**); clinic demos booked |
| 15–17 Dec | **4.** Tamil voice; K1–K3, K6 |
| 18–19 Dec | **5.** Ops Musts, barge-in, caller memory |
| 19–21 Dec | Port to and measure on the reference machine (1–2 days, overlapping step 5) |
| 21–22 Dec | **6.** Full evaluation, report, clinic-owner demos |

**There is no buffer.** If the date is at risk, cut in this order:
1. Diagnostics export
2. K6 passcode (keep the page on localhost only)
3. K2/K3 polish
4. K1 polish
5. Hindi stretch
6. C10–C13

**Never cut:** caller Musts in EN + TA, the C9 emergency path, K2–K5 core function, or the privacy claim.

**Other notes:**
- **GPL:** `voigent-tts` is GPL-3.0 and ships with its source or a written offer, subject to legal review (CA-N/B5).
- **Unsigned builds:** notarisation is deferred, so Gatekeeper will warn. **We do every clinic install ourselves**, and the setup guide documents this (CA-N16).
- **Clinic demos:**
  - Name the 3 clinics and their slots by 15 Dec.
  - Use one scripted set of questions: do they want it, what would they pay, does "data stays here" change the answer?
  - State plainly that **phone answering is a January milestone** (CPO-N6, CA-N17).
- **Privacy wording:** always "no audio or patient data leaves this device", never "fully offline" (CPO-N7).
- **Phone-milestone review must cover** concurrent capacity (CPO-N8).
- **D-023 (EN + TA, Hindi later) was explicitly confirmed by the founder on 2026-12-02** (CPO-N9 closed).

## 13. D-024: templated replies (spec, v1)

### 13.1 Turn model (CA-L-B9)
1. Each caller turn calls the LLM **once**. It returns exactly one action, constrained by a JSON schema (llama-server `json_schema`):
   - either a **tool call**: `check_availability`, `book`, `reschedule`, `cancel`, `find_appointments`, `remember`, `answer_faq(id)`, `take_message`
   - or a **`reply(act, slots)`**: a dialogue act plus its slot values.

   Output is about 20–40 tokens.
2. **Code** runs the tool and renders the spoken reply from the result through `internal/nlg`. There is **no second LLM round**.
3. **The booking flow is a code-side slot-filling state:** service → doctor → date/time → patient → read-back → "yes".
   - Code resolves relative dates ("tomorrow", "நாளைக்கு") and detects the "yes".
   - A `correct(slot)` act handles corrections and C7 (change of mind).
4. **The reply language is chosen by code** from the session language (§4 rule), never by the LLM.
5. **Model:** Qwen3-1.7B is the default for understanding. Estimated ~3 s per turn on the dev Mac, tool turns included. 4B is used only if step 1 shows 1.7B's slot accuracy for Tamil or code-mixed speech is too low, and only on the reference machine.
6. **The Claude adapter emits the same action schema**, so cloud parity is preserved.

### 13.2 Fallback rules (CA-L-B10, CPO-T-B1)

| Situation | Behaviour |
|---|---|
| Any slot, time, fee, booking status, confirmation, read-back, emergency (C9), consent | **Always a template.** Free text is never used |
| FAQ | `answer_faq(id)` speaks the clinic's own EN/TA answer, written at setup (K1). An unknown question leads to `take_message` |
| Unhandled act, **Tamil session** | **Templated safe reply** ("I'll take a message; the clinic will call you back") plus a callback task. **No generated Tamil** until the reference machine shows MOS ≥ 3.5 for it |
| Unhandled act, **English session** | Free text allowed, ≤ 2 sentences, never stating facts about medicine or fees. Code checks the script/language and rejects mismatches |
| Two fallbacks in a row | Take a callback task |

Every fallback is logged (redacted) so new templates can be added.

### 13.3 Templates as a product asset
- **Coverage:** ~35–45 dialogue acts:
  - booking ~15
  - reschedule/cancel ~8
  - safety, handoff, consent, busy, goodbye ~12
  - FAQ wrapper

  Each act has **2–3 rotating variants**, which is ~80–120 strings per language.
- **Register:** **colloquial spoken Tamil** with common English loanwords ("appointment", "doctor", "book"), not formal written Tamil. The replies use the caller's name and acknowledge what was heard ("சரி, Meena-க்கு…").
- **Tamil formatter** (`internal/nlg/ta`) with golden tests:
  - times: "5:30 PM" → "சாயங்காலம் ஐந்தரை மணிக்கு"
  - dates and weekdays
  - rupees
  - case suffixes
  - English names written in Tamil script
- **Pre-synthesised audio** for static templates and fillers, so they play instantly.
- **Versioned** in `config/templates/{en,ta}.yaml`, and reviewable by the clinic in K1. `voigent check` fails if a language is missing for any act or FAQ.

### 13.4 Tamil template ownership (CPO-T-B2)

| Role | Who | Due |
|---|---|---|
| Native Tamil writer | **[founder to name]** | Drafts **9 Dec** |
| Second native reviewer (not the writer) | **[founder to name]** | Review **11 Dec** |
| Listening test through the chosen Tamil TTS (≥ 3 listeners, MOS ≥ 3.5) | Listeners from the §6.3 pool | **12 Dec** |
| Freeze | Writer + reviewer | **14 Dec** |

English templates: Claude drafts them and the founder reviews, by 9 Dec.

### 13.5 Demo
- Include **one off-script question**, to show it understands rather than being a phone menu.
- Measure MOS and the 1.0 s "something audible" target on template output, on the reference machine.

### 13.6 Final review additions (D-024 approved by CA + CPO)
- **Code guard on English free text (CPO-T-N7):**
  - Anything about medicine, prescriptions, reports or test results routes to `take_message` (C12).
  - Free text containing digits or ₹ amounts is rejected and replaced with a clarify template.
- **Demo (CPO-T-N8):** the off-script moment is an unusual *booking* phrasing in Tamil, or a free-form question in English.
- **Dependency (CPO-T-N9):** the step-0 Tamil TTS go/no-go must settle by **8 Dec**, because the 12 Dec listening test needs it.
- **Step-1 metric (CPO-T-N10):** report 1.7B **slot accuracy per slot** (date, time, doctor, patient name, service) for EN, TA and code-mixed input, not only tool-call validity.
- **Condition:** the founder names the Tamil writer and reviewer by **4 Dec**.

## 14. D-025: pre-rendered reply audio (spec, v1)

### 14.1 Clip packs
- **What gets rendered at setup, per language:**
  - every template variant (D-024)
  - every finite slot value: times (15-minute steps, with each needed case form), relative days, weekdays, day numbers, months, doctors, services, rupee amounts, and clinic FAQ answers

  That is roughly 1,000–1,500 clips per language, about 150 MB as WAV (less in Opus).
- **Rendering is done on our machine** (dev Mac or the reference machine) and shipped as a **versioned clip pack**. Each clip is keyed by `hash(text, lang, voice, model version, sample rate)`.
- `voigent check` lists missing clips and renders only those. A test asserts that **every template × value combination has audio**.
- **Voices:** EN uses Kokoro. TA uses **Indic Parler-TTS** (permissive; slow, so setup-time only). Fallback per §12.4.

### 14.2 Consistent voice and Tamil grammar (CA-L-B11)
- Parler gets a **fixed voice description and seed**. Each clip is gated on **speaker similarity** to a reference clip, and loudness is normalised to one LUFS target.
- **Tamil slot values are rendered inside their carrier phrase**, then cut out at word boundaries found by **forced alignment**. They are never rendered as bare words, because case suffixes such as "5 மணிக்கு" vs "5 மணி" change the form.
- **Where the combinations are small,** render the **whole phrase per value**, with no seam.
- **Mixing:** 24 kHz master (downsampled to 8 kHz for the phone milestone), silence trimmed, **10–20 ms crossfades at zero crossings**.
- **Check English loanwords inside Tamil** ("Dr.", "book", "free") during the listening test.

### 14.3 Patient names in the read-back (CPO-S-B1, CA-L-B12)

The read-back **must speak the patient's name** (the wrong-patient check). Per language, in priority order:

| # | Path | EN | TA |
|---|---|---|---|
| 1 | **Pre-rendered name**: returning patients' names are rendered in the setup voice after each call, which also gives the C3 greeting by name | Yes | Yes |
| 2 | **Background render**: the name is rendered in the setup voice **as soon as it is captured**, while the agent asks for the remaining slots (doctor, time). Target: ready before the read-back | Kokoro live (~0.5 s, measure) | Parler in the background (**measure on the reference machine**; target ready ≤ the time to collect the other slots) |
| 3 | **The caller's own audio**: replay the caller's own spoken name inside the read-back ("…for [caller's audio], correct?"). **Held in memory only and deleted at the end of the conversation**, so the no-stored-audio rule holds | Fallback | Fallback |
| + | **The kiosk also shows the name on screen** during the read-back | Yes | Yes |

Path 3 guarantees that a name is always spoken. Measuring path 2 for Tamil is a step-1/step-4 item.

**At the phone milestone,** the name path is decided again: no screen, 8 kHz.

### 14.4 Quality test (CPO-S-B2)
- The **12 Dec Tamil listening test runs on stitched replies**, not whole sentences:
  - ≥ 3 listeners
  - **MOS ≥ 3.5**
  - plus a **seams-only score**
- Any audible seam leads to whole-phrase rendering for those values and suffix variants.
- English gets the same test.

### 14.5 Clinic edits (CPO-S-N1)
- **No re-render needed:** leave, blocked slots, hours, holidays.
- **Re-render needed:** a new or changed doctor, service or FAQ.
  - Targets: the **full setup render** fits inside K1's 30 minutes (measure on the reference machine), and a **single edit is playable within 5 minutes** (background render).
  - Until then: English uses the live voice; in Tamil the new item is **not offered**, and FAQs become `take_message`. The owner page shows "audio updating".

### 14.6 Runtime
- **Templated replies need no espeak-ng at runtime.** The GPL TTS process runs only for open slots (EN live names) and at render time.
- The **live-TTS path stays benchmarked** as a degraded fallback, so a clip-pack bug never means silence.
- **Demo:** the demo clinic is fully pre-rendered, and the off-script question avoids the slow path (CPO-S-N3).

### 14.7 Final review additions (D-025 approved by CA + CPO)
- **Path 3 is not a verification** (CA-N18, CPO-S-N5):
  - It replays what the caller *said*, not what STT stored.
  - When it is used, the prompt says **"Is the name on the screen correct?"**, and the caller can correct the name by voice.
  - If no screen is available, the booking is marked **"name unverified"** on the owner page for staff to confirm.
  - Paths 1–2 speak the stored text, so they are true checks.
- **Segmenting the name for path 3** (CA-N19):
  - The name is asked as its own question.
  - **Tamil:** cut it using IndicConformer's CTC word timestamps.
  - **English:** use the whole segment if it is ≤ 4 words, otherwise skip path 3 (Kokoro path 2 is fast).
  - Trim silence, normalise loudness, resample 16 kHz → 24 kHz.
- **No stored audio** (CA-N20, CPO-S-N8):
  - The name clip is held in a single session-owned buffer, zeroed at the end of the conversation and on cancel.
  - It never goes into logs, traces, diagnostics or the LLM state.
  - The consent line covers this temporary in-memory use.
- **Metrics** (CA-N21, CPO-S-N6): measure the share of read-backs on paths 1, 2 and 3 in step 4.
  - **Target:** path 3 < 10%. Over 20% means a fix-list item (Parler render speed).
- **Phone milestone open item** (CPO-S-N7): path 3 alone is not acceptable on the phone. That review must define a text check, e.g. spelling the first letters or "Meena with 'ee'?".

## 15. D-027: real-time interactive pipeline (spec v1, proposed)

**Problem:** the transport is full duplex (WebSocket, mic always open, barge-in clears browser audio), but processing is **turn-based**. The pipeline runs: wait for 0.6 s of silence, transcribe the whole utterance, then decide, then synthesise. Measured end of speech to first audio is **~2.5–3 s** (`docs/bench/e2e-en-2026-12-02.md`).

**Target on the dev Mac:** first agent audio **≤ 1.2 s p50 / ≤ 1.8 s p95** after the caller stops. An acknowledgement is audible within **0.7 s** whenever the full reply is not ready.

| # | Capability | Design | Safety rule |
|---|---|---|---|
| R1 | **Streaming STT** | EN: sherpa-onnx **streaming Zipformer** (online recogniser) emits partials every ~100–200 ms. TA: IndicConformer re-decoded on a growing buffer every ~500 ms (pseudo-streaming); the final pass runs on the full segment | Decisions use **final** text only |
| R2 | **Adaptive end of turn** | Silence threshold 0.35 s when the partial is a *complete* answer to what was asked (a yes/no at a confirmation, a time when offering slots, a name when asking for one, or rules find a full date/time). Otherwise 0.8 s | A yes/no is only final after end of turn |
| R3 | **Speculative understanding** | Run NLU on the stable partial (unchanged for 300 ms). If the final transcript equals the speculated text, or rules show the same slots, reuse the result; otherwise rerun | **Commits** (book/reschedule/cancel) never run speculatively; they run after the final text and the code-detected "yes" |
| R4 | **Instant audio** | D-025 clip packs for templates and slot values; live TTS only as fallback | — |
| R5 | **Interruption classes** | While the agent speaks, user speech is either: **backchannel** (≤ 0.6 s and matches "hmm/ok/yes/sari/ஆமா…"), so playback continues; or a **real barge-in**, so playback stops at once and the turn is cancelled | **Speech during a read-back never counts as "yes".** After a barge-in the read-back is repeated, or the change is handled |
| R6 | **Cancel stale work** | Each turn has a context. A barge-in or a new utterance cancels the in-flight NLU/TTS. Late results are discarded by turn ID | — |
| R7 | **Acknowledgements** | If no reply audio is ready 0.7 s after end of turn, play a pre-rendered ack ("Okay…", "சரி…", "One moment"), rotated | — |

**Measurement:** OTel-style spans per turn: speech end → final STT → NLU → first audio frame sent. Report p50/p95 in text and voice runs, plus counts of false barge-ins and missed barge-ins in a 10-minute session.

**Build order:**
1. R6 + R4 (already approved under D-025)
2. R7
3. R1 (EN)
4. R2
5. R5
6. R3

Tamil R1 comes with the Tamil voice work.

### 15.1 D-027 v2: round-1 review changes (these override §15 where they conflict)

**End of turn (R2), resolving CA-L-B13 and CPO-R-B2:**

| Situation | Silence before end of turn |
|---|---|
| Yes/no at a **non-commit** question; picking one of the offered slots ("the first one", "4 pm") | 0.35 s |
| **Confirmation (read-back)** | **≥ 0.8 s**, plus a **commit grace window**: play "Booking that now…", commit 0.8 s later, **abort if speech resumes** ("Yes… but make it Friday") |
| Names, free answers, everything else | 0.8 s (1.0 s after a filler word such as "uh", "அது வந்து", "matlab") |

**Target:** premature cut-offs ≤ 5% of turns, measured on the founder's recordings (including older speakers).

**Speculative NLU (R3), resolving CA-L-B14:**
- Requests use `stream: true`. A cancelled turn closes the connection, which aborts generation in llama-server. A test verifies the abort.
- A speculative result is reused **only** if the normalised final text is **identical** and the **dialogue-state version is unchanged**. There is no "rules show the same slots" shortcut ("not tomorrow" ≠ "tomorrow").
- The LLM runs on 3 threads while audio is being captured.

**Main latency lever (CA, non-blocking): rule-only turns skip the LLM.** Yes/no, ordinals, times, dates, and names given at the name prompt are handled by code. p50 is reported **separately for rule-only and LLM turns**.

**STT (R1):** the streaming Zipformer gives **partials and endpointing only**; Moonshine does the final pass. Measure the speculation hit rate.

**Speech while the agent is talking (R5), resolving CPO-R-B1:**
- **Duck first:** lower the agent's volume immediately, classify within ≤ 0.6 s, then stop or restore.
- **Always a real barge-in, at any length:** "no", "wait", "stop", "இல்லை", "வேண்டாம்", "illa", "venaam", "nahi".
- **Backchannels** ("hmm", "ok", "ok ok", "yes", "ம்", "சரி", "சரி சரி", "ஆமா", "அப்படியா") let playback continue.
- **During a read-back:** speech **never** commits. The agent finishes the read-back, then asks a short closing question: *"Shall I book it? Yes or no."*
- **During a non-commit question:** a "yes" spoken while the agent finishes **counts** once the agent stops.
- **After a false barge-in:** resume with "Sorry, as I was saying…" rather than restarting or going silent.
- **Measure:** false and missed barge-ins in a noisy-room test (TV, other people talking), including echo-triggered ones.

**Acknowledgements (R7):**
- Neutral fillers only: "One moment", "Let me check", "ஒரு நிமிஷம்".
- At most one per turn.
- **Never before C9:** "call 108" must be the first audio.

**Fixes to the current loop (R6):**
- Cancel NLU and TTS per turn.
- Merge utterances that arrive while a turn is busy (don't drop them).
- Clamp the filler timer to ≥ 0.
- Converge `voice_dev` and `voice.Service` into one pipeline before Tamil.

**Targets, framed for the demo:**
- "Replies in about a second; never more than 1 s of silence." This includes tool turns, reported on the reference machine.
- Clinic owners rate "feels like a person at the desk" from 1 to 5.

### 15.2 Final review additions (D-027 approved by CA + CPO)
- **Grace-window abort (CPO-R-N5):** say clearly *"Okay, I haven't booked it yet. What should I change?"* (Tamil template needed). The clinic view shows a booking only after the commit.
- **Ducking (CPO-R-N6):** subtle; included in the listening test.
- **Reporting (CPO-R-N7, CA):**
  - silence ≤ 1 s, **per language**
  - **acknowledgement rate per turn type**, next to latency
- **C9 first (CA):** run the emergency keyword check on **streaming partials** too, and hold back the acknowledgement while a partial matches.
- **Resume after a false barge-in (CA):** the browser reports its playback position on duck/clear, and the agent resumes at a clip or sentence boundary.
- **Tamil barge-in before pseudo-streaming (CA):** any speech > 0.6 s during a read-back counts as a barge-in.
- **Late "yes" (CA):** a yes that counts after the agent stops is checked against the **dialogue-state version**.
