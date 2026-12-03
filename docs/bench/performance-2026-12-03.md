# VoiGent performance: latest metrics (2026-12-03)

**Machine:** dev Mac (Intel i7-1068NG7, 4 cores, AVX-512, 16 GB RAM, no GPU).
**Mode:** fully offline, with no cloud calls.
**Sources:**
- Live founder calls on 2–3 Dec (53 logged turns)
- The earlier bench notes (`step0.md`, `e2e-en-2026-12-02.md`, `tamil-2026-12-02.md`, `tamil-asr-2026-12-03.md`)
- Measurements taken on 3 Dec

Visual version: the "VoiGent performance" artifact (private; share from its page).

## 1. Response time (end of caller speech → first sound from the agent)

| Group | Turns | Median | p90 | Max | ≤ 1.5 s target |
|---|---|---|---|---|---|
| English, rule path | 6 | 0.90 s | 1.00 s | 1.10 s | 6/6 |
| English, model path | 4 | 1.10 s | 1.14 s | 1.14 s | 4/4 |
| Tamil, rule path | 12 | 1.13 s | 1.43 s | 1.51 s | 11/12 |
| Tamil, model path | 31 | 1.32 s | 1.64 s | 2.57 s | 24/31 |
| **All** | **53** | **English 1.05 s, Tamil 1.26 s** | | | **45/53** |

**Where the time goes (median of each stage):**

| Group | Wait for end of turn | Transcribe | Understand, decide, start playing |
|---|---|---|---|
| English, rule | 0.80 | 0.08 | 0.08 |
| English, model | 0.80 | 0.14 | 0.17 |
| Tamil, rule | 0.80 | 0.52 | 0.08 |
| Tamil, model | 0.80 | 0.36 | 0.10 |

**Notes:**
- The end-of-turn wait is deliberate (D-027 R2): 0.35 s after a slot pick, 0.8 s normally, 1.0 s after a hesitation.
- On model turns the first sound was usually an acknowledgement (35 of 35 model turns). The time to the full answer is **not logged yet**.
- The two slowest turns (2.5 s, Tamil) were the first turns after a restart.
- **Before D-027,** English took 2.5–3 s to the first sound. After R1–R7: quick rule turns took 0.48 s, normal rule turns 0.87–0.96 s, and model turns ~1.1 s.

**Session counters (all live sessions):**
- Speculative understanding started on 32 turns and was reused on 8.
- 6 barge-ins.
- 2 backchannels ignored correctly.
- 0 grace aborts.

## 2. Accuracy

| Test | System | Result | Sample |
|---|---|---|---|
| Clinic requests understood (day, time, intent, FAQ) | kili + `ParseTA` | **10 / 11** | Founder Tanglish recordings, laptop mic (`asrscore -slots`) |
| Same | IndicConformer + `ParseTA` | 7 / 11 | Same |
| WER / CER, script-agnostic | kili | **46.6% / 29.2%** | 19 founder clips (s00 run-on excluded), natural phrasing |
| Same | IndicConformer | 62.5% / 47.8% | Same |
| WER / CER, script-agnostic | kili / IndicConformer | 63.1% / 38.8% vs 63.1% / 38.6% | Sarvam ta-IN contextual set, 40 phone clips (local only, no licence) |
| CER, clean read Tamil | IndicConformer | 2.4% | FLEURS `ta_in`, 5 clips (upper bound) |
| English STT | Moonshine base | Exact on smoke tests; "Meena"→"Mina" caught by the read-back | Smoke test + 4 live journeys |
| Wrong booking or cancellation | Read-back + code-detected yes | **0** | All live and scripted tests |
| Emergency before the LLM | Keyword check, typo-tolerant | All test cases pass, including the negative "பல் வலிக்குது" | EN + TA unit tests |
| Real-time overlap scenarios | D-027 R5/R6 | 7 / 7, 0 data races | `rttest`, synthetic caller at real time |

## 3. Component speed

| Component | Measure | Result |
|---|---|---|
| Qwen3-1.7B Q4_K_M (llama.cpp, 4 threads) | Prefill / generation | 90.1 / 23.8 tok/s. One JSON action per turn; warm < 1 s, cold 5 s |
| Qwen3-4B Q4_K_M | Per tool turn | 4–15 s (rejected on this Mac) |
| Moonshine base EN | RTF | 0.06 (3.7 s of audio in 0.21 s) |
| parakeet-tamil-kili (onnxruntime int8) | RTF | 0.06 (148.3 s of audio in 8.38 s; 17.7× real time) |
| IndicConformer TA (sherpa-onnx int8) | RTF | 0.19–0.20 |
| Kokoro EN (live) | RTF / first audio | 0.57 / ~2 s, hence the clip cache (D-025) |
| Clip cache | Playback start | ~0 s; 475 EN pieces. TA re-render after a wording change: 95 pieces in 270 s (MMS) |

## 4. Footprint (measured with `ps` RSS while running)

| Process | Memory | Disk |
|---|---|---|
| `voigent-dev local-voice` (Go core, VAD, EN STT/TTS, clip cache) | 544 MB | 23.0 MB binary |
| `llama-server`, Qwen3-1.7B | 1,089 MB | 1.0 GB |
| Tamil TTS helper (MMS, internal only) | 1,478 MB | Python env |
| kili helper | 310 MB | 1.0 GB |
| **Total** | **≈ 3.4 GB** | ≈ 3 GB of models in use |

**Code and tests:**
- **Release binary:** `bin/voigent` is 21.7 MB with no sherpa-onnx/espeak-ng links.
- **Code size:** 7,751 lines of Go plus 1,584 lines of tests.
- **Tests:** 65 test functions. `make test` (race detector on) and `make vet` pass.

## 5. Limits of these numbers
- **Small samples:** 53 turns and 11 understanding checks, mostly one speaker. The code changed between 2 and 3 Dec.
- **One machine and one call at a time.** Concurrency is not measured.
- **Browser audio at 16 kHz.** Phone audio (8 kHz, noisy) is where Tamil accuracy drops.

## 6. Next measurements
1. The 30 scripted scenarios × EN/TA with 5+ Tamil speakers (LOCAL_FIRST §6.2).
2. Log the time to the full answer as well as the time to the first sound.
3. 2, 4 and 8 concurrent calls on the reference hardware (choice due 15 Dec).
4. Phone-line audio through a SIP or GSM gateway.
5. Sarvam on the same clips (**[confirm] founder**: API key and sending test audio).
6. A listening-quality score (MOS) for the Tamil voice once Indic Parler-TTS is available.
