# HRIS WM API Contract Baseline

## Attendance implementation note (December 2026)

The attendance endpoints are implemented under `/v1/attendance` and documented with exact paths and permissions in [08-v44-gap-and-attendance-plan.md](08-v44-gap-and-attendance-plan.md). `PUT /shifts` and `POST /shifts/import` create Draft schedules; `POST /periods/{id}/publish` locks and exposes them. `POST /clock` accepts a body `requestKey` for idempotency, QR value and GPS coordinates. Corrections have append-only events and reviewer decisions with a `version` guard. `GET /report` returns rows and summary for published shifts; the frontend exports those rows to CSV. These paths use the application's current `{status,message,data,error}` envelope, superseding the generic proposal below for this module.

## Purpose and status
Initial contract proposal for HR001–HR029, not a claim all paths or payloads are final. Confirm paths, fields and errors before implementing a module. Backend (Go) owns validation, authorization and transitions.

## Conventions
- Versioned base path `/v1` (proposal); JSON UTF-8; uploads multipart or private two-phase upload (decision pending).
- Opaque string IDs. For self-service writes, derive owner from session; ignore/reject owner IDs in body.
- Timestamp RFC3339 UTC; display timezone open.
- Collection pagination proposal: `page` (1-based), bounded `pageSize`, `q`, explicit filters/sort. Max page size and supported sort keys per endpoint TBD.
- Success envelope proposal: `{ "data": ..., "meta": null }`; collection `meta` contains page/pageSize/total.
- Error proposal: `{ "data": null, "error": { "code": "VALIDATION_ERROR", "message": "...", "fields": { "field": ["..."] }, "requestId": "..." } }`.
- Proposed status mapping: 400 validation; 401 absent/expired/revoked auth; 403 forbidden; 404 missing (or consistent 404 for private anti-enumeration); 409 duplicate/stale state; 413 oversized; 415 unsupported media; 429 rate limit; 500 safe generic error. Confirm consistent 403/404 policy.
- Side-effecting writes accept `Idempotency-Key` scoped by actor+operation. Same key/same payload returns original result; different payload conflicts. Header is proposal to satisfy duplicate prevention.
- Secure session/cookie and CSRF/CORS design is open. Never place credentials/tokens in URL/localStorage.
- Private attachments require authorized backend route on every download. No permanent public URL.

## Endpoint inventory

### Authentication (HR001)
| Method/path | Purpose |
|---|---|
| `GET /health` | Health endpoint proposal |
| `POST /auth/login` | Email/password; generic error; Active account only |
| `GET /auth/session` | Current safe identity, role keys, effective permission keys; refresh policy open |
| `POST /auth/logout` | Revoke current session; reuse rejected |

Login body proposal: `{ "email": "...", "password": "..." }`. Never return credential/hash. Session lifetime/rotation and whether login returns user body or sets cookie open.

### Shell and notifications (HR002/HR006)
| Method/path | Purpose |
|---|---|
| `GET /me` | Own profile/effective access |
| `GET /home` | Quick actions and WeGrow summary |
| `GET /my-requests` | Own unified cross-module request list |
| `GET /notifications` | Own list and unread count |
| `PATCH /notifications/{id}` | Mark own notification read |
| `POST /notifications/read-all` | Proposed convenience action; confirm need |

### Administration (HR007–HR011)
Proposed REST paths:
- Branches: `GET/POST /admin/branches`, `GET/PATCH /admin/branches/{id}`, `POST /admin/branches/{id}/activate`, `POST /admin/branches/{id}/deactivate`.
- Users: `GET/POST /admin/users`, `GET/PATCH /admin/users/{id}`, activate/deactivate actions.
- Roles: `GET/POST /admin/roles`, `GET/PATCH /admin/roles/{id}`, `PUT /admin/users/{id}/roles`.
- Permissions: `GET /admin/permissions`, `PUT /admin/roles/{id}/permissions`.
- Audit: `GET /admin/audit-events` with filters/search/page.

Reject direct requests that delete protected defaults, assign Superadmin, remove Employee baseline, or edit/deactivate system Superadmin. Whether to split action permissions/path verbs awaits RBAC decision.

### General Affairs (HR003–HR005)
- `GET /ga/requests?kind=goods|damage&status=&month=&branchId=&urgency=&q=`
- `POST /ga/requests` with discriminated `kind` goods/damage.
- `GET /ga/requests/{id}` (owner/reviewer).
- `PATCH /ga/requests/{id}` (owner only during allowed revision).
- `POST /ga/requests/{id}/resubmit` (same number, idempotent).
- `POST /ga/requests/{id}/actions` with `{ "action": "start_review|approve|reject|request_revision", "note": "...", "expectedVersion": 3 }`.
- `GET /ga/requests/{id}/history`.
- Upload/content endpoints to be selected with storage design; every download guarded.

