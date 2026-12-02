# Evals (offline, Python)

Python lives here only — never in the real-time call path.

Planned:
1. **Speech bake-off (week 1):** WER/CER per language (en-IN, ta-IN, hi-IN, code-mixed) on
   real 8 kHz phone recordings, plus TTS naturalness ratings and latency per provider.
2. **Booking task success:** scripted caller conversations run against `voigent chat`;
   pass = correct appointment in the engine, read-back performed, no invented slots.
3. **Latency:** first-text and first-audio p50/p95 from call logs.
