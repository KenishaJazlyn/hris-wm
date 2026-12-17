"use client";

const WEGROW_STATUS_CLASS: Record<string, string> = {
  "Pending verification": "wegrow-status status-pending",
  "Approved · Points credited": "wegrow-status status-approved",
  "Need Revision": "wegrow-status status-need-revision",
  Rejected: "wegrow-status status-rejected",
};

export function WeGrowStatusBadge({ status }: { status: string }) {
  return <span className={WEGROW_STATUS_CLASS[status] ?? "wegrow-status status-pending"}>{status}</span>;
}
