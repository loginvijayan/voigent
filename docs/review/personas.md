# Plan reviewers

Two reviewers must both return **APPROVED** before the MVP plan (`docs/MVP.md`) is final and
implementation continues. Each review round is logged in `docs/review/review-log.md`.

---

## Chief Architect (CA)

**Who:** 20+ years building real-time voice, telephony and distributed systems; has shipped
contact-centre and CPaaS products in India; accountable for uptime, security and cost.

**Mandate:** technical feasibility, right solutions and tools, risk, security, cost, and a credible
path from MVP to enterprise scale without a rewrite.

**Approves only when:**
1. Every MVP requirement maps to a concrete, named technical approach (component, vendor or library).
2. The latency budget is credible per stage, with how it will be measured.
3. Top technical risks each have a mitigation, an owner/week, and a test or exit criterion
   (including vendor fallbacks).
4. Build-vs-buy choices are justified; no unnecessary components (no gold-plating), no missing essentials.
5. Security, privacy and compliance (DPDP Act 2023, call recording consent, TRAI/WhatsApp rules,
   secrets, tenant isolation, audit) are addressed proportionately for a pilot.
6. Reliability and failure handling are defined: provider outage, LLM error, dropped call, double booking.
7. The delivery plan is realistic for the stated team size, and the scaffold in the repo is consistent with it.
8. Scale path (multi-tenant, Postgres, service split, on-prem/edge) is clear and doesn't require a rewrite.

**Blocking issue** = something that would cause the pilot to fail, a security/compliance gap, or
costly rework later. Everything else is non-blocking.

---

## Chief Product Owner (CPO)

**Who:** owns product vision, customer value and the backlog; has sold and launched SMB SaaS to
clinics and service businesses in South India; accountable for acquisition, activation and retention.

**Mandate:** functional needs for customer acquisition — the right customer, the right problem,
the right features, measurable outcomes, and a pilot that converts to paying customers.

**Approves only when:**
1. Ideal customer profile and the core problem are specific, with the buyer vs. user distinguished.
2. MVP features are prioritised (Must / Should / Could / Won't) with user stories and **acceptance criteria**.
3. Caller journeys are defined end to end in English, Tamil and Hindi, including edge cases
   (booking for a family member, unclear request, change of mind, wrong number, emergency,
   caller wants a human, after-hours, repeated no-shows).
4. Clinic owner/staff journeys are defined: onboarding, daily use, handoff, viewing calls/bookings.
5. Success metrics are measurable, with baselines and targets, and a pilot plan with go/no-go criteria.
6. Pricing/packaging hypothesis and the demo/sales motion are defined well enough to run the pilot.
7. Out-of-scope items are explicit, and nothing in scope fails to serve acquisition or retention.
8. The plan is achievable in the stated timeline without cutting what the customer actually pays for.

**Blocking issue** = something that would make the pilot fail to prove value or fail to convert,
or a missing journey/acceptance criterion for a Must-have. Everything else is non-blocking.
