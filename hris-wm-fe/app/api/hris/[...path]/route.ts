import { cookies } from "next/headers";
import { NextRequest, NextResponse } from "next/server";

type Envelope<T> = { status: number; message: string; data: T; error: { message: string } | null };
type Tokens = { accessToken: string; refreshToken: string; accessExpiresIn: number; refreshExpiresIn: number; user: unknown };
const allowed = /^(auth\/(login|refresh|logout|session)|me|home|my-requests|notifications(?:\/stream|\/read-all|\/[^/]+\/read)?|branches|divisions|directory\/users|admin\/(users(?:\/[^/]+(?:\/(activate|deactivate|roles))?)?|roles(?:\/[^/]+(?:\/permissions)?)?|permissions|audit-events|divisions(?:\/[^/]+)?|branches(?:\/[^/]+)?|ga\/damage-types(?:\/[^/]+)?)|manpower\/(drafts|requests(?:\/[^/]+(?:\/(submit|approval-actions|recruitment-actions))?)?)|ga\/(damage-types|requests(?:\/[^/]+(?:\/(start-review|approve|reject|request-revision|resubmit|attachments\/[^/]+))?)?)|wegrow\/(activities(?:\/[^/]+)?|evidence|submissions(?:\/[^/]+(?:\/(approve|reject|request-revision))?)?|leaderboard|cutoff))$/;
const fail = (status: number, message: string) => NextResponse.json({ status, message, data: null, error: { message } }, { status, headers: { "Cache-Control": "no-store" } });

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
  if (!allowed.test(path)) return fail(404, "Endpoint tidak tersedia.");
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
      return response;
    }
    if (!["GET", "POST", "PATCH", "PUT"].includes(method)) return fail(405, "Method tidak didukung.");
    let token = jar.get("hris_access")?.value;
    if (!token) return fail(401, "Silakan login.");
    const isMultipart = req.headers.get("content-type")?.includes("multipart/form-data");
    const payload = method === "GET" ? undefined : isMultipart ? await req.arrayBuffer() : await req.json();
    const requestHeaders = isMultipart ? { ...(token ? { Authorization: `Bearer ${token}` } : {}), "Content-Type": req.headers.get("content-type") || "application/octet-stream" } : undefined;
    let upstream = await callBackend(path, method, token, payload, search, requestHeaders);
    let rotated: Tokens | undefined;
    if (upstream.status === 401) {
      const refresh = await callBackend("auth/refresh", "POST", undefined, { refreshToken: jar.get("hris_refresh")?.value || "" });
      if (!refresh.ok) {
        const response = fail(401, "Sesi berakhir. Silakan login kembali."); clearTokens(response); return response;
      }
      const env = await refresh.json() as Envelope<Tokens>;
      rotated = env.data;
      token = rotated.accessToken;
      upstream = await callBackend(path, method, token, payload, search, requestHeaders);
    }
    if (path === "notifications/stream") return new Response(upstream.body, { status: upstream.status, headers: { "Content-Type": "text/event-stream", "Cache-Control": "no-cache", Connection: "keep-alive" } });
    if (/^ga\/requests\/[^/]+\/attachments\/[^/]+$/.test(path)) return new Response(upstream.body, { status: upstream.status, headers: { "Content-Type": upstream.headers.get("content-type") || "application/octet-stream", "Content-Disposition": upstream.headers.get("content-disposition") || "inline", "Cache-Control": "private, no-store" } });
    const body = await upstream.json() as Envelope<unknown>;
    const response = NextResponse.json(body, { status: upstream.status, headers: { "Cache-Control": "no-store" } });
    if (rotated) setTokens(response, rotated);
    return response;
  } catch {
    return fail(503, "People Space belum terhubung. Periksa konfigurasi API.");
  }
}

export { handle as GET, handle as POST, handle as PATCH, handle as PUT };
