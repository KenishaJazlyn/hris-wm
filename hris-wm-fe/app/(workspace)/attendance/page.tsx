"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { api, type User } from "@/lib/api";
import { QRGraphic } from "@/components/attendance-qr";
import "./attendance.css";

type Shift = { id: string; employeeId?: string; employeeName?: string; workDate: string; branchId: string; branchName?: string; start: string; end: string; off: boolean; version: number };
type ClockEvent = { id: string; workDate: string; type: "IN" | "OUT"; at: string; distanceM: number };
type Correction = { id: string; employeeId: string; employeeName: string; workDate: string; type: "IN" | "OUT"; requestedTime: string; reason: string; status: string; reviewNote: string; version: number };
type Location = { branchId: string; branchName: string; latitude: number; longitude: number; radiusM: number };
type ReportRow = { employeeId: string; employeeName: string; workDate: string; branchId: string; branchName: string; shiftStart: string; shiftEnd: string; off: boolean; clockIn: string; clockOut: string; status: string };
type Report = { items: ReportRow[]; summary: Record<string, number>; truncated: boolean };
type ShiftPeriod = { id: string; branchId: string; branchName: string; month: string; status: "Draft" | "Published"; version: number; shiftCount: number };
type CorrectionEvent = { id: string; action: string; toStatus: string; note: string; actor: string; createdAt: string };
type Me = { month: string; shifts: Shift[]; events: ClockEvent[]; corrections: Correction[] };
const monthNow = () => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta", year: "numeric", month: "2-digit" }).format(new Date()).slice(0, 7);
const dayNow = () => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta", year: "numeric", month: "2-digit", day: "2-digit" }).format(new Date());
const formatTime = (value: string) => new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit" }).format(new Date(value));


function ShiftImport({ branches, month, busy, onImport }: { branches: { id: string; name: string }[]; month: string; busy: boolean; onImport: (payload: unknown) => Promise<boolean> }) {
  const [branchId, setBranchId] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [error, setError] = useState("");
  function template() { const sampleDate = month === dayNow().slice(0, 7) ? dayNow() : `${month}-01`; const blob = new Blob([`employeeId,workDate,start,end,off\r\nuser-id,${sampleDate},09:00,17:00,false\r\n`], { type: "text/csv" }); const url = URL.createObjectURL(blob); const link = document.createElement("a"); link.href = url; link.download = "attendance-shifts-template.csv"; link.click(); URL.revokeObjectURL(url); }
  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError(""); if (!file || !branchId) return;
    try {
      if (file.size > 100_000) throw Error("File terlalu besar (maksimal 100 KB).");
      const lines = (await file.text()).replace(/^\uFEFF/, "").trim().split(/\r?\n/);
      if (lines.shift()?.trim() !== "employeeId,workDate,start,end,off") throw Error("Header harus employeeId,workDate,start,end,off.");
      const entries = lines.map((line, index) => { const cells = line.split(",").map(cell => cell.trim()); if (cells.length !== 5 || cells.some(cell => cell.includes('"')) || !["true", "false"].includes(cells[4])) throw Error(`Baris ${index + 2} tidak valid.`); return { employeeId: cells[0], workDate: cells[1], start: cells[2], end: cells[3], off: cells[4] === "true" }; });
      if (!entries.length || entries.length > 500) throw Error("File harus berisi 1–500 baris.");
      if (await onImport({ branchId, month, entries })) setFile(null);
    } catch (cause) { setError((cause as Error).message); }
  }
  return <section className="attendance-card"><div className="attendance-row"><h2>Import shift CSV</h2><button type="button" onClick={template}>Unduh contoh</button></div><p>Gunakan ID karyawan dari direktori. Semua baris harus untuk bulan dan cabang yang dipilih; import gagal seluruhnya jika ada tanggal atau shift duplikat.</p><form onSubmit={event => void submit(event)}><div className="attendance-fields"><label>Cabang<select required value={branchId} onChange={event => setBranchId(event.target.value)}><option value="">Pilih cabang</option>{branches.map(branch => <option key={branch.id} value={branch.id}>{branch.name}</option>)}</select></label><label>CSV<input type="file" accept=".csv,text/csv" required onChange={event => setFile(event.target.files?.[0] ?? null)} /></label></div><button disabled={busy || !file}>Import sebagai Draft</button></form>{error && <p className="attendance-alert" role="alert">{error}</p>}</section>;
}

