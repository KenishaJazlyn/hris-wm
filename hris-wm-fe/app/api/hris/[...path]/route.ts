import { cookies } from "next/headers";
import { NextRequest, NextResponse } from "next/server";

type Envelope<T> = { status: number; message: string; data: T; error: { message: string } | null };
type Tokens = { accessToken: string; refreshToken: string; accessExpiresIn: number; refreshExpiresIn: number; user: unknown };
const allowed = /^(auth\/(login|refresh|logout|session|change-password)|me|home|my-requests|notifications(?:\/stream|\/read-all|\/[^/]+\/read)?|branches|divisions|directory\/(users|employees(?:\/export|\/import(?:\/preview)?|\/[^/]+(?:\/(transfer|resign))?)?)|attendance\/(shift-types(?:\/[^/]+)?|employees|me|shifts(?:\/import)?|locations(?:\/[^/]+(?:\/qr)?)?|clock|corrections(?:\/[^/]+(?:\/(decision|events))?)?|report|periods(?:\/[^/]+\/publish)?)|admin\/(users(?:\/summary|\/eligible-employees(?:\/[^/]+)?|\/[^/]+(?:\/(activate|deactivate|roles|resend-activation))?)?|roles(?:\/[^/]+(?:\/(permissions|assign))?)?|permissions|audit-events(?:\/[^/]+)?|divisions(?:\/[^/]+)?|branches(?:\/[^/]+)?|ga\/damage-types(?:\/[^/]+)?)|manpower\/(drafts|requests(?:\/[^/]+(?:\/(submit|approval-actions|recruitment-actions))?)?)|ga\/(damage-types|requests(?:\/[^/]+(?:\/(start-review|approve|reject|request-revision|resubmit|attachments\/[^/]+))?)?)|idp\/requests(?:\/[^/]+(?:\/(start-review|approve|reject|request-revision|resubmit))?)?|wegrow\/(activities(?:\/[^/]+)?|evidence|submissions(?:\/[^/]+(?:\/(approve|reject|request-revision))?)?|leaderboard|cutoff))$/;
const fail = (status: number, message: string) => NextResponse.json({ status, message, data: null, error: { message } }, { status, headers: { "Cache-Control": "no-store" } });

function remainingSessionSeconds(token?: string) {
  if (!token) return null;
  try {
    const encoded = token.split(".")[1].replace(/-/g, "+").replace(/_/g, "/");
    const payload = JSON.parse(atob(encoded + "=".repeat((4 - encoded.length % 4) % 4))) as { exp?: number };
    return typeof payload.exp === "number" ? Math.max(0, payload.exp - Math.floor(Date.now() / 1000)) : null;
  } catch { return null; }
}

function attachSessionExpiry(response: NextResponse, refreshToken?: string) {
  const remaining = remainingSessionSeconds(refreshToken);
  if (remaining !== null) response.headers.set("X-Session-Expires-In", String(remaining));
  return response;
}

async function callBackend(path: string, method: string, token?: string, body?: unknown, search = "", extraHeaders?: HeadersInit) {
  const base = process.env.API_INTERNAL_URL;
  if (!base) throw new Error("API belum dikonfigurasi.");
  const target = new URL(`${base.replace(/\/$/, "")}/${path}`);
  target.search = search;
  const isBinary = body instanceof ArrayBuffer;
  return fetch(target, { method, headers: extraHeaders || { ...(token ? { Authorization: `Bearer ${token}` } : {}), ...(body === undefined ? {} : { "Content-Type": "application/json" }) }, body: body === undefined ? undefined : isBinary ? body : JSON.stringify(body), cache: "no-store", ...(path !== "notifications/stream" ? { signal: AbortSignal.timeout(10000) } : {}) });
}

