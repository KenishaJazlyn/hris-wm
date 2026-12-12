# HRIS WM Data Model and Dictionary

## Purpose and source
This logical ERD and dictionary translate the supplied People Space CMS Developer Tickets (HR001–HR029) into staged database design. **Specified** means stated by ticket; **Proposal** is structural and needs review before migration; **Open** means do not infer production behavior.

Initial scope: PostgreSQL separate from landing CMS databases. Add module tables only when accepted. Use ordered migrations tested against a disposable database.

## Logical ERD
```mermaid
erDiagram
  BRANCHES ||--o{ USERS : assigned_to
  USERS ||--o{ USER_ROLES : receives
  ROLES ||--o{ USER_ROLES : assigned
  ROLES ||--o{ ROLE_PERMISSIONS : grants
  PERMISSIONS ||--o{ ROLE_PERMISSIONS : includes
  USERS ||--o{ SESSIONS : authenticates
  USERS ||--o{ AUDIT_EVENTS : acts
  USERS ||--o{ REQUESTS : owns
  REQUESTS ||--o{ REQUEST_EVENTS : changes
  USERS ||--o{ REQUEST_EVENTS : performs
  REQUESTS ||--o{ ATTACHMENTS : contains
  USERS ||--o{ ATTACHMENTS : uploads
  USERS ||--o{ NOTIFICATIONS : receives
  REQUESTS ||--o{ NOTIFICATIONS : relates_to
  REQUESTS ||--o| GA_REQUEST_DETAILS : typed_as
  REQUESTS ||--o| MANPOWER_REQUEST_DETAILS : typed_as
  REQUESTS ||--o| LOAN_REQUEST_DETAILS : typed_as
  REQUESTS ||--o| IDP_REQUEST_DETAILS : typed_as
  REQUESTS ||--o| LEGAL_REQUEST_DETAILS : typed_as
  USERS ||--o{ REFERRALS : submits
  REFERRALS ||--o{ REFERRAL_EVENTS : changes
  REFERRALS ||--o| REFERRAL_INCENTIVES : tracks
  WEGROW_ACTIVITIES ||--o{ WEGROW_RULE_VERSIONS : versioned
  WEGROW_ACTIVITIES ||--o{ WEGROW_SUBMISSIONS : claimed
  USERS ||--o{ WEGROW_SUBMISSIONS : submits
  WEGROW_SUBMISSIONS ||--o{ WEGROW_EVENTS : verified
```
This is a **proposal**. Decide before first request migration whether typed tables reference a shared request index or use independent IDs plus a unified read model. Do not use generic EAV for typed fields.

## Foundation dictionary
| Entity | Proposed fields and constraints | Source and open points |
|---|---|---|
| `branches` | UUID/KSUID PK; unique required code; required name; Active/Inactive; timestamps | HR007. Inactive unavailable for new selection; preserve historical reference. Code case/normalization open. |
| `users` | ID; normalized unique corporate email; full name; department; optional position; branch FK; Active/Inactive; system-managed flag; timestamps | HR008. Superadmin is provisioned outside CMS and read-only. Position vs department master/free-text, identity source and credentials open. |
| `roles` | ID; immutable key; name; description; system-default/protected/assignable flags | HR001/009. Exactly five defaults seeded; cannot delete. Superadmin not assignable via CMS. Built-in editability open. |
| `permissions` | ID; stable unique key; description/domain/action | HR010. Catalogue and grants open; keys should map to API actions. |
| `role_permissions` | role/permission unique pair; grant actor/time | HR001 union semantics. Explicit deny/override not specified; allow-only union proposed. |
| `user_roles` | user/role unique pair; assigned_by/at | HR001/008/009. Employee baseline invariant for every non-Superadmin; enforced server-side and transactionally. |
| `sessions` | opaque handle hash; user; created/last-seen/expires/revoked | HR001/008. Expiry/logout/deactivation behavior required. Duration, refresh, concurrent sessions open. Never persist reusable raw credential. |
| `audit_events` | ID; actor; action; target type/id; timestamp; redacted change summary; correlation ID | HR007–HR011. Retention and exact read scope open; exclude secrets and file contents. |
| `requests` | ID; unique human request number; kind; owner; current state; timestamps; submitted time; idempotency key scoped by actor/op | Proposal for HR002 cross-module list. Number format, branch snapshot, shared index vs union read model open. |
| `request_events` | request; actor; action; previous/next status; note; timestamp; safe metadata | Review and status history required throughout. Append-only and transactionally written. |
| `attachments` | ID; linked record; private storage key; original filename; detected MIME; size/checksum; uploader; category; time | Per-module ticket limits. Backend checks every access. Provider, scan, retention, deletion open. No permanent public URL. |
| `notifications` | recipient; dedupe/event key; reference; safe content; read_at; created_at | HR006. User-specific and persistent; reauthorize destination. Delivery/outbox and retention open. |

