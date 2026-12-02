# Step 0: setup, format and licence check (started 2026-12-02)

## Toolchain
| Item | Result |
|---|---|
| Homebrew `llama.cpp` | **No bottle** for macOS 14 Intel. Brew began compiling the whole dependency chain (and upgrading other packages) from source, so it was stopped |
| llama.cpp | Built from source at `third_party/llama.cpp` (commit `89a6a47`, 2026-12-02) with `GGML_NATIVE=ON` (`-march=native`, AVX-512), CPU only, no Metal/OpenMP/curl |
| cmake 4.5.1, ninja 1.13 | Installed in the project venv `.tools/venv` (not system-wide) |
| Models | `scripts/models.sh` downloads them and records SHA-256 checksums in `models/MANIFEST.sha256` |

## Candidate models: availability
| Component | Source | Size | Status |
|---|---|---|---|
| Qwen3-1.7B Q4_K_M | unsloth GGUF | 1.1 GB | URL verified, downloading |
| Qwen3-4B-Instruct-2507 Q4_K_M | unsloth GGUF | 2.5 GB | URL verified, downloading |
| Silero VAD | sherpa-onnx release | 0.6 MB | URL verified, downloading |
| Moonshine base EN int8 | sherpa-onnx release | 251 MB | URL verified, downloading |
| Whisper tiny (language ID) | sherpa-onnx release | 116 MB | URL verified, downloading |
| Kokoro multi-lang v1.0 | sherpa-onnx release | 350 MB | URL verified, downloading |

## Tamil go/no-go: research findings (not yet tested)

| Component | Finding | Risk |
|---|---|---|
| **STT: IndicConformer Tamil** | AI4Bharat's originals are **MIT**. There is **no official sherpa-onnx export**. Several community int8 conversions exist (~186 MB). Their licence statements conflict (MIT vs Apache-2.0) | **Medium.** Benchmark a community export now. For the shipped MVP, **convert the official AI4Bharat checkpoint ourselves**, or verify a repack's provenance |
| **TTS primary: SYSPIN VITS Tamil** | **Not confirmed.** SYSPIN corpora are CC-BY-4.0, but the Tamil voices found in bundles come from **IIT Madras Indic TTS** under a separate "Indic TTS licence". No SYSPIN Tamil model card was found | **High.** Must confirm on the model page; this may not be usable |
| **TTS fallback: Indic Parler-TTS** | **Apache-2.0**, Tamil supported, ~0.9B parameters (F32), **gated** access on Hugging Face (needs AI4Bharat approval). No published CPU speed | **High on this Mac** (Python sidecar, likely slower than real time). Plausible on the reference machine. Measure against the ≤ 1 s first-audio target |

**Implication:** a permissive, fast Tamil voice is not yet secured. This is the step-0 go/no-go (LOCAL_FIRST §12.4).

