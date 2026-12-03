# D-030 — Tamil tone and who owns the wording

**Status:** confirmed by the founder (2026-12-03); CPO review below.
**Owner:** CPO (customer-facing wording). The CA is informed: the template engine and validation are routine engineering.

## Context
In live tests the founder judged the Claude-written Tamil "too funny, slang is not natural". Claude was imitating
colloquial Tamil ("முடிஞ்சதுங்க!", "சூப்பர்"), which sounded made-up. Under D-024 the wording is templated, so
the fix is a tone choice plus putting the wording in native hands.

## Decision (founder, via question 2026-12-03)
1. **Tone:** neutral, polite spoken Tamil, like a good hospital or bank call centre. English loanwords that
   callers use (அப்பாயின்ட்மென்ட், டாக்டர், ஃப்ரீ) stay, written in Tamil script. No slang and no regional colour.
2. **Ownership:** every Tamil reply, plus the words for times, days and lists, lives in `config/templates/ta.yaml`.
   The founder or a native writer edits it on `http://127.0.0.1:8090/templates.html`. That page plays each line
   with example values, rejects lines that drop a required `{placeholder}` or contain Latin letters, and on save
   switches live calls over with no restart, re-rendering the cached voice pieces (D-025).
3. Claude's rewrite in this tone is only the starting point. D-024 §13.4 still applies: a native writer and a second
   native reviewer must approve the wording before any demo.

## Also changed in the same pass
- "Okay" or "thank you" at a time offer gets a short re-ask instead of the full offer again. "Okay" to a single
  offered time takes that time.
- "Is 9 free?" is answered ("ஆமாம், … ஃப்ரீயா இருக்காங்க") before the name is asked. A plain pick of a time is not
  echoed back.
- Offers name the doctor when every offered slot is with one doctor (founder feedback).
- A question about a time ("9 மணிக்கு appointment இருக்குதா?") is treated as availability, not as "my bookings".
- Clinic answers (hours, doctors, services, FAQ) and the greeting are moved to the same register. The greeting's
  disclosure meaning is unchanged (automated assistant; details used only for the appointment).

## CPO review
See `docs/review/review-log.md`, entry D-030.
