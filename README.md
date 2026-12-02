# VoiGent

AI front-office voice agent: answers phone calls 24/7 and books, reschedules, cancels and
follows up on appointments in **English and Tamil** (Hindi later), fully offline on open-source models.

- Product & architecture review: [`docs/MVP.md`](docs/MVP.md)
- Key decisions: [`docs/adr/`](docs/adr/)

## Quick start (offline, local-first MVP)

```bash
make models          # download open-source models (~6 GB), checksums recorded
make llm             # terminal 1: local LLM (llama.cpp, Qwen3-1.7B)
make local-chat      # terminal 2: type to the receptionist (offline)
make local-voice     # or: talk to it in Chrome at http://127.0.0.1:8090 (dev build)
make test            # unit tests (no models needed)
```

llama.cpp is built from source in `third_party/llama.cpp` (see `docs/bench/step0.md`).
The plan is in `docs/LOCAL_FIRST.md`; the decisions are in `docs/decisions/README.md`.

## Layout

```
cmd/voigent/            CLI: chat (text mode), serve (telephony webhooks)
internal/booking/       deterministic scheduling engine (source of truth)
internal/agent/         Claude brain, tools, prompts
internal/customer/      caller memory (by phone number)
internal/followup/      confirmations, reminders, post-visit follow-ups
internal/voice/         call orchestration: STT -> agent -> TTS, barge-in
internal/speech/        STT/TTS provider interfaces
internal/telephony/     telephony adapters (Twilio Media Streams)
internal/audio/         µ-law codec, VAD
internal/i18n/          languages
config/                 tenant configuration
ml/evals/               offline evals (Python)
```

## Status

| Area | State |
|---|---|
| Booking engine, caller memory, follow-up planning | Implemented, tested (in-memory stores) |
| Agent (Claude + tools, streaming, read-back gate) | Implemented; text mode via `make chat` |
| Twilio media-stream adapter, µ-law, barge-in orchestration | Implemented, not yet tested on a live call |
| Speech providers | Interface only; provider is chosen after the week-1 bake-off |
| Postgres, WhatsApp sender, call transfer, dashboard, OpenTelemetry | Planned (see `docs/MVP.md`) |
