export type User = { id: string; name: string; email: string; department: string; branchId: string | null; status: string; roles: string[]; permissions: string[]; mustChangePassword?: boolean };
export type Envelope<T> = { status: number; message: string; data: T; error: { message: string } | null };
export type AdminUser = User & { systemManaged: boolean; employeeName?: string; employeeCode?: string; branchName?: string; employeeId?: string|null; employmentType?: string; employmentStatus?: string; activationStatus?: "complete"|"pending"|"sent"|"failed" };
export type Notification = { id: string; type: string; notificationType?: string; title: string; body: string; targetPath: string; readAt: string | null; createdAt: string };

let sessionExpiryTimer: number | undefined;

function scheduleSessionExpiry(seconds: number) {
  if (typeof window === "undefined") return;
  if (sessionExpiryTimer !== undefined) window.clearTimeout(sessionExpiryTimer);
  sessionExpiryTimer = window.setTimeout(() => {
    window.location.replace("/login");
  }, Math.max(0, seconds) * 1000);
}

export async function api<T>(path: string, method = "GET", body?: unknown): Promise<T> {
  const multipart = typeof FormData !== "undefined" && body instanceof FormData;
  const response = await fetch(`/api/hris/${path}`, { method, headers: body === undefined || multipart ? undefined : { "Content-Type": "application/json" }, body: body === undefined ? undefined : multipart ? body : JSON.stringify(body), cache: "no-store" });
  if (path === "auth/logout" || (path === "auth/change-password" && response.ok)) {
    if (sessionExpiryTimer !== undefined && typeof window !== "undefined") window.clearTimeout(sessionExpiryTimer);
    sessionExpiryTimer = undefined;
  } else {
    const expiresIn = response.headers.get("X-Session-Expires-In");
    if (expiresIn !== null && Number.isFinite(Number(expiresIn))) scheduleSessionExpiry(Number(expiresIn));
  }
  const envelope = await response.json() as Envelope<T>;
  if (!response.ok) {
    if (response.status === 401 && path !== "auth/login" && typeof window !== "undefined" && window.location.pathname !== "/login") {
      if (sessionExpiryTimer !== undefined) window.clearTimeout(sessionExpiryTimer);
      sessionExpiryTimer = undefined;
      window.location.replace("/login");
    }
    throw Object.assign(new Error(envelope.message || "Permintaan gagal."), { status: response.status, data: envelope.data });
  }
  return envelope.data;
}

export async function downloadEmployeeExport(search: string): Promise<number> {
  const response = await fetch(`/api/hris/directory/employees/export${search ? `?${search}` : ""}`, { cache: "no-store" });
  if (!response.ok) {
    const body = await response.json() as Envelope<unknown>;
    throw Object.assign(new Error(body.message || "Export gagal."), { status: response.status });
  }
  const count = Number(response.headers.get("X-Export-Rows") || 0);
  if (!count) return 0;
  const blob = await response.blob();
  if (!blob.size) throw new Error("File export kosong atau gagal dibuat.");
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = "employee_directory.xlsx";
  link.click();
  URL.revokeObjectURL(url);
  return count;
}

export async function downloadAttendanceReportExport(month: string, branchId: string, employeeId: string): Promise<number> {
  const params = new URLSearchParams({ month });
  if (branchId) params.set("branch", branchId);
  if (employeeId) params.set("employee", employeeId);
  const response = await fetch(`/api/hris/attendance/report/export?${params.toString()}`, { cache: "no-store" });
  if (!response.ok) {
    const body = await response.json().catch(() => ({ message: "Export gagal." })) as Envelope<unknown>;
    throw Object.assign(new Error(body.message || "Export gagal."), { status: response.status });
  }
  const count = Number(response.headers.get("X-Export-Rows") || 0);
  if (!count) return 0;
  const blob = await response.blob();
  if (!blob.size) throw new Error("File export kosong atau gagal dibuat.");
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = `attendance-summary-${month}.csv`;
  link.click();
  URL.revokeObjectURL(url);
  return count;
}
