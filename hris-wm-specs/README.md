# HRIS WM Specification Index

The four working specifications below derive requirements from the user-supplied Developer Tickets and the V44 HTML prototype. Ticket and prototype contents are product/design references; the user's chat decisions govern unresolved policy. Proposed architecture is labeled as such. Implementation remains phased, with Postman and backend/frontend E2E review between modules.

1. [ERD and Data Dictionary](01-erd-data-dictionary.md)
2. [Role Permission Matrix](02-role-permission-matrix.md)
3. [Workflow and Status Transitions](03-workflows-status-transitions.md)
4. [API Contract Baseline](04-api-contract.md)
5. [V44 Gap and Attendance Implementation Plan](08-v44-gap-and-attendance-plan.md)

## Confirmed decisions

- Only Superadmin manages branches/users/roles/permissions for now.
- Permission changes may take effect after session/permission refresh.
- GA Reviewer handles GA workflow. HR Reviewer handles HR workflows and Manpower recruitment actions. Hiring Manager is selected through directory user search; request owner is the signed-in submitter.
- Loan and referral incentive status changes are manual HR Reviewer actions, without automatic payment/payroll.
- Reviewer queue sorts by urgency P0, then P1, then P2; within the same urgency, oldest submission first.
- Follow landing CMS patterns: separate PostgreSQL database, explicit versioned migrations/bootstrap, `/v1` API, private file access, JWT access 15m/refresh 7d rotation/replay protection/revocation as recommended baseline. Durations and token transport need sign-off.
- Request Revision -> Need Revision -> same-ID resubmit to review. Reject is final in listed ticket flows; rejected items have no revision route unless policy changes.

## Open decisions before affected module

- Confirm exact session TTL and browser token transport/CSRF/origin during Module 01 security review.
- Follow landing CMS request-number, API envelope, validation, pagination and private-upload conventions; verify details during implementation.
- Division master values are seeded from prototype and maintained; Branch uses active master; Hiring Manager is selected through user search.

- Loan limits/documents; referral incentive states and eligibility policy.
- Legal SLA holiday/pause rules; WeGrow cutoff timezone/boundary and leaderboard ties.
- Audit is Superadmin-only for now. Exact reviewer account/role grants are assigned explicitly.


## Confirmed planning choices

- Manpower Division is a master-data list: seed initial values from prototype, then support authorized add/edit/deactivate (user phrased add/edit/delete; for referenced history, prefer inactive/archive instead of hard deletion). Permission/actor for managing this master should follow the same HR reviewer/admin policy and be confirmed when that module starts.
- Browser auth and backend patterns follow landing CMS implementation. Recommended baseline is access JWT 15m, refresh JWT 7d, refresh rotation/replay rejection, DB-backed revocation reference, one active session/account. Verify actual browser token transport and CSRF boundary during Module 01 design; match FE BFF if using it.
- Follow landing CMS `/v1` response/error, strict JSON validation, pagination, and human-readable request number conventions after inspecting exact implementation. Do not reuse its database/schema.
- Audit Trail reader is Superadmin only for now.
- Loan and referral incentive rules, Legal SLA calendar/pause, and WeGrow period/cutoff/tiebreak rules are deferred until those modules.
- HR queue ordering: P0 first, then P1, then P2; oldest submitted first among same priority.
- Manpower branch comes from active Branch master; Hiring Manager name/email are selected from directory search and may differ from the signed-in request owner.

