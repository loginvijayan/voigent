# Privacy & compliance note (pilot) — DPDP Act 2023

**Roles:** each clinic is the *Data Fiduciary* for its patients. VoiGent acts as the clinic's *Data
Processor* under a data processing agreement signed with the pilot agreement. Sub-processors are listed
below.

This note is a working baseline for the pilot and is not legal advice. Have it reviewed by counsel
before go-live (owner: Founder, week 5).

## 1. Notice at call start (spoken, after greeting)
- **EN:** "I'm the clinic's automated assistant. I'll use your details only to manage your appointment."
- **TA:** "நான் கிளினிக்கின் தானியங்கி உதவியாளர். உங்கள் விவரங்களை உங்கள் appointment-க்காக மட்டுமே பயன்படுத்துவேன்."
- **HI:** "मैं क्लिनिक की automated सहायक हूँ। आपकी जानकारी केवल आपके appointment के लिए इस्तेमाल होगी।"

Audio is **not recorded** in the pilot. If recording is enabled later, the notice must say so and
the caller must be able to decline.

## 2. Data collected and purpose
| Data | Purpose | Retention |
|---|---|---|
| Caller number, caller name, language, patients booked for | Booking, recognising returning callers | While the clinic is a customer + 30 days |
| Appointments | Clinic operations | As instructed by the clinic (default: 3 years) |
| Transcripts and summaries (may include health details) | Quality review, dispute resolution, call log for staff | **90 days**, then deleted |
| WhatsApp consent (yes/no, timestamp, call ID) | Proof of consent | Until withdrawn + 1 year |
| Audit log of booking changes | Integrity, dispute resolution | 1 year |

**Minimisation:** the agent never asks for symptoms, diagnoses or ID numbers. Application logs redact
phone numbers and names.

## 3. Consent for WhatsApp
- **Asking:** consent for reminders is captured in one of two ways. No WhatsApp message is sent without it.
  - On a VoiGent call, before the first confirmation. Stored on the caller profile with the call ID and a timestamp.
  - By clinic staff, when entering a desk booking: they ask the patient verbally, and the box is unticked by default. Stored with the staff member's ID and a timestamp. The clinic, as Data Fiduciary, is responsible for staff asking honestly. Staff training (S1) covers the exact wording in EN/TA/HI.
- **Marketing consent:** consent for marketing messages (review requests) is separate, and is never inferred from reminder consent.
- **Opting out:** replying STOP withdraws consent.
- **Template categories:** confirmations and reminders use **utility** templates. Review requests use **marketing** templates, and are sent only with consent and only within Meta policy.

## 4. Sub-processors (DPAs required before go-live)
| Processor | Data | Location |
|---|---|---|
| AWS (hosting, database) | All | India (ap-south-1) |
| Anthropic (Claude API) / AWS Bedrock (fallback) | Transcript text per turn | Per vendor terms, may process outside India; verify in week 1 |
| Speech vendor (chosen week 2) | Call audio stream, transcripts | Prefer India-hosted |
| Telephony provider (Exotel or Plivo) | Call metadata, audio in transit | India |
| WhatsApp BSP / Meta | Phone number, template parameters | Per vendor terms |
| Grafana Cloud (observability) | Redacted traces and logs, no transcripts | Per vendor terms |

Cross-border transfer is allowed under DPDP unless the destination country is restricted by
notification. Re-check before go-live.

## 5. Rights and deletion
- **Who can ask:** a patient or caller can ask the clinic (or VoiGent support) for access, correction or deletion.
- **How it's done:** deletion removes the profile, consents and transcripts within 7 days. Appointments are kept if the clinic is legally required to keep them, otherwise deleted.
- **Tooling:** the staff app has an owner-only "delete caller data" action, which is logged.

## 6. Security controls
- Webhook signature validation and a single-use signed media-stream token.
- TLS everywhere; database encryption at rest; secrets in AWS Secrets Manager.
- Tenant isolation through `business_id` plus Postgres row-level security.
- Role-based staff app (owner/staff) with passwordless login and session expiry.
- Audit log of every booking change and every data deletion.
- **Breach response:** notify affected clinics within 24 h; support the clinic's notification to the Data Protection Board and to affected individuals as the Act requires.

## 7. Telecom and messaging rules
- **Calls:** inbound only. No outbound promotional calls, so TRAI commercial-communication (DND) rules for calls do not apply in the MVP.
- **SMS:** if used as a WhatsApp fallback, it requires DLT entity and template registration (long lead time: start in week 2).
