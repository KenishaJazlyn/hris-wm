# HRIS WM Role Permission Matrix

## Reading this matrix
This is an initial authorization spec from HR001–HR011 and module tickets. **Required** is explicit. **Proposed** is a least-privilege starting point to validate. Role titles do not automatically grant permissions. Backend authorization is authoritative.

Roles: Employee, HR Staff, GA Staff, Line Manager, Superadmin. Five protected defaults are provisioned; custom roles may be added except Superadmin. Every non-Superadmin user retains Employee baseline. Effective grants are the union of roles (HR001).

## Base rules
| Rule | Status | Ticket |
|---|---|---|
| Seed exactly five protected system-default roles; no deletion via CMS/API | Required | HR001/009 |
| Employee baseline cannot be removed even with direct API payload | Required | HR001/008/009 |
| HR Staff, GA Staff, Line Manager optional and assignable across branch/team | Required | HR001/009 |
| Superadmin provisioned by system; cannot assign/create/edit/deactivate/delete via CMS/API | Required | HR001/008/009 |
| Union of role permissions | Required | HR001 |
| Deny/override permissions | Open; allow-only union proposed | Unspecified |
| User/role/permission administrators | Superadmin only for now | User confirmed |

## Resource and action matrix
Legend: **Own** = own record only; **Perm** = named permission required; **System** = provisioning; **Open** = role mapping/scope not specified.

| Resource/action | Employee | HR Staff | GA Staff | Line Manager | Superadmin | Ticket / gap |
|---|---|---|---|---|---|---|
| Login/logout, own profile | Own | Own | Own | Own | Own | HR001/002; profile edit scope open |
| Home, own requests, services | Own | Own + grants | Own + grants | Own + grants | By grant | HR002; owner filtered |
| Create own GA request | Yes | Employee baseline | Employee baseline | Employee baseline | Employee baseline | HR003/004; on-behalf denied absent explicit permission |
| Read own GA records/files/history | Own | Own; plus review if granted | Own; plus review if granted | Own; plus grant | Own; plus grant | HR003–005; specific role-to-review mapping open |
| GA queue, review, approve/reject/revise | No (own read) | `ga.review` if assigned | `ga.review` if assigned | Open | By explicit grant | HR005 names GA reviewer, not exact default role |
| Branch list/create/edit/activate/deactivate | No | No | No | No | Yes | HR007 + user decision |
| Create/edit/deactivate employees | No | Open | No by default | No by default | Yes | HR008 says Superadmin or authorized administrator; exact grant open |
| Role definitions/assignments | No | Open | No by default | No by default | Authorized | HR009; split manage/assign permissions open |
| Configure permissions | No | Open | No by default | No by default | Authorized | HR010; exact permission catalogue/separation open |
| Read audit trail | No | Open | No by default | No by default | Open/likely | HR011 doesn't specify reader role |
| Submit manpower with Hiring Manager selected from user search; owner is signed-in submitter | `manpower.create` | `manpower.create` if granted | `manpower.create` if granted | `manpower.create` if granted | HR012; follows current user specification |
| Review manpower/loan/IDP/legal | No | If permission assigned | No unless assigned | No unless assigned | Explicit grant only | HR013/018/020/022; role and routing open |
| Recruitment progress/hold/continue/close | No | If permission assigned | No unless assigned | No unless assigned | Explicit grant | HR014–016; exact authority/transitions open |
| Read others' private loan/legal files | No | Authorized workflow + permission | No unless granted | No unless granted | Permission-based | HR017–022; verify direct file route |
| Create/view own referral/incentive | Own | Own | Own | Own | Own | HR023–025 |
| Review referrals/incentives | No | If exact permission | No unless granted | No unless granted | Permission-based | HR024/025; separate incentive permission recommended |
| Configure WeGrow activities/rules | No | `wegrow.configure` if granted | No unless granted | No unless granted | Permission-based | HR026 says authorized HR, not all HR |
| Submit/view own WeGrow activity | Own | Own | Own | Own | Own | HR027/029 |
| Verify WeGrow | No | `wegrow.verify` if granted | No unless granted | No unless granted | Permission-based | HR028; verifier mapping open |
| View aggregate leaderboard | Proposed aggregate | Proposed aggregate | Proposed aggregate | Proposed aggregate | Proposed aggregate | HR029 requires view; privacy/minimum cohort open |
| Own notifications | Own | Own | Own | Own | Own | HR006; cannot read cross-user |

