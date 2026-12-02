# ADR 0001 — Go modular monolith, server-side voice, pluggable speech

**Status:** Accepted (MVP) · **Date:** 2026-12-01

## Context
VoiGent's first product is a phone-based front-office agent for clinics in Tamil Nadu
(English, Tamil, Hindi). Callers dial a business number, so audio arrives at a server.
Open light speech models are weak on 8 kHz, code-mixed Tamil. See `docs/MVP.md`.

## Decision
1. **Go modular monolith** (`cmd/voigent`, `internal/*`). Package boundaries are future service boundaries.
2. **Server-side voice pipeline.** The on-device Rust core is deferred to Phase 3 (on-prem/edge/offline).
3. **Speech behind `speech.STT` / `speech.TTS`.** The provider is chosen per deployment after the week-2 bake-off decision (collection starts week 1).
4. **Deterministic booking engine** is the source of truth. The LLM only calls tools; mutating tools
   require `caller_confirmed=true` and are scoped to the caller's phone number.
5. **Claude Haiku 5.5 at effort `low`** for phone latency, configurable per tenant.
6. Interfaces with in-memory implementations now; Postgres implementations in week 4.

## Consequences
- One deployable, simple ops, fast iteration.
- Python is kept out of the real-time path (offline evals only).
- Splitting out services later (speech, agent, booking) requires gRPC contracts; we'll add them then.