async function handle(req: NextRequest, context: { params: Promise<{ path: string[] }> }) {
  const path = (await context.params).path.join("/");
  const search = new URL(req.url).search;
  const method = req.method;
  if (!allowed.test(path) && path !== "idp/drafts" && !/^idp\/requests\/[^/]+\/submit$/.test(path) && !/^(loan|legal|referral)\/requests(?:\/[^/]+(?:\/actions\/[^/]+|\/files(?:\/[^/]+)?|\/incentive)?)?$/.test(path)) return fail(404, "Endpoint tidak tersedia.");
  if (method !== "GET") {
    const expectedOrigin = new URL(process.env.SITE_URL || req.url).origin;
    if (req.headers.get("origin") !== expectedOrigin) return fail(403, "Origin tidak diizinkan.");
  }
  const jar = await cookies();
  // HTTPS deployments should set COOKIE_SECURE=true. Keep it false when
  // production is temporarily served over plain HTTP, otherwise the browser
  // stores the cookie but does not send it back to this proxy.
  const secure = process.env.COOKIE_SECURE === "true";
  const cookieOptions = { httpOnly: true, secure, sameSite: "lax" as const, path: "/" };
  const setTokens = (response: NextResponse, tokens: Tokens) => {
    response.cookies.set("hris_access", tokens.accessToken, { ...cookieOptions, maxAge: tokens.accessExpiresIn });
    response.cookies.set("hris_refresh", tokens.refreshToken, { ...cookieOptions, maxAge: tokens.refreshExpiresIn });
    response.headers.set("X-Session-Expires-In", String(tokens.refreshExpiresIn));
  };
  const clearTokens = (response: NextResponse) => {
    response.cookies.set("hris_access", "", { ...cookieOptions, maxAge: 0 });
    response.cookies.set("hris_refresh", "", { ...cookieOptions, maxAge: 0 });
  };
  try {
    if (["auth/login", "auth/refresh", "auth/logout"].includes(path)) {
      if (method !== "POST") return fail(405, "Gunakan POST.");
      let payload: unknown;
      if (path === "auth/login") {
        const length = Number(req.headers.get("content-length") || 0);
        if (length > 4096) return fail(413, "Payload terlalu besar.");
        payload = await req.json();
      } else payload = { refreshToken: jar.get("hris_refresh")?.value || "" };
      const upstream = await callBackend(path, method, undefined, payload);
      const envelope = await upstream.json() as Envelope<Tokens | null>;
      if (!upstream.ok) {
        const response = fail(upstream.status, envelope.message || "Permintaan gagal.");
        if (path !== "auth/login" && upstream.status === 401) clearTokens(response);
        return response;
      }
      const response = NextResponse.json({ status: 200, message: "OK", data: path === "auth/logout" ? null : path === "auth/login" ? envelope.data?.user : null, error: null } satisfies Envelope<unknown>, { headers: { "Cache-Control": "no-store" } });
      if (path === "auth/logout") clearTokens(response);
      else if (path === "auth/login" && envelope.data) setTokens(response, envelope.data);
      return attachSessionExpiry(response, path === "auth/logout" ? undefined : jar.get("hris_refresh")?.value);
    }
    if (!["GET", "POST", "PATCH", "PUT", "DELETE"].includes(method)) return fail(405, "Method tidak didukung.");
    let token = jar.get("hris_access")?.value;
    let rotated: Tokens | undefined;
    const refreshSession = async (): Promise<Tokens | null> => {
      const refreshToken = jar.get("hris_refresh")?.value;
      if (!refreshToken) return null;
      const response = await callBackend("auth/refresh", "POST", undefined, { refreshToken });
      if (!response.ok) return null;
      const envelope = await response.json() as Envelope<Tokens>;
      return envelope.data ?? null;
    };
    if (!token) {
      rotated = await refreshSession() ?? undefined;
      if (!rotated) {
        const response = fail(401, "Sesi berakhir. Silakan login kembali.");
        clearTokens(response);
        return response;
      }
      token = rotated.accessToken;
    }
    const isMultipart = req.headers.get("content-type")?.includes("multipart/form-data");
    const payload = method === "GET" || method === "DELETE" ? undefined : isMultipart ? await req.arrayBuffer() : await req.json();
    let requestHeaders: HeadersInit | undefined = isMultipart ? { Authorization: "Bearer " + token, "Content-Type": req.headers.get("content-type") || "application/octet-stream" } : undefined;
    let upstream = await callBackend(path, method, token, payload, search, requestHeaders);
    if (upstream.status === 401) {
      rotated = await refreshSession() ?? undefined;
      if (!rotated) {
        const response = fail(401, "Sesi berakhir. Silakan login kembali.");
        clearTokens(response);
        return response;
      }
      token = rotated.accessToken;
      requestHeaders = isMultipart ? { Authorization: "Bearer " + token, "Content-Type": req.headers.get("content-type") || "application/octet-stream" } : undefined;
      upstream = await callBackend(path, method, token, payload, search, requestHeaders);
      if (upstream.status === 401) {
        const response = fail(401, "Sesi berakhir. Silakan login kembali.");
        clearTokens(response);
        return response;
      }
    }
    if (path === "notifications/stream") {
      const response = new NextResponse(upstream.body, { status: upstream.status, headers: { "Content-Type": "text/event-stream", "Cache-Control": "no-cache, no-transform", "X-Accel-Buffering": "no", Connection: "keep-alive" } });
      if (rotated) setTokens(response, rotated);
      return attachSessionExpiry(response, rotated?.refreshToken ?? jar.get("hris_refresh")?.value);
    }
    if (path === "directory/employees/export") {
      if (!upstream.ok) {
        const body = await upstream.json() as Envelope<unknown>;
      const response = NextResponse.json(body, { status: upstream.status, headers: { "Cache-Control": "no-store", ...(path === "directory/employees/export" && upstream.headers.get("x-export-rows") ? { "X-Export-Rows": upstream.headers.get("x-export-rows")! } : {}) } });
        if (rotated) setTokens(response, rotated);
        return attachSessionExpiry(response, rotated?.refreshToken ?? jar.get("hris_refresh")?.value);
      }
      const response = new NextResponse(upstream.body, { status: upstream.status, headers: { "Content-Type": upstream.headers.get("content-type") || "text/csv; charset=utf-8", "Content-Disposition": upstream.headers.get("content-disposition") || "attachment; filename=employee_directory.csv", "Cache-Control": "private, no-store", "X-Export-Rows": upstream.headers.get("x-export-rows") || "0" } });
      if (rotated) setTokens(response, rotated);
      return attachSessionExpiry(response, rotated?.refreshToken ?? jar.get("hris_refresh")?.value);
    }
    if (/^ga\/requests\/[^/]+\/attachments\/[^/]+$/.test(path) || /^(loan|legal|referral)\/requests\/[^/]+\/files\/[^/]+$/.test(path)) {
      const response = new NextResponse(upstream.body, { status: upstream.status, headers: { "Content-Type": upstream.headers.get("content-type") || "application/octet-stream", "Content-Disposition": upstream.headers.get("content-disposition") || "inline", "Cache-Control": "private, no-store" } });
      if (rotated) setTokens(response, rotated);
      return attachSessionExpiry(response, rotated?.refreshToken ?? jar.get("hris_refresh")?.value);
    }
    const body = await upstream.json() as Envelope<unknown>;
    const response = NextResponse.json(body, { status: upstream.status, headers: { "Cache-Control": "no-store" } });
    if (path === "auth/change-password" && upstream.ok) { clearTokens(response); return response; }
    if (rotated) setTokens(response, rotated);
    return attachSessionExpiry(response, rotated?.refreshToken ?? jar.get("hris_refresh")?.value);
  } catch {
    return fail(503, "People Space belum terhubung. Periksa konfigurasi API.");
  }
}

export { handle as GET, handle as POST, handle as PATCH, handle as PUT, handle as DELETE };