Goods fields from ticket: item name, integer quantity >0, urgency, optional brand preference/reason/reference URL. Damage fields: damage type, urgency, detail, <=3 JPG/PNG/WEBP images, each <=5 MiB. Required fields/options need confirmation. Client cannot set actor, owner, created date, status or number.

### Other modules (route proposals only)
- Manpower: `/manpower/requests` list/create/detail/update/resubmit and `/actions` for review/progress/hold/continue/close; field/action contract pending HR012 detail decisions.
- Loan: `/loans` list/create/detail/update/resubmit and review `/actions`; limits/document rules pending.
- IDP: `/idp/requests` list/create/detail/patch/submit/actions; backend recomputes total.
- Legal: `/legal/requests` list/create/detail, owner info response, reviewer actions, private result upload/download.
- Referral: `/referrals` own create/list/detail; HR queue/detail/status action; separate incentive read/update.
- WeGrow: `/wegrow/activities` list/create/rule version; `/wegrow/submissions` list/create/detail/actions; `/wegrow/leaderboard?period=` and own summary.

Do not finalize paths/payloads before field list, permission matrix and state graph are accepted.

## Validation and security
- Server revalidates every field; return stable error code plus field errors.
- Derive owner, actor, date, request number, state, totals and Seeds server-side.
- Require active branch for new records; preserve historical label/reference on deactivation.
- Back uniqueness with database constraints and translate to stable conflict response.
- Validate permission and state in same transaction; `expectedVersion`/conditional update prevents stale reviewer writes.
- Apply scope filters before pagination/counts.
- Reauthorize every detail, attachment and notification destination; known IDs must not bypass access checks.
- Enforce file count, per-file/aggregate size, extension and detected content type. Define upload cleanup/atomicity before module release.
- Redact password, tokens, PII, private keys and document contents from logs.

## Mutation response example
```json
{
  "data": {
    "id": "opaque-id",
    "requestNumber": "format-pending",
    "status": "NeedRevision",
    "version": 4,
    "updatedAt": "2026-12-02T00:00:00Z"
  },
  "error": null
}
```

## Standard Postman cases for each endpoint
1. Valid write/read persists and returns contract shape.
2. Missing/malformed required field gives field-level error and no write.
3. Missing/expired/revoked session returns 401.
4. Wrong permission returns agreed forbidden/anti-enumeration response.
5. Owner A cannot read/update/download owner B's object through direct ID.
6. Invalid transition/stale version returns conflict and no side effects.
7. Duplicate retry creates one record/event/notification/credit; changed payload with same key conflicts.
8. Numeric/date/file exact boundaries and just-outside cases.
9. Inactive account/branch/session rules enforced.
10. Changes survive refresh, relogin and independent API/DB read.

## Decisions before first endpoint
- Confirm envelopes/status codes, pagination max, path style, ID and request-number format.
- Confirm FE/API same-origin or cross-origin, cookie, CSRF, CORS and session semantics.
- Approve permission keys and 403/404 private-data policy.
- Choose multipart vs presigned private-storage commit/finalize upload flow.
- Define idempotency retention and optimistic-version representation.
- Confirm timestamp/timezone and file error handling.

## User decisions and prototype-derived refinements

For now, admin mutations for branches, users, roles and permission grants are Superadmin-only. A request from a non-Superadmin must be denied. Permission updates may apply after session/permission refresh; immediate logout is not required.

Reviewer queue: P0 first, then P1, then P2; oldest `submitted_at` first within the same urgency. GA actions require GA Reviewer permission. HR modules require HR Reviewer permission. Prototype and user specifically assign HR Reviewer to Manpower review/progress/Hold/Continue/Close. Loan and referral incentive status changes are HR Reviewer-entered and manual; no automatic payment/payroll action.

### Prototype field contracts
Manpower (HR012, V44): three-step submission fields include Hiring Manager selected through directory user search (name and email), Division, Position, active Branch master, positive headcount, job type (Full-time/Part-time/Freelance/Intern), urgency P0/P1/P2, Additional/Replacement, required qualification, optional additional qualification and responsibility. The signed-in submitter remains the request owner and may select the Hiring Manager. Draft is supported. Branch is selected from active Branch Management master per user decision. Division values/source still need confirmation.

Referral CV (HR023, V44): candidate full name, position/role, contact, optional relationship, required CV in PDF/DOC/DOCX <=5 MB, submission date assigned at submit, and disclosure note. Validate file contents and enforce private owner/reviewer access on backend. Prototype IndexedDB/local demo must not be carried into production.

