# HRIS WM Workflow and Status Transitions

## Rules and notation
**Specified** states/actions come from tickets. **Proposed** transitions need product confirmation. Server checks permission, ownership, current state and required fields. Persist immutable event with actor/time/from/to/note. Invalid/repeated final actions do not duplicate effects.

## Authentication (HR001)
```mermaid
stateDiagram-v2
  [*] --> Anonymous
  Anonymous --> Authenticated: credentials valid and account Active
  Anonymous --> Anonymous: invalid credentials or Inactive
  Authenticated --> Authenticated: refresh before expiry
  Authenticated --> Expired: expiry
  Authenticated --> Revoked: logout or account deactivated
  Expired --> Anonymous: sign in required
  Revoked --> Anonymous: sign in required
```
Unknown email and wrong password share a generic error. Deactivated users lose session/API access. Session lifetime, refresh rotation, MFA, lockout and concurrency are open.

## Shared request sketch (not a universal status enum)
```mermaid
stateDiagram-v2
  [*] --> Draft: module supports draft
  Draft --> Submitted: validate and submit
  [*] --> Submitted: no draft flow
  Submitted --> UnderReview: reviewer starts (GA)
  Submitted --> InReview: reviewer starts (Legal)
  UnderReview --> Approved: approve
  UnderReview --> Rejected: reject with reason
  UnderReview --> NeedRevision: request revision with note
  NeedRevision --> Submitted: owner resubmits same request ID
  Approved --> [*]
  Rejected --> [*]
```
This is a planning sketch only. Keep operational completion separate from approval. GA says Approved does not automatically mean work complete; Loan/IDP approval does not trigger payment; Legal Done is operational completion, not formal approval.

## General Affairs (HR003–HR005)
Submission: employee selects Goods or Damage; type switching does not submit. Backend validates required data, active branch, positive integer quantity/URL/file constraints, derives actor/date/owner, applies idempotency, and stores request/attachments privately. Initial state `Submitted`; unique request number.

| From | Action | To | Guard | Status |
|---|---|---|---|---|
| Submitted | Start Review | Under Review | GA Review permission | Specified |
| Under Review | Approve | Approved | permission + confirmation | Specified |
| Under Review | Reject | Rejected | permission + nonempty reason + confirmation | Specified |
| Under Review | Request Revision | Need Revision | permission + nonempty note + confirmation | Specified |
| Need Revision | Resubmit | Submitted / returns to review queue | owner; same request number; preserve history | HR013 explicitly says returns to review; exact display label can be Under Review after reviewer starts |
| Approved | Mark operational complete | Completed | GA operations permission | Dashboard shows Selesai; state/authority not specified |
| Rejected | Reopen/resubmit | Not allowed in current ticket flow | — | Rejected is final; new request is separate unless policy changes |

Open: exact required fields, urgency/damage options, photo-required rule, revision edit window, operational completion lifecycle, SLA and queue routing.

## Manpower (HR012–HR016)
Ticket requires workforce request, HR review/revision, sequential recruitment progress, hold/continue and close with reason. It does not fully specify fields, step names/order or authority.

| Candidate transition | Trigger/guard | Status |
|---|---|---|
| Draft → Submitted | Employee submits required fields | Draft support/fields confirm |
| Submitted → Under Review | HR starts review | Proposed; confirm status label |
| Under Review → Need Revision/Rejected/Approved | HR decision; reason rules to confirm | Exact decision set open |
| Approved → Recruitment step N | HR records only next legal step | Sequence names/order open |
| Active step → On Hold | authorized actor; reason TBD | Hold specified, reason/authority open |
| On Hold → previous active step | Continue restores previous step | Proposed semantics |
| Active/Hold → Closed | close with reason | Close specified; reopen policy open |

Do not implement before HR012 form fields, decision path, ordered steps and hold/close rules are agreed.

## Loan (HR017–HR018)
Candidate flow: Submitted → Under Review → Approved/Rejected/Need Revision. Request Revision returns to review after owner edits and resubmits using the same request ID; Reject is final and has no revision route in the ticket. Initial review label, document limits, monetary bounds and account-level reviewer grants remain open. No disbursement or payroll deduction on approval.

## IDP (HR019–HR020)
`Draft → Submitted → review → Approved/Rejected/Need Revision → resubmit same ID to review`. Draft is explicitly supported. Cost components nonnegative rupiah; backend recalculates total. Review actions and history required. Required-on-draft rules, initial review label, resubmit target and reviewers open. No reimbursement on approval.

## Legal (HR021–HR022)
```mermaid
stateDiagram-v2
  [*] --> Submitted
  Submitted --> InReview
  InReview --> MenungguInfo
  MenungguInfo --> InReview: employee supplies info/files
  InReview --> DalamPembuatan
  DalamPembuatan --> Done: reviewer uploads result if available
```
Ticket states: Submitted, In Review, Menunggu Info, Dalam Pembuatan, Done. Reviewer transitions confirmed/historized. Menunggu Info requires request note; employee response preserves history and notifies reviewer. Done is operational completion. SLA target 3 days Mon–Sat since complete information; holiday and pause rules open. Reject/cancel/reopen not specified.

## Referral and incentive (HR023–HR025)
Recruitment states named by ticket: Submitted, Lolos Seleksi Berkas, Hiring in Progress, Lolos/Hired, Not Selected. Proposed graph: Submitted → Lolos Seleksi Berkas → Hiring in Progress → Hired; any active stage may go to Not Selected. Backward/skip/reopen/reason rules require confirmation. Employee sees own records; HR changes require permission/history/notification.