## Proposed stable permission keys
These are proposals, not ticket-provided literal values. Split least-privilege actions and map roles explicitly before seed.

- `profile.read_self`, `profile.update_self` (edit rules open)
- `ga.read_queue`, `ga.review`, `ga.manage_operations`
- `manpower.read_queue`, `manpower.review`, `manpower.progress`, `manpower.hold`, `manpower.close`
- `loan.read_queue`, `loan.review`; `idp.read_queue`, `idp.review`
- `legal.read_queue`, `legal.process`, `legal.request_information`, `legal.deliver_result`
- `referral.read_queue`, `referral.review`, `referral.manage_incentive`
- `wegrow.configure`, `wegrow.read_verification_queue`, `wegrow.verify`
- `branch.read`, `branch.manage`; `user.read`, `user.manage`
- `role.read`, `role.manage`, `role.assign`; `permission.read`, `permission.configure`
- `audit.read`; 
otifications.read_own`, 
otifications.mark_read_own`
- `attachments.read_authorized`, `attachments.upload_own`

Avoid broad `admin.all` grants unless explicitly approved.

## Authorization evaluation
1. Verify active user and valid non-revoked session; reject deactivated account on every request.

2. Resolve grants server-side; never trust client role/permission/owner values.
3. Check action permission and record scope (owner, reviewer queue, attachment relationship) on every API call.
4. Derive owner from session for self-service create/update; ignore or reject client owner IDs.
5. Validate permission and current state in same transaction as reviewer action.
6. Apply filtering before list counts/pagination.
7. Reauthorize notification destinations and file downloads against current permissions.
8. Permission changes take effect after agreed refresh/cache invalidation; HR001 requires updated permission after session or permission refresh.
9. Standardize 403 vs anti-enumeration 404 behavior; no private existence leakage.

## Attendance grants implemented December 2026

| Permission | Scope | Default seed |
|---|---|---|
| `attendance.read_own` | Own published shifts, events, corrections | Employee, HR Staff, GA Staff, Line Manager |
| `attendance.clock` | Own IN/OUT with QR, GPS, published shift | Employee, HR Staff, GA Staff, Line Manager |
| `attendance.correct` | Own correction request | Employee, HR Staff, GA Staff, Line Manager |
| `attendance.review` | HR queue, report, location metadata, periods | HR Staff |
| `attendance.manage` | Shift, import, publish, location and QR | HR Staff |

Superadmin does not receive attendance data grants by default. Self-review of a correction is denied even when the reviewer has `attendance.review`.

## Decisions required
- Map each role/custom role to permission keys and grant actual GA/HR reviewer accounts; titles alone do not imply assignment.
- Define queue scope/manager relation; P0/P1/P2 then oldest-first within priority, per user decision.
- Confirm audit access/redaction; Superadmin-only is the conservative proposal.
- Choose 403/404 and leaderboard privacy rules.
## Confirmed follow-up decisions

- Superadmin only manages branches, users, roles and permissions for now.
- Permission changes apply after session/permission refresh; forced immediate logout is not required.
- GA Reviewer handles GA review. HR Reviewer handles HR workflows and Manpower recruitment. Hiring Manager is selected through directory user search; the signed-in submitter remains request owner.
- Exact permission keys and which individual accounts receive reviewer grants are configured explicitly; do not infer grants from the role label.
- Audit trail is conservatively Superadmin-only pending confirmation because HR011 does not name readers.
- User decisions on session proposal and prototype boundaries are summarized in the [spec index](README.md).