function CorrectionHistory({ id }: { id: string }) {
  const [events, setEvents] = useState<CorrectionEvent[] | null>(null);
  const [error, setError] = useState("");
  return <div><button type="button" onClick={() => { if (events) { setEvents(null); return; } api<{ items: CorrectionEvent[] }>(`attendance/corrections/${id}/events`).then(result => setEvents(result.items)).catch(cause => setError((cause as Error).message)); }}>{events ? "Tutup riwayat" : "Lihat riwayat"}</button>{error && <p role="alert">{error}</p>}{events?.map(event => <p key={event.id} className="attendance-list"><b>{event.toStatus}</b> · {event.actor} · {formatTime(event.createdAt)}<br/>{event.note}</p>)}</div>;
}

export default function AttendancePage() {
  const [user, setUser] = useState<User | null>(null);
  const [month, setMonth] = useState(monthNow);
  const [me, setMe] = useState<Me | null>(null);
  const [queue, setQueue] = useState<Correction[]>([]);
  const [shifts, setShifts] = useState<Shift[]>([]);
  const [locations, setLocations] = useState<Location[]>([]);
  const [report, setReport] = useState<Report | null>(null);
  const [periods, setPeriods] = useState<ShiftPeriod[]>([]);
  const [reportBranch, setReportBranch] = useState("");
  const [employees, setEmployees] = useState<{ id: string; name: string }[]>([]);
  const [branches, setBranches] = useState<{ id: string; name: string; scheduleType?: string }[]>([]);
  const [tab, setTab] = useState<"mine" | "review" | "schedule" | "location" | "report">("mine");
  const [requestOpen, setRequestOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [qr, setQr] = useState("");
  const [qrIssued, setQrIssued] = useState("");
  const [qrBranchName, setQrBranchName] = useState("");
  const [scanning, setScanning] = useState(false);
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const clockKeys = useRef<Record<string, string>>({});
  const [correction, setCorrection] = useState({ workDate: dayNow(), type: "IN" as "IN" | "OUT" | "BOTH", requestedTime: "09:00", requestedOutTime: "17:00", reason: "" });
  const [shift, setShift] = useState({ employeeId: "", workDate: dayNow(), branchId: "", start: "09:00", end: "17:00", off: false });
  const [place, setPlace] = useState({ branchId: "", latitude: "", longitude: "", radiusM: "100" });
  const can = (permission: string) => !!user?.permissions.includes(permission);

  const load = useCallback(async () => {
    try {
      const current = await api<Me>(`attendance/me?month=${month}`); setMe(current);
      if (user?.permissions.includes("attendance.review")) {
        const [requests, planned, configured, periodList] = await Promise.all([
          api<{ items: Correction[] }>("attendance/corrections"),
          api<{ items: Shift[] }>(`attendance/shifts?month=${month}`),
          api<{ items: Location[] }>("attendance/locations"),
          api<{ items: ShiftPeriod[] }>(`attendance/periods?month=${month}`),
        ]);
        setQueue(requests.items); setShifts(planned.items); setLocations(configured.items); setPeriods(periodList.items);
      }
    } catch (cause) { setError((cause as Error).message); }
  }, [month, user]);
  useEffect(() => { api<User>("auth/session").then(setUser).catch(cause => setError((cause as Error).message)); }, []);
  useEffect(() => { if (user) void load(); }, [user, load]);
  useEffect(() => { if (!can("attendance.review")) return; api<Report>(`attendance/report?month=${month}&branch=${encodeURIComponent(reportBranch)}`).then(setReport).catch(cause => setError((cause as Error).message)); }, [user, month, reportBranch]);
  useEffect(() => { if (!can("attendance.review")) return;
    api<{ id: string; name: string; scheduleType?: string }[]>("branches").then(setBranches).catch(() => {});
    if (can("attendance.manage")) api<{ id: string; name: string }[]>("attendance/employees").then(setEmployees).catch(() => {});
  }, [user]);
  useEffect(() => {
    const mobile = window.matchMedia("(max-width: 760px)");
    const showPersonalAttendance = () => { if (mobile.matches) setTab("mine"); };
    showPersonalAttendance();
    mobile.addEventListener("change", showPersonalAttendance);
    return () => mobile.removeEventListener("change", showPersonalAttendance);
  }, []);
  async function act(operation: () => Promise<unknown>, success: string): Promise<boolean> { setBusy(true); setError(""); setMessage(""); try { await operation(); setMessage(success); await load(); if (can("attendance.review")) setReport(await api<Report>(`attendance/report?month=${month}&branch=${encodeURIComponent(reportBranch)}`)); return true; } catch (cause) { setError((cause as Error).message); return false; } finally { setBusy(false); } }
  function exportReport() {
    if (!report) return;
    const safeCell = (value: string) => { const safe = /^[=+\-@]/.test(value) ? `'${value}` : value; return `"${safe.replaceAll('"', '""')}"`; };
    const rows = [["Employee ID", "Employee", "Date", "Branch", "Shift Start", "Shift End", "Clock In", "Clock Out", "Status"], ...report.items.map(row => [row.employeeId, row.employeeName, row.workDate, row.branchName, row.shiftStart, row.shiftEnd, row.clockIn, row.clockOut, row.status])];
    const blob = new Blob(["\uFEFF", rows.map(row => row.map(safeCell).join(",")).join("\r\n")], { type: "text/csv;charset=utf-8" });
    const url = URL.createObjectURL(blob); const link = document.createElement("a"); link.href = url; link.download = `attendance-${month}.csv`; link.click(); URL.revokeObjectURL(url);
  }
  async function clock(type: "IN" | "OUT") {
    if (!qr.trim()) { setError("Scan atau masukkan QR cabang terlebih dahulu."); return; }
    if (!navigator.geolocation) { setError("GPS tidak tersedia di perangkat ini."); return; }
    setBusy(true); setError(""); setMessage("");
    navigator.geolocation.getCurrentPosition(async position => {
      try { const key = `${dayNow()}-${type}`; clockKeys.current[key] ??= crypto.randomUUID(); await api("attendance/clock", "POST", { type, qrValue: qr.trim(), latitude: position.coords.latitude, longitude: position.coords.longitude, accuracyM: position.coords.accuracy, requestKey: clockKeys.current[key] }); delete clockKeys.current[key]; setMessage(`Clock ${type === "IN" ? "In" : "Out"} berhasil.`); await load(); }
      catch (cause) { setError((cause as Error).message); } finally { setBusy(false); }
    }, cause => { setError(`Gagal mengambil lokasi: ${cause.message}`); setBusy(false); }, { enableHighAccuracy: true, timeout: 15000, maximumAge: 0 });
  }
  function stopScan() { streamRef.current?.getTracks().forEach(track => track.stop()); streamRef.current = null; setScanning(false); }
  async function startScan() {
    const Detector = (window as unknown as { BarcodeDetector?: new (options: { formats: string[] }) => { detect: (source: HTMLVideoElement) => Promise<{ rawValue: string }[]> } }).BarcodeDetector;
    if (!Detector || !navigator.mediaDevices?.getUserMedia) { setError("Pemindai QR belum tersedia di browser ini. Masukkan kode QR secara manual."); return; }
    setError(""); setScanning(true);
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: "environment" }, audio: false });
      streamRef.current = stream;
      await new Promise(resolve => setTimeout(resolve, 50));
      const video = videoRef.current;
      if (!video) { stopScan(); return; }
      video.srcObject = stream; await video.play();
      const detector = new Detector({ formats: ["qr_code"] });
      while (streamRef.current === stream) {
        const found = await detector.detect(video);
        if (found[0]?.rawValue?.startsWith("WMATT:")) { setQr(found[0].rawValue); stopScan(); setMessage("QR berhasil dipindai."); break; }
        await new Promise(resolve => setTimeout(resolve, 350));
      }
    } catch (cause) { stopScan(); setError((cause as Error).message); }
  }
  useEffect(() => () => streamRef.current?.getTracks().forEach(track => track.stop()), []);
  useEffect(() => {
    if (!requestOpen) return;
    const closeOnEscape = (event: KeyboardEvent) => { if (event.key === "Escape" && !busy) setRequestOpen(false); };
    window.addEventListener("keydown", closeOnEscape);
    return () => window.removeEventListener("keydown", closeOnEscape);
  }, [requestOpen, busy]);
  const today = dayNow(); const todayShift = me?.shifts.find(item => item.workDate === today); const requestShift = me?.shifts.find(item => item.workDate === correction.workDate); const todayEvents = me?.events.filter(item => item.workDate === today) ?? [];
  const hasIn = todayEvents.some(item => item.type === "IN"); const hasOut = todayEvents.some(item => item.type === "OUT");
  return <main className="attendance-page">
    <header><p className="attendance-eyebrow">PEOPLE SPACE</p><h1>Attendance</h1><p>Jadwal, presensi, dan koreksi kehadiran.</p></header>
    <div className="attendance-tabs" role="tablist">
      <button className={tab === "mine" ? "active" : ""} onClick={() => setTab("mine")}>Presensi saya</button>
      {can("attendance.review") && <button className={`attendance-management-tab ${tab === "review" ? "active" : ""}`} onClick={() => setTab("review")}>Review koreksi</button>}
      {can("attendance.manage") && <button className={`attendance-management-tab ${tab === "schedule" ? "active" : ""}`} onClick={() => setTab("schedule")}>Shift</button>}
      {can("attendance.review") && <button className={`attendance-management-tab ${tab === "report" ? "active" : ""}`} onClick={() => setTab("report")}>Rekap bulanan</button>}
      {can("attendance.manage") && <button className={`attendance-management-tab ${tab === "location" ? "active" : ""}`} onClick={() => setTab("location")}>Lokasi &amp; QR</button>}
    </div>
    {error && !requestOpen && <p className="attendance-alert" role="alert">{error}</p>}{message && <p className="attendance-success" role="status">{message}</p>}
    {tab === "mine" && <div className="attendance-stack">
      <section className="attendance-card attendance-today"><div className="attendance-row attendance-today-head"><div><p className="attendance-eyebrow">PRESENSI HARI INI</p><h2>{today}</h2></div><span className={`attendance-shift-badge ${todayShift?.off ? "is-off" : ""}`}>{todayShift ? todayShift.off ? "Libur" : `${todayShift.start}–${todayShift.end}` : "Belum dijadwalkan"}</span></div><p className="attendance-branch-line">{todayShift && !todayShift.off ? todayShift.branchName : "Pastikan jadwal shift sudah dipublikasikan oleh HR."}</p><div className="attendance-clock-times"><div><small>Clock In</small><b>{todayEvents.find(item => item.type === "IN") ? formatTime(todayEvents.find(item => item.type === "IN")!.at) : "—"}</b></div><div><small>Clock Out</small><b>{todayEvents.find(item => item.type === "OUT") ? formatTime(todayEvents.find(item => item.type === "OUT")!.at) : "—"}</b></div></div>
        {can("attendance.clock") && <><label>QR cabang<input value={qr} onChange={event => setQr(event.target.value)} placeholder="WMATT:..." autoComplete="off" /></label><div className="attendance-actions"><button type="button" onClick={() => scanning ? stopScan() : void startScan()}>{scanning ? "Tutup kamera" : "Scan QR"}</button><button disabled={busy || !todayShift || todayShift.off || hasIn} onClick={() => clock("IN")}>Clock In</button><button disabled={busy || !hasIn || hasOut} onClick={() => clock("OUT")}>Clock Out</button></div>{scanning && <video ref={videoRef} className="attendance-video" muted playsInline aria-label="Kamera pemindai QR" />}<small>Presensi memerlukan izin kamera, lokasi, dan koneksi internet. QR diberikan oleh HR di cabang.</small></>}
      </section>
      <section className="attendance-card"><div className="attendance-row"><h2>Riwayat &amp; jadwal</h2><label>Bulan <input type="month" value={month} max={monthNow()} onChange={event => setMonth(event.target.value)} /></label></div><div className="attendance-scroll attendance-history-desktop"><table><thead><tr><th>Tanggal</th><th>Shift</th><th>Masuk</th><th>Pulang</th></tr></thead><tbody>{me?.shifts.map(item => { const events = me.events.filter(event => event.workDate === item.workDate); const correctionEvents = me.corrections.filter(c => c.workDate === item.workDate && c.status === "Approved"); const inEvent = events.find(event => event.type === "IN"); const outEvent = events.find(event => event.type === "OUT"); return <tr key={item.id}><td>{item.workDate}</td><td>{item.off ? "OFF" : `${item.start}–${item.end}`}</td><td>{inEvent ? formatTime(inEvent.at) : correctionEvents.find(c => c.type === "IN")?.requestedTime ?? "—"}</td><td>{outEvent ? formatTime(outEvent.at) : correctionEvents.find(c => c.type === "OUT")?.requestedTime ?? "—"}</td></tr>; })}{!me?.shifts.length && <tr><td colSpan={4}>Belum ada jadwal bulan ini.</td></tr>}</tbody></table></div><div className="attendance-history-mobile">{me?.shifts.map(item => { const events = me.events.filter(event => event.workDate === item.workDate); const correctionEvents = me.corrections.filter(c => c.workDate === item.workDate && c.status === "Approved"); const inEvent = events.find(event => event.type === "IN"); const outEvent = events.find(event => event.type === "OUT"); return <article className="attendance-day-card" key={item.id}><div><b>{item.workDate}</b><span>{item.off ? "OFF" : `Shift ${item.start}–${item.end}`}</span></div><div><small>Clock In</small><strong>{inEvent ? formatTime(inEvent.at) : correctionEvents.find(c => c.type === "IN")?.requestedTime ?? "—"}</strong></div><div><small>Clock Out</small><strong>{outEvent ? formatTime(outEvent.at) : correctionEvents.find(c => c.type === "OUT")?.requestedTime ?? "—"}</strong></div></article>; })}{!me?.shifts.length && <p>Belum ada jadwal bulan ini.</p>}</div></section>
      {can("attendance.correct") && <section className="attendance-card attendance-request-shortcut"><div><h2>Request Attendance</h2><p>Ajukan presensi yang terlewat. HR akan meninjau alasan dan waktu yang diajukan.</p></div><button type="button" onClick={() => { setError(""); setRequestOpen(true); }}>+ Request Attendance</button><h3>Riwayat koreksi</h3>{me?.corrections.map(item => <div key={item.id} className="attendance-list">{item.workDate} · {item.type} {item.requestedTime} · <b>{item.status}</b>{item.reviewNote && ` — ${item.reviewNote}`}<CorrectionHistory id={item.id}/></div>)}{!me?.corrections.length && <p>Belum ada koreksi.</p>}</section>}
    </div>}
    {tab === "review" && <section className="attendance-card"><h2>Antrean koreksi</h2>{queue.map(item => <div key={item.id} className="attendance-list"><b>{item.employeeName}</b> · {item.workDate} · {item.type} {item.requestedTime} · {item.status}<p>{item.reason}</p>{item.status === "Pending" && <form onSubmit={event => { event.preventDefault(); const form = new FormData(event.currentTarget); const decision = (event.nativeEvent as SubmitEvent).submitter?.getAttribute("value"); void act(() => api(`attendance/corrections/${item.id}/decision`, "POST", { decision, note: form.get("note"), version: item.version }), "Keputusan tersimpan."); }}><label>Catatan HR<input name="note" minLength={5} required /></label><div className="attendance-actions"><button name="decision" value="Approved" disabled={busy || item.employeeId === user?.id}>Setujui</button><button name="decision" value="Rejected" disabled={busy || item.employeeId === user?.id}>Tolak</button></div></form>}<CorrectionHistory id={item.id}/></div>)}{!queue.length && <p>Belum ada permintaan.</p>}</section>}
    {tab === "schedule" && <div className="attendance-stack"><section className="attendance-card"><h2>Atur shift</h2><p>Shift tersimpan sebagai Draft. Publikasikan periode cabang setelah jadwal diperiksa.</p><form onSubmit={event => { event.preventDefault(); const existing = shifts.find(item => item.employeeId === shift.employeeId && item.workDate === shift.workDate); void act(() => api("attendance/shifts", "PUT", { ...shift, version: existing?.version ?? 0 }), "Shift tersimpan."); }}><div className="attendance-fields"><label>Karyawan<select required value={shift.employeeId} onChange={event => setShift({ ...shift, employeeId: event.target.value })}><option value="">Pilih karyawan</option>{employees.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label><label>Tanggal<input type="date" min={today} value={shift.workDate} onChange={event => setShift({ ...shift, workDate: event.target.value })} required /></label><label>Cabang<select required value={shift.branchId} onChange={event => setShift({ ...shift, branchId: event.target.value })}><option value="">Pilih cabang</option>{branches.filter(item=>item.scheduleType!=="fixed").map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label><label>Mulai<input type="time" disabled={shift.off} value={shift.start} onChange={event => setShift({ ...shift, start: event.target.value })} /></label><label>Selesai<input type="time" disabled={shift.off} value={shift.end} onChange={event => setShift({ ...shift, end: event.target.value })} /></label><label><input type="checkbox" checked={shift.off} onChange={event => setShift({ ...shift, off: event.target.checked })} /> Hari OFF</label></div><button disabled={busy}>Simpan shift</button></form></section><ShiftImport branches={branches.filter(item=>item.scheduleType!=="fixed")} month={month} busy={busy} onImport={payload => act(() => api("attendance/shifts/import", "POST", payload), "Shift diimpor sebagai Draft.")} /><section className="attendance-card"><h2>Periode {month}</h2>{periods.map(period => <div className="attendance-list attendance-row" key={period.id}><div><b>{period.branchName}</b><p>{period.shiftCount} shift · {period.status}</p></div>{period.status === "Draft" && <button type="button" disabled={busy} onClick={() => { if (window.confirm(`Publikasikan ${period.shiftCount} shift ${period.branchName} untuk ${period.month}? Jadwal akan dikunci.`)) void act(() => api(`attendance/periods/${period.id}/publish`, "POST", { version: period.version }), "Jadwal dipublikasi dan karyawan diberi notifikasi."); }}>Publikasikan</button>}</div>)}{!periods.length && <p>Belum ada Draft atau jadwal terpublikasi.</p>}</section><section className="attendance-card"><h2>Jadwal {month}</h2><div className="attendance-scroll"><table><thead><tr><th>Tanggal</th><th>Karyawan</th><th>Cabang</th><th>Shift</th></tr></thead><tbody>{shifts.map(item => <tr key={item.id}><td>{item.workDate}</td><td>{item.employeeName}</td><td>{branches.find(b => b.id === item.branchId)?.name ?? item.branchId}</td><td>{item.off ? "OFF" : `${item.start}–${item.end}`}</td></tr>)}</tbody></table></div></section></div>}
    {tab === "report" && <section className="attendance-card"><div className="attendance-row"><h2>Rekap kehadiran</h2><div className="attendance-actions"><label>Bulan<input type="month" value={month} max={monthNow()} onChange={event => setMonth(event.target.value)} /></label><label>Cabang<select value={reportBranch} onChange={event => setReportBranch(event.target.value)}><option value="">Semua cabang</option>{branches.map(branch => <option key={branch.id} value={branch.id}>{branch.name}</option>)}</select></label><button type="button" onClick={exportReport} disabled={!report?.items.length}>Unduh CSV</button></div></div><div className="attendance-summary">{Object.entries(report?.summary ?? {}).map(([status, count]) => <p key={status}><b>{count}</b><span>{status}</span></p>)}</div>{report?.truncated && <p className="attendance-alert">Hasil mencapai batas 10.000 baris. Saring berdasarkan cabang sebelum ekspor.</p>}<div className="attendance-scroll"><table><thead><tr><th>Tanggal</th><th>Karyawan</th><th>Cabang</th><th>Shift</th><th>IN</th><th>OUT</th><th>Status</th></tr></thead><tbody>{report?.items.map(row => <tr key={`${row.employeeId}-${row.workDate}`}><td>{row.workDate}</td><td>{row.employeeName}</td><td>{row.branchName}</td><td>{row.off ? "OFF" : `${row.shiftStart}–${row.shiftEnd}`}</td><td>{row.clockIn || "—"}</td><td>{row.clockOut || "—"}</td><td>{row.status}</td></tr>)}</tbody></table></div>{!report?.items.length && <p>Belum ada jadwal pada filter ini.</p>}</section>}
    {tab === "location" && <div className="attendance-stack"><section className="attendance-card"><h2>Geofence &amp; QR cabang</h2><p>QR cabang bersifat permanen. Koordinat dan radius dapat diperbarui tanpa mengganti QR.</p><form onSubmit={event => { event.preventDefault(); void act(async () => { const result = await api<{ qrValue: string }>(`attendance/locations/${place.branchId}`, "PUT", { latitude: Number(place.latitude), longitude: Number(place.longitude), radiusM: Number(place.radiusM) }); setQrIssued(result.qrValue); setQrBranchName(branches.find(branch => branch.id === place.branchId)?.name ?? place.branchId); }, "Lokasi dan QR diperbarui."); }}><div className="attendance-fields"><label>Cabang<select required value={place.branchId} onChange={event => setPlace({ ...place, branchId: event.target.value })}><option value="">Pilih cabang</option>{branches.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label><label>Latitude<input type="number" step="any" required value={place.latitude} onChange={event => setPlace({ ...place, latitude: event.target.value })} /></label><label>Longitude<input type="number" step="any" required value={place.longitude} onChange={event => setPlace({ ...place, longitude: event.target.value })} /></label><label>Radius (meter)<input type="number" min="20" max="2000" required value={place.radiusM} onChange={event => setPlace({ ...place, radiusM: event.target.value })} /></label></div><button disabled={busy}>Simpan lokasi</button></form>{qrIssued && <div className="attendance-alert"><b>QR {qrBranchName} (simpan atau cetak):</b><QRGraphic value={qrIssued}/><code>{qrIssued}</code></div>}</section><section className="attendance-card"><h2>Lokasi aktif</h2>{locations.map(item => <div key={item.branchId} className="attendance-list attendance-row"><span>{item.branchName} · {item.latitude}, {item.longitude} · radius {item.radiusM} m</span><button type="button" disabled={busy} onClick={() => void act(async () => { const response = await api<{ qrValue: string }>(`attendance/locations/${item.branchId}/qr`); setQrIssued(response.qrValue); setQrBranchName(item.branchName); }, "QR ditampilkan di atas.")}>Lihat QR</button></div>)}</section></div>}
    {requestOpen && can("attendance.correct") && <div className="admin-modal-backdrop attendance-request-backdrop" role="presentation" onMouseDown={event => { if (event.target === event.currentTarget && !busy) setRequestOpen(false); }}><section className="admin-modal attendance-request-modal" role="dialog" aria-modal="true" aria-labelledby="attendance-request-title" onMouseDown={event => event.stopPropagation()}><div className="admin-modal-head"><div><p className="attendance-eyebrow">PRESENSI MANUAL · WIB</p><h2 id="attendance-request-title">Request Attendance</h2><p>Pengajuan akan masuk ke HR untuk ditinjau.</p></div><button type="button" className="admin-icon-button" aria-label="Tutup form" disabled={busy} onClick={() => setRequestOpen(false)}>×</button></div><form className="attendance-request-form" onSubmit={event => { event.preventDefault(); const entries = correction.type === "BOTH" ? [{ type: "IN", requestedTime: correction.requestedTime }, { type: "OUT", requestedTime: correction.requestedOutTime }] : [{ type: correction.type, requestedTime: correction.requestedTime }]; const currentTime = new Intl.DateTimeFormat("en-GB", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).format(new Date()); if (correction.workDate === today && entries.some(entry => entry.requestedTime > currentTime)) { setError("Jam presensi tidak boleh melewati waktu sekarang."); return; } if (correction.type === "BOTH" && correction.requestedOutTime <= correction.requestedTime) { setError("Jam Clock Out harus setelah Clock In."); return; } setError(""); void act(async () => { let submitted = 0; for (const entry of entries) { try { await api("attendance/corrections", "POST", { workDate: correction.workDate, ...entry, reason: correction.reason }); submitted++; } catch (cause) { if (submitted) { await load(); throw Error(`${submitted === 1 ? "Clock In" : "Clock Out"} berhasil diajukan, tetapi pengajuan berikutnya gagal: ${(cause as Error).message}`); } throw cause; } } }, correction.type === "BOTH" ? "Pengajuan Clock In dan Clock Out dikirim ke HR." : "Koreksi dikirim ke HR.").then(ok => { if (ok) { setRequestOpen(false); setCorrection({ workDate: today, type: "IN", requestedTime: "09:00", requestedOutTime: "17:00", reason: "" }); } }); }}><div className="attendance-request-grid"><label className="attendance-full-field">Assigned Branch<input value={requestShift?.branchName ?? "Mengikuti cabang pada tanggal pengajuan"} readOnly /></label><label>Attendance Date<input type="date" max={today} value={correction.workDate} onChange={event => setCorrection({ ...correction, workDate: event.target.value })} required /></label><label>Request Type<select value={correction.type} onChange={event => setCorrection({ ...correction, type: event.target.value as "IN" | "OUT" | "BOTH" })}><option value="IN">Clock In</option><option value="OUT">Clock Out</option><option value="BOTH">Clock In &amp; Clock Out</option></select></label><label className={correction.type === "OUT" ? "attendance-full-field" : ""}>Clock In Time (WIB)<input type="time" value={correction.requestedTime} onChange={event => setCorrection({ ...correction, requestedTime: event.target.value })} disabled={correction.type === "OUT"} required={correction.type !== "OUT"} /></label>{correction.type !== "IN" && <label>Clock Out Time (WIB)<input type="time" value={correction.requestedOutTime} onChange={event => setCorrection({ ...correction, requestedOutTime: event.target.value })} required /></label>}<label className="attendance-full-field">Reason<textarea value={correction.reason} onChange={event => setCorrection({ ...correction, reason: event.target.value })} minLength={10} maxLength={1000} placeholder="Jelaskan kenapa presensi normal tidak dapat dilakukan..." required /></label></div>{error && <p className="attendance-alert" role="alert">{error}</p>}<p className="attendance-request-note">Pengajuan tidak langsung mencatat presensi. HR akan memeriksa alasan dan waktu yang diajukan.</p><div className="admin-modal-actions"><button className="btn" type="button" disabled={busy} onClick={() => setRequestOpen(false)}>Batal</button><button className="btn primary" type="submit" disabled={busy}>{busy ? "Mengirim…" : "Kirim Request"}</button></div></form></section></div>}
  </main>;
}