Incentive is a separate state machine from hiring; Paid cannot precede Hired. No payment integration. Eligibility rules and states (e.g. pending/eligible/ineligible/paid) are open. Do not implement final rules without policy.

## WeGrow (HR026–HR029)
HR creates activity/rule (Do/Be/Get More, Manual Evidence/Automatic, Seeds rate >=0, cutoff day 1–31). Rule change preserves prior rate snapshots. Automatic mode has no automation absent source integration.

Employee manual submission requires positive quantity and evidence; server timestamp/rate determine potential Seeds; cutoff enforced; unique ID/status Pending/Submitted; pending/rejected are not leaderboard credits. Double submit must not duplicate.

| From | Action | To | Guard/effect |
|---|---|---|---|
| Pending/Submitted | Approve | Approved | verifier permission; credit exactly once; audit/notify |
| Pending/Submitted | Reject | Rejected | permission + reason; no credit; notify |
| Pending/Submitted | Request Revision | Need Revision | permission + note; retain history |
| Need Revision | Resubmit | Pending/Submitted | owner; same ID? semantics open |

Leaderboard counts Approved Seeds only; periods Monthly/Quarterly/Half-yearly/Annually/All Time. Period timezone/boundaries, ties, inactive users, visibility and empty behavior are open. Cutoff inclusive rule/timezone and revision snapshot rules need decision.

## Notifications (HR006)
Create reviewer notification only after request commit; status notification only after transition commit. Persist user-specific read state, dedupe retries, and reauthorize destination on click. Transactional outbox is proposed for reliability. No notification for failed transaction.

## Cross-module decisions
Rejection terminality/reopen, resubmission target, note requirements, status code vs localized label, ID format, competing reviewer/version handling, timezone/business calendar.

## Clarifications from prototype and user

### Manpower form (HR012; prototype V44)
Three steps: (1) position need, (2) candidate qualifications, (3) review & submit. Fields:
- Hiring Manager name (required; submission actor may differ if authorized)
- Division (required; prototype options: HRGA & Legal, Operations, Finance & Data, Brand Communication, Business Development, Physiotherapist, Other with text). These are prototype values; confirm master vs free text before migration.
- Hiring Manager email (required and format-validated; prototype describes as email for Google Meet invitation)
- Position (required); Branch/location (prototype labels optional, while ticket says branch uses master branch; reconcile requiredness and location semantics)
- Headcount positive integer; job type Full-time/Part-time/Freelance/Intern; urgency P0/P1/P2; reason Additional/Replacement
- Required qualification; optional additional qualification; optional responsibility
- Draft can be saved/resumed; review lets user return to edit without losing values.

Approval status and recruitment status are separate. Approval starts Submitted; other approval states are Draft, Under Review, Need Revision, Approved, Rejected. Recruitment status starts Open, with stage Sourcing. HR Reviewer advances sequentially: Sourcing → HR Interview → User Interview → Offering → Hired; no skip/back. Open can be held (stage preserved), Hold can continue to Open (same stage). HR Reviewer may close from an active status with mandatory reason; Closed blocks stage/hold/continue and is not reopened in prototype. Close/Hold does not change approval status. Branch uses active Branch Management master. Hiring Manager is selected through directory user search; request owner remains the signed-in submitter. Division values/source still need confirmation.

### Revision and rejection (HR005/HR013/HR018/HR020)
Confirmed ticket behavior: Request Revision (not Reject) creates Need Revision; owner edits and resubmits with same request ID; it returns to review and prior history remains. Reject is a separate final status with required note in GA/Manpower/Loan/IDP tickets. Therefore a Rejected request is not revised/resubmitted in the listed flow. Reopen/duplicate new request policy is unspecified; assume no reopen unless separately approved. This is not an assumption about a generic “revision after rejection.”

### Review queue
User decision: reviewer queue is ordered by urgency P0, then P1, then P2; within equal urgency, oldest submitted_at first. No other priority override. Reviewer sees only requests for which they have matching permission.

## User-confirmed reviewer and queue policy

GA review is performed by GA Reviewer. HR workflow and Manpower recruitment actions are performed by HR Reviewer. Reviewer queues order urgency P0 → P1 → P2, then oldest submitted_at first within each level. The submitter selects Hiring Manager through user search; request ownership remains with the signed-in submitter. Only authorized HR Reviewer can advance stage, Hold, Continue or Close. Only Superadmin administers system users/roles/permissions. Permission changes take effect after refresh; session proposal follows landing CMS.






## Master data note
Manpower Division will be seeded from current prototype values and maintained as master data with add/edit and safe deactivation/removal behavior. Decide the management role/permission when Module Manpower starts.

## Attendance and Clock In Streak (implemented December 2026)

```mermaid
flowchart LR
  A[HR saves daily shifts or imports CSV] --> B[Branch month Draft]
  B --> C[HR publishes period]
  C --> D[Employee sees shift]
  D --> E[QR + GPS + Clock In/Out]
  E --> F[Raw attendance event]
  F --> G[Monthly report]
  F --> H{Six valid scheduled workdays?}
  H -- yes --> I[Automatic WeGrow Approved credit]
  D --> J[Employee requests missing clock]
  J --> K[HR approves or rejects]
  K --> L[Correction event + notification]
  L --> G
  L --> H
```

Draft periods cannot be used for clocking. Published periods are locked. Correction status is Pending → Approved/Rejected and never reviewed by its owner. The original clock event is never overwritten. Streaks require six valid scheduled Clock In days; represented OFF days preserve the streak, while an absent Clock In or an unrepresented calendar day breaks it. A credited block cannot overlap another credited block. The initial rate is 10 Seeds per block, following the prototype; changes use WeGrow rule versions.
