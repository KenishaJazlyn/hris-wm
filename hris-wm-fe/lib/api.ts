export type User = { id: string; name: string; email: string; department: string; branchId: string | null; status: string; roles: string[]; permissions: string[] };
export type Envelope<T> = { status: number; message: string; data: T; error: { message: string } | null };
export type AdminUser = User & { systemManaged: boolean };
export type Notification = { id: string; type: string; notificationType?: string; title: string; body: string; targetPath: string; readAt: string | null; createdAt: string };

export async function api<T>(path: string, method = "GET", body?: unknown): Promise<T> {
  const multipart = typeof FormData !== "undefined" && body instanceof FormData;
  const response = await fetch(`/api/hris/${path}`, { method, headers: body === undefined || multipart ? undefined : { "Content-Type": "application/json" }, body: body === undefined ? undefined : multipart ? body : JSON.stringify(body), cache: "no-store" });
  const envelope = await response.json() as Envelope<T>;
  if (!response.ok) throw Object.assign(new Error(envelope.message || "Permintaan gagal."), { status: response.status });
  return envelope.data;
}
