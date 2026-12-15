"use client";

import { useEffect, useState } from "react";
import { EmptyState, LoadingState } from "@/components/admin-ui";
import { PageHeading } from "@/components/workspace";
import { api } from "@/lib/api";
import { useToast } from "@/components/toast";

type Event = { id: string; actor: string; action: string; actionLabel?: string; module: string; targetType: string; targetId: string; summary: string; result?: string; createdAt: string; beforeData?: Record<string, unknown>; afterData?: Record<string, unknown> };
type Result = { items: Event[]; pagination: { page: number; totalPages: number; totalItems: number } };

export default function AuditPage() {
  const toast = useToast();
  const [q, setQ] = useState("");
  const [module, setModule] = useState("");
  const [action, setAction] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [page, setPage] = useState(1);
  const [detail, setDetail] = useState<Event | null>(null);
  const [result, setResult] = useState<Result | null>(null);
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState("");

  async function load(nextPage = page) {
    setLoading(true);
    setLoadError("");
    const params = new URLSearchParams({ q, module, action, from, to, page: String(nextPage), limit: "25" });
    try { setResult(await api<Result>(`admin/audit-events?${params}`)); }
    catch (e) { setResult(null); setLoadError((e as Error).message || "Audit Log gagal dimuat."); }
    finally { setLoading(false); }
  }

  useEffect(() => { void load(page); }, [page, q, module, action, from, to]);
  async function openDetail(id: string) {
    try { setDetail(await api<Event>(`admin/audit-events/${encodeURIComponent(id)}`)); }
    catch (e) { toast((e as Error).message); }
  }
  function reset() { setQ(""); setModule(""); setAction(""); setFrom(""); setTo(""); setPage(1); }

  return <>
    <PageHeading eyebrow="ADMINISTRASI" title="Audit Trail" description="Riwayat perubahan administratif dan workflow. Data ini hanya dapat dibaca oleh pengguna dengan izin audit." />
    <section className="panel">
      <div className="list-toolbar audit-list-toolbar">
        <div className="audit-list-heading"><h2>Aktivitas Audit</h2><p>{result?.pagination.totalItems ?? "-"} aktivitas tercatat</p></div>
        <div className="admin-user-search audit-filters">
          <input aria-label="Cari aktor atau target" placeholder="Cari aktor, target, atau ringkasan" value={q} onChange={e => { setPage(1); setQ(e.target.value); }} />
          <select aria-label="Filter module" value={module} onChange={e => { setPage(1); setModule(e.target.value); }}><option value="">Semua module</option><option value="system_admin">System Admin</option><option value="employee_directory">Employee Directory</option><option value="wegrow">WeGrow</option><option value="recruitment">Recruitment</option><option value="general_affairs">General Affairs</option><option value="attendance">Attendance</option></select>
          <select aria-label="Filter action" value={action} onChange={e => { setPage(1); setAction(e.target.value); }}><option value="">Semua action</option><option value="export">Employee Export</option><option value="created">Created</option><option value="updated">Updated</option><option value="deleted">Deleted</option><option value="login_succeeded">Login berhasil</option><option value="login_failed">Login gagal</option><option value="approved">Approved</option><option value="rejected">Rejected</option></select>
          <label><span>Dari tanggal</span><input aria-label="Tanggal mulai" type="date" value={from} onChange={e => { setPage(1); setFrom(e.target.value); }} /></label>
          <label><span>Sampai tanggal</span><input aria-label="Tanggal akhir" type="date" value={to} onChange={e => { setPage(1); setTo(e.target.value); }} /></label>
          <button className="btn audit-reset" onClick={reset}>Reset filter</button>
        </div>
      </div>
      {loading && !result ? <LoadingState label="Memuat Audit Log..." /> : loadError ? <div className="audit-error-state" role="alert"><strong>Audit Log gagal dimuat</strong><p>{loadError}</p><button className="btn" onClick={() => void load()}>Coba lagi</button></div> : !result || result.items.length === 0 ? <EmptyState title="Tidak ada aktivitas yang cocok" /> : <div className="table-scroll"><table><thead><tr><th>DATE / TIME</th><th>ACTOR</th><th>ACTION</th><th>TARGET</th><th>RESULT</th><th>SUMMARY</th><th>DETAILS</th></tr></thead><tbody>{result.items.map(event => <tr key={event.id}><td>{new Date(event.createdAt).toLocaleString("id-ID")}</td><td>{event.actor}</td><td>{event.actionLabel || event.action}</td><td>{event.targetType}/{event.targetId}</td><td>{event.result || "recorded"}</td><td>{event.summary}</td><td><button className="btn sm" onClick={() => void openDetail(event.id)}>Lihat</button></td></tr>)}</tbody></table></div>}
      {result && result.pagination.totalPages > 1 && <div className="admin-pagination"><button className="btn" disabled={page <= 1} onClick={() => setPage(page - 1)}>Sebelumnya</button><span>Halaman {page} dari {result.pagination.totalPages}</span><button className="btn" disabled={page >= result.pagination.totalPages} onClick={() => setPage(page + 1)}>Berikutnya</button></div>}
    </section>
    {detail && <div className="modal-bg"><div className="modal" role="dialog" aria-modal="true"><div className="modal-head"><div><p className="eyebrow">AUDIT DETAIL</p><h2>{detail.actionLabel || detail.action}</h2><p>{detail.actor} · {new Date(detail.createdAt).toLocaleString("id-ID")}</p></div><button className="close" aria-label="Tutup detail" onClick={() => setDetail(null)}>×</button></div><div className="modal-body"><p><b>Hasil:</b> {detail.result || "recorded"}</p><p><b>Target:</b> {detail.targetType}/{detail.targetId}</p><p><b>Ringkasan:</b> {detail.summary}</p><div className="form-grid"><div><b>Before</b><pre>{detail.beforeData ? JSON.stringify(detail.beforeData, null, 2) : "Snapshot before tidak tersedia."}</pre></div><div><b>After</b><pre>{detail.afterData ? JSON.stringify(detail.afterData, null, 2) : "Snapshot after tidak tersedia."}</pre></div></div></div></div></div>}
  </>;
}
