import test from "node:test";
import assert from "node:assert/strict";
import { isAllowedHrisPath } from "../../lib/hris-proxy-path.ts";

const backlogs = {
  "Audit Trail": [
    "admin/audit-events",
    "admin/audit-events/3NWRFBAcdilstPZHQSICasSmBSl",
  ],
  "Employee personal and employment": [
    "directory/employees",
    "directory/employees/code-preview",
    "directory/employees/emp-123",
    "directory/employees/emp-123/profile-records",
  ],
  "Employment status and transfer": [
    "directory/employees/emp-123/resign",
    "directory/employees/emp-123/transfer",
  ],
  "Attendance": [
    "attendance/me",
    "attendance/shifts",
    "attendance/clock",
    "attendance/corrections/correction-123/events",
  ],
  "WeGrow": [
    "wegrow/summary",
    "wegrow/period",
    "wegrow/activities",
    "wegrow/submissions",
    "wegrow/submissions/sub-123/resubmit",
    "wegrow/cutoff",
    "wegrow/leaderboard",
    "wegrow/report",
    "wegrow/export",
  ],
};

for (const [backlog, paths] of Object.entries(backlogs)) {
  for (const path of paths) {
    test(backlog + " allows " + path, () => {
      assert.equal(isAllowedHrisPath(path), true);
    });
  }
}

for (const path of ["admin/unknown", "admin/audit-events/id/extra", "admin/audit-events/..", "../admin/audit-events", "directory/employees//transfer"]) {
  test("Rejects " + path, () => assert.equal(isAllowedHrisPath(path), false));
}