**Next actions:**
1. Open the SYSPIN Hugging Face organisation and check for a Tamil model and its licence.
2. Read the IIT Madras Indic TTS licence terms.
3. Request access to Indic Parler-TTS (needs the founder's Hugging Face account).
4. Benchmark a Tamil voice from the MMS family *internally only*, as a quality reference point.

Sources:
- [AI4Bharat IndicConformer](https://ai4bharat.iitm.ac.in/areas/model/ASR/IndicConformer/)
- [IndicConformerASR repo](https://github.com/AI4Bharat/IndicConformerASR)
- Community sherpa-onnx exports:
  - [transly-speech-packs](https://github.com/saeedtechshop/transly-speech-packs/releases/tag/indic-v1)
  - [parismitaglobalsolutions](https://huggingface.co/parismitaglobalsolutions/indicconformer-sherpa-onnx/commit/1c8fed3e9e87ff613b4f4b37cc9f5c0f5e1dc2cd)
  - [capsbro](https://huggingface.co/nikh360pro/capsbro-indic-conformer)
- [SYSPIN Telugu (licence example)](https://huggingface.co/SYSPIN/Telugu_Male_TTS)
- [Sambhrama voices (Tamil attributed to IITM Indic TTS)](https://huggingface.co/Raamuhb/sambhrama-voices)
- [Indic Parler-TTS](https://huggingface.co/ai4bharat/indic-parler-tts)

## First measurements on the dev Mac (2026-12-02; downloads were running at the same time, so treat as a lower bound)

### LLM speed (`llama-bench`, 4 threads, AVX-512 + Accelerate BLAS)
| Model | Prefill (pp512) | Generation (tg64) |
|---|---|---|
| Qwen3-1.7B Q4_K_M | 90.1 tok/s | 23.8 tok/s |
| Qwen3-4B-Instruct-2507 Q4_K_M | 36.3 tok/s | 10.6 tok/s |

These match the CA's estimates.

**Implications:**
- **Cold prefill of an 800-token prompt:** ~9 s (1.7B) and ~22 s (4B). The prefix slot restore is **mandatory**.

### Tool-calling smoke test (llama-server `--jinja`, 3 prompts, not yet the 30-scenario benchmark)
| | Qwen3-1.7B | Qwen3-4B |
|---|---|---|
| Valid tool call, correct tool | 3/3 | 3/3 |
| Correct service | 3/3 | 3/3 |
| "Tomorrow" resolved correctly | **1/3** | 2/3 |
| Replies in the caller's language | 3/3 | **2/3** (answered an English request in Tamil) |
| Tamil reply quality | **Poor**: wrong meaning, reads out ISO dates | **Acceptable** in 1 of 2; rambling, ISO date once |
| Time per LLM round (full, non-streamed) | 2–5 s | **4–15 s** |

**Early conclusions (to be confirmed by the step-1 benchmark):**
1. Tool-call *format* is reliable on both models. **Relative dates must be resolved in code**: give the model "tomorrow = 2026-12-03, Thursday" and validate the dates it returns.
2. **Free-form Tamil generation is weak at 1.7B and too slow at 4B on this Mac.** A 4B tool turn is ~20 s, against a target p95 of 9 s.
3. **Candidate design change (needs CA + CPO review before adoption):**
   - The LLM handles **understanding and actions** only: intent, tool calls, slot values.
   - **Spoken replies come from per-language templates**, e.g. "நாளை மாலை {time}-க்கு Dr. {doctor} free-ஆக இருக்கிறார். Book செய்யட்டுமா?", with LLM free text only as a fallback.
   - This makes Tamil output correct, natural, fast (no long generation) and easy to check. It also means dates and times are always spoken naturally.
4. The reference machine (D-022) matters most for the 4B model and for Tamil.

### Speech round trip (`bin/speechsmoke`, sherpa-onnx Go v1.13.8, fully offline)
| Component | Load | Short reply (3.7 s audio) | Long (7.1 s audio) | Accuracy |
|---|---|---|---|---|
| Kokoro TTS (EN), 2 threads | 2.2 s | 3.06 s (RTF 0.83) | 5.55 s (RTF 0.78) | — |
| Kokoro TTS (EN), 4 threads | 2.4 s | **2.09 s** (RTF 0.57) | — | — |
| Moonshine base STT (EN) | 2.1 s | **0.21 s** (RTF 0.06) | 0.40 s | Exact match on both sentences |

**Findings:**
- Moonshine is well within budget.
- **Kokoro's time to first audio (~2 s) is 5× its 400 ms budget** on this CPU.
- Kokoro multi-lang v1.0 covers **EN and ZH only**. Fine for now, since Hindi is deferred (D-023).

**Proposal D-025 (to the CA and CPO): pre-rendered reply audio.** D-024 makes almost every reply a closed set:
- fixed phrases
- times (15-minute steps)
- dates and weekdays
- doctor and service names
- FAQ answers

Render these clips **once at setup**, per language and voice, and concatenate them at runtime (with short crossfades).

**Effects:**
- TTS latency ≈ 0 for templated replies.
- Tamil can use a **slow, high-quality permissive TTS** (Indic Parler-TTS) offline at setup time, not live.
- The live TTS is needed only for open slots such as patient names, or the clips can be avoided ("Shall I book it for you?").

**Risk:** prosody seams at the joins. Mitigation: render whole phrases per slot value where the combinations are small. Measure with MOS.

### Tamil STT: IndicConformer (sherpa-onnx NeMo CTC, int8), `bin/sttbench`, 4 threads, offline
- **Model:** `indicconformer-ta.int8.onnx` (658 MB, **MIT**), from AI4Bharat indic-conformer-600m-multilingual. It was repackaged by Docglasses-AI and copied unchanged by nikh360pro/capsbro-indic-conformer.
- **Test audio:** 5 clips from Google FLEURS `ta_in` validation (**CC-BY-4.0**, 5 speakers, 55.7 s of read speech, 16 kHz).

| Result | Value |
|---|---|
| **CER** | **2.4%** (792 characters; per clip 1.9–2.7%). Target ≤ 20% |
| Speed | **RTF 0.19** (~2 s per 10 s utterance); model load 3.7 s |
| Errors | Sandhi/spacing variants only (e.g. "தயாராகி கொண்டிருந்ததால்" → "தயாராகிக் கொண்டிருந்ததால்") |

**Caveats:**
- This is clean, read, formal Tamil at 16 kHz.
- It is **not yet** tested on conversational, code-mixed clinic speech (Tanglish, names, times). That is the founder's recording set in step 1.
- FLEURS may overlap IndicConformer's training data. Treat the number as an upper bound on quality.

**Licence note:** for the shipped MVP, verify the repack against the official AI4Bharat checkpoint (§12.4).