## Module records
| Module | Proposed records and ticket-defined data | Open / validation points |
|---|---|---|
| GA goods | `ga_request_details`: item, positive integer quantity, urgency, brand preference, reason, optional reference URL | Exact required fields and urgency options need agreement. |
| GA damage | `ga_request_details`: damage type, urgency, detail; private attachments up to 3 JPG/PNG/WEBP, each <=5 MiB | Whether photo is mandatory; damage/urgency master values; multi-item semantics open. |
| Manpower | typed requisition; ordered recruitment progress events; hold/continue/close events | Full HR012 field set, sequence, transition rules, authority, hold reason open. |
| Loan | typed application, amount, tenor, purpose, private attachments | Bounds, document rules, policy and exact review states open. Approval does not disburse or deduct payroll. |
| IDP | training/title/date/link; transport/accommodation/training costs; total | Costs nonnegative rupiah; backend recomputes total. No cap invented. Draft required-field rules open. |
| Legal | subject/type/summary/urgency; private attachments; info exchanges and result documents | Formats PDF/DOC/DOCX/XLS/XLSX; <=5 files, <=10 MiB each, <=25 MiB total. SLA 3 days Mon–Sat from complete info; holidays/pause open. |
| Referral | owner/referrer; candidate name, position, contact, relationship; submitted time; status; CV and history; separate incentive record/history | CV PDF/DOC/DOCX <=5 MiB. Duplicate candidate policy, transition graph, incentive policy/states open. No payment integration. |
| WeGrow activity | activity ID/name/category/unit/description/mode; immutable rule versions with Seeds rate/cutoff/evidence requirements | Category Do/Be/Get More; Manual/Automatic; rate >=0; cutoff day 1–31. Automatic is not automated without integration. |
| WeGrow submission | owner/activity/rule version; positive quantity; evidence; server time; rate and potential Seeds snapshot; status; verification events and one-time credit | Backend calculates; cutoff enforced; duplicate approval cannot credit twice. Period boundary/timezone/ties and revision snapshot open. |

## Invariants
- Enforce uniqueness in DB for email, branch code, role/permission key, request number and idempotency scope.
- Derive owner, actor, timestamps, request number, status, totals and Seeds server-side.
- Keep current status projection plus immutable history.
- Transactionally write transition, history, notification/outbox and one-time Seeds credit where consistency matters.
- Deactivate referenced records; do not delete historical identity. Retention/purge rules open.
- Store time instants in UTC; display timezone needs confirmation.
- Use version/conditional update to prevent competing reviewer actions.

## Decisions before migrations
1. UUID vs KSUID and request-number format.
2. Shared request index vs independent module IDs/unified read model.
3. Department/position/work-location data sources and branch nullability.
4. Email/code case-normalization policy.
5. Exact role/permission seed and built-in edit policy.
6. Session/refresh/revocation model.
7. Private file provider, sniffing/scanning and retention.
8. Timezone for display and period cutoffs.
9. Missing module fields/enumerations before each module migration.

## Confirmed business rules and prototype reference

From user follow-up: Superadmin only may manage users, roles and permission for now. Permission updates may apply after session/permission refresh. Manpower uses directory user search to select Hiring Manager; request owner remains the signed-in submitter. HR Reviewer handles review and recruitment-progress actions. Loan and referral incentive updates are manual HR Reviewer actions, not automated payment/payroll. Keep Legal SLA and WeGrow period/cutoff/timezone/tie rules open.

Session baseline proposed from the landing CMS backend: 15-minute access token, 7-day refresh token, rotation/replay rejection, DB-backed revocation reference, one active session per account; inactive accounts lose access. User asked to follow that concept and use best-practice duration. Treat exact duration as a proposal for sign-off.

The V44 prototype clarifies Manpower form and referral CV inputs. It remains a frontend/demo artifact: localStorage/IndexedDB and sample identities are not production persistence or authorization requirements.

## Follow-up aligned defaults

Only Superadmin administers branches/users/roles/permissions for now. HR Reviewer and GA Reviewer are workflow actors; user-role grants should be explicit rather than inferred from names. Session baseline: 15-minute access JWT, 7-day refresh JWT, rotating refresh with replay rejection, database-backed revocation and one active session per account, following the landing CMS BE concept. These durations are proposed best-practice defaults pending sign-off. Keep HRIS database separate from landing CMS database; use versioned migrations and explicit bootstrap/seed.


## Division master data
User decision: Division is a maintained master, seeded initially from prototype values (HRGA & Legal, Operations, Finance & Data, Brand Communication, Business Development, Physiotherapist, Other); it should support add/edit/delete in administration. Because historical requests refer to a division, implement deletion as inactive/archive when referenced; hard-delete only unused values. Exact managing role/permission is deferred until Manpower module acceptance.

## Attendance physical model (implemented December 2026)

The attendance implementation uses separate tables, not the generic `requests` index. `attendance_shifts` has one row per employee and work date. `attendance_shift_periods` controls Draft/Published by branch and month; clock and employee views require Published. `attendance_events` preserves raw IN/OUT with a unique employee/date/type and idempotency key. `attendance_corrections` stores the current decision, while `attendance_correction_events` preserves the request and decision history. `attendance_wegrow_streaks` links disjoint six-workday blocks to credited WeGrow submissions.

```mermaid
erDiagram
  BRANCHES ||--o| ATTENDANCE_LOCATIONS : configures
  BRANCHES ||--o{ ATTENDANCE_SHIFT_PERIODS : publishes
  ATTENDANCE_SHIFT_PERIODS ||--o{ ATTENDANCE_SHIFTS : covers_by_branch_month
  USERS ||--o{ ATTENDANCE_SHIFTS : scheduled
  USERS ||--o{ ATTENDANCE_EVENTS : clocks
  USERS ||--o{ ATTENDANCE_CORRECTIONS : requests
  ATTENDANCE_CORRECTIONS ||--o{ ATTENDANCE_CORRECTION_EVENTS : records
  USERS ||--o{ ATTENDANCE_WEGROW_STREAKS : earns
  WEGROW_SUBMISSIONS ||--o| ATTENDANCE_WEGROW_STREAKS : credited_from
```

The period-to-shift relationship is enforced in API transactions by `branch_id` and calendar month, rather than a foreign key. Coordinates are used for geofence validation; raw employee coordinates are not stored. `attendance_events` stores distance and GPS accuracy. The QR token is fixed per branch and rotated when HR changes that branch's location configuration.
