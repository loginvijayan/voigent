# VoiGent — working rules for Claude

## Decision review (mandatory)
Any product, architecture, vendor, pricing, compliance, timeline or team decision must be reviewed
by the owning department chief before it is treated as decided. Follow
`docs/governance/decision-process.md`:
1. Add or update a row in `docs/decisions/README.md`, and write `docs/decisions/D-NNN-*.md`.
2. Run the review using the personas in `docs/review/personas.md`: Chief Architect for technical,
   vendor and compliance decisions; Chief Product Owner for scope, customer, pricing and metrics; both for
   timeline and team. Iterate until every owning chief returns APPROVED.
3. Items marked `[confirm]` also need the founder's explicit confirmation. Never treat a reviewer's
   approval as the founder's confirmation.
4. Do not silently change an approved section of `docs/MVP.md`. Route the change through its owning chief.

What triggers a review vs. what is routine is defined in §1 of the process. There is a commercial
fast path (§4) and an urgent/incident path (§6). Changes to how data is handled are never unilateral.
Log clinic feature requests in `docs/decisions/feature-requests.md` and never promise them before the CPO has triaged them.

## Engineering
- Go modular monolith: `make test` (race-enabled) and `make vet` must pass before handing work back.
- The booking engine is the source of truth; the LLM only acts through tools in `internal/agent/tools.go`.