### Suggested Manpower routes
- `POST /manpower/requests` create draft or submit (explicit command/state); `PATCH /manpower/requests/{id}` owner edits draft/Need Revision.
- `POST /manpower/requests/{id}/submit` submit/resubmit same ID.
- `POST /manpower/requests/{id}/approval-actions` start_review/approve/reject/request_revision.
- `POST /manpower/requests/{id}/recruitment-actions` advance/hold/continue/close; close requires reason; validate current independent recruitment status and stage.
- `GET /manpower/requests?status=&stage=&urgency=&year=&month=&q=` with reviewer ordering by urgency P0 → P1 → P2, then oldest `submitted_at` first within urgency.

### Suggested referral routes
- `POST /referrals` with multipart or staged attachment, candidate fields and required CV; date/status/owner server-derived.
- `GET /referrals` returns own list for Employee, authorized reviewer queue for HR.
- `GET /referrals/{id}` owner or reviewer only; file via guarded content route.
- `POST /referrals/{id}/status` HR Reviewer only with valid transition and note if required.
- `PATCH /referrals/{id}/incentive` HR Reviewer only; manual state update and audit/history. Exact allowed states/policy remain open.

### Session baseline aligned to landing CMS BE
Proposal: JWT access 15 minutes, refresh 7 days, refresh rotation with replay rejection, server-side session reference/revocation, one active session per account. Inactive account loses access. This matches landing CMS defaults and is a reasonable baseline, subject to final sign-off. Permission edits apply after refresh/session permissions are refreshed. FE/API route integration may use the landing CMS's same-origin BFF concept if desired; exact cookie/header storage and CSRF design must be finalized before auth implementation.

Use a separate HRIS PostgreSQL database and versioned migrations, following the landing CMS pattern; do not reuse the landing CMS DB/schema. Follow its versioned `/v1` API, strict server validation, generic auth failures, paginated lists, explicit migration/seed/bootstrap, and private object-storage access pattern. IDs/request-number approach and exact upload protocol remain to settle.

## Session and database alignment with landing CMS

User asked to follow the landing CMS concept. Baseline proposal: dedicated HRIS PostgreSQL database/schema; Go migrations applied explicitly and bootstrap/seed commands separate from server startup; `/v1` versioned API; 15-minute access JWT and 7-day refresh JWT; rotating refresh token with replay rejected; DB-backed session reference enabling revocation; one active session per account; inactive users denied. Permission changes become effective after refresh/session permission reload. Keep exact FE token storage, cookie/header, CSRF and origin policy open until auth implementation design review.

## Confirmed authorization and queue

- Superadmin only: branch/user/role/permission administration for now.
- GA Reviewer: GA workflow review. HR Reviewer: HR workflow and Manpower recruitment actions. Exact grants bind to reviewer accounts/roles explicitly.
- Manpower submitter: derive request owner from the signed-in session. Hiring Manager is selected from directory user search; validate that the selected user is active and store its ID, name and email. Do not require the selected Hiring Manager to equal the submitter.
- Queue: by time for now. Proposed oldest `submitted_at` first (FIFO); confirm whether P0/P1/P2 urgency may override FIFO.
- Reject is final in GA/Manpower/Loan/IDP ticket flows; only Request Revision creates Need Revision and supports same-ID resubmission back to review. Reopen of rejected records is not specified; treat as unavailable.
- Loan and referral incentive status changes are manual HR Reviewer actions; no automatic payment/payroll.

## Prototype-specific contract notes

Manpower V44 three-step fields and state axes are documented in `03-workflows-status-transitions.md`. Manpower has approval status (`Draft`, `Submitted`, `Under Review`, `Need Revision`, `Approved`, `Rejected`) separately from recruitment status (`Open`, `Hold`, `Closed`) and stage (`Sourcing`, `HR Interview`, `User Interview`, `Offering`, `Hired`). Close requires a reason. Hold/continue do not change approval status. Employee is read-only for recruitment progress.

Referral V44 requires candidate name, position/role, contact, optional relationship, CV PDF/DOC/DOCX <=5 MB, server-assigned submission date and disclosure notice. File is private and owner/reviewer-authorized. Prototype local IndexedDB is not production storage.



## Confirmed implementation conventions
Follow landing CMS response/error envelope, strict JSON validation, pagination and request-number pattern after verifying exact code. Use a dedicated HRIS PostgreSQL database with explicit migrations/bootstrap; never share CMS data. Browser auth follows landing CMS; session TTL baseline 15m access / 7d refresh, rotation, replay rejection, DB revocation, one active session/account. Inspect browser token transport and CSRF boundary during Module 01. Audit read permission is Superadmin only for now.
