"use client";

import { useEffect, useState } from "react";
import { EmptyState, LoadingState } from "@/components/admin-ui";
import { PageHeading } from "@/components/workspace";
import { api } from "@/lib/api";
import { useToast } from "@/components/toast";

type Event = { id: string; actor: string; action: string; actionLabel?: string; module: string; targetType: string; targetId: string; summary: string; result?: string; createdAt: string; beforeData?: Record<string, unknown>; afterData?: Record<string, unknown> };
type Result = { items: Event[]; pagination: { page: number; totalPages: number; totalItems: number } };

const employeeFieldLabels: Record<string, string> = {
  fullName: "Nama lengkap", email: "Email perusahaan", department: "Divisi",
  position: "Jabatan", employmentType: "Tipe pekerjaan", managerId: "Atasan langsung",
  joinDate: "Tanggal bergabung", contractEnd: "Tanggal akhir kontrak",
  profileRecords: "Data riwayat profil", firstName: "Nama depan", lastName: "Nama belakang", phone: "Nomor telepon",
  personalEmail: "Email pribadi", alternatePhone: "Nomor telepon alternatif", birthPlace: "Tempat lahir", birthday: "Tanggal lahir",
  gender: "Jenis kelamin", maritalStatus: "Status pernikahan", bloodType: "Golongan darah", religion: "Agama", level: "Level",
  nik: "NIK", passportNumber: "Nomor paspor", passportExpiry: "Masa berlaku paspor", ktpProvince: "Provinsi KTP",
  ktpRegency: "Kota/Kabupaten KTP", ktpDistrict: "Kecamatan KTP", ktpVillage: "Kelurahan KTP", ktpStreet: "Alamat KTP", ktpPostal: "Kode pos KTP",
  domicileProvince: "Provinsi domisili", domicileRegency: "Kota/Kabupaten domisili", domicileDistrict: "Kecamatan domisili",
  domicileVillage: "Kelurahan domisili", domicileStreet: "Alamat domisili", domicilePostal: "Kode pos domisili",
  bank: "Bank", bankAccount: "Nomor rekening", npwp: "NPWP", payrollStatus: "Status payroll", bpjsTk: "BPJS Ketenagakerjaan", bpjsHealth: "BPJS Kesehatan",
};
const employeeSections: Record<string, string> = { personal: "Personal", identity: "Identitas & alamat", payroll: "Payroll" };
const profileSections: Record<string, string> = { family: "Anggota keluarga", emergency: "Kontak darurat", formal: "Pendidikan formal", informal: "Pendidikan informal", experience: "Pengalaman kerja", additional: "Informasi tambahan" };
function employeeFieldLabel(key: string) {
  const [section, field] = key.split(".");
  if (section === "profileRecords" && field) return `Riwayat profil · ${profileSections[field] || field}`;
  if (field) {
    return (employeeSections[section] || section) + " · " + (employeeFieldLabels[field] || field.replace(/([A-Z])/g, " $1"));
  }
  return employeeFieldLabels[key] || key;
}
function auditValue(key: string, value: unknown) {
  if (value === undefined || value === null || value === "") return "—";
  if (typeof value === "object") return JSON.stringify(value);
  if (key.endsWith(".bankAccount") || key.endsWith(".nik") || key.endsWith(".npwp") || key.endsWith(".passportNumber")) return "[Disamarkan]";
  if (key === "managerId") return String(value);
  return String(value);
}
function EmployeeChanges({ event }: { event: Event }) {
  const before = event.beforeData || {}, after = event.afterData || {};
  const keys = Array.from(new Set([...Object.keys(before), ...Object.keys(after)]));
  if (!keys.length) return <p>Snapshot perubahan belum tersedia untuk log ini.</p>;
  const changedKeys = keys.filter(key => JSON.stringify(before[key] ?? null) !== JSON.stringify(after[key] ?? null));
  if (!changedKeys.length) return <p>Tidak ada perubahan nilai pada snapshot ini.</p>;
  return <div className="table-scroll"><table><thead><tr><th>Field yang berubah</th><th>Sebelum</th><th>Sesudah</th></tr></thead>
    <tbody>{changedKeys.map(key => <tr key={key}><td>{employeeFieldLabel(key)}</td><td>{auditValue(key, before[key])}</td><td>{auditValue(key, after[key])}</td></tr>)}</tbody>
  </table></div>;
}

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
    <div className="panel ps-filter-card">
      <input className="ps-search-input" aria-label="Cari aktor atau target" placeholder="Cari aktor, target, atau ringkasan..." value={q} onChange={e => { setPage(1); setQ(e.target.value); }} />
      <select aria-label="Filter module" value={module} onChange={e => { setPage(1); setModule(e.target.value); }}><option value="">Semua module</option><option value="system_admin">System Admin</option><option value="employee_directory">Employee Directory</option><option value="wegrow">WeGrow</option><option value="recruitment">Recruitment</option><option value="general_affairs">General Affairs</option><option value="attendance">Attendance</option></select>
      <select aria-label="Filter action" value={action} onChange={e => { setPage(1); setAction(e.target.value); }}><option value="">Semua action</option><option value="export">Employee Export</option><option value="created">Created</option><option value="updated">Updated</option><option value="deleted">Deleted</option><option value="login_succeeded">Login berhasil</option><option value="login_failed">Login gagal</option><option value="approved">Approved</option><option value="rejected">Rejected</option></select>
      <label className="ps-date-field"><span>Dari</span><input aria-label="Tanggal mulai" type="date" value={from} onChange={e => { setPage(1); setFrom(e.target.value); }} /></label>
      <label className="ps-date-field"><span>Sampai</span><input aria-label="Tanggal akhir" type="date" value={to} onChange={e => { setPage(1); setTo(e.target.value); }} /></label>
      <button className="btn sm" type="button" onClick={reset}>Reset filter</button>
    </div>
    <section className="panel ps-table-card">
      {loading && !result ? <div style={{ padding: 20 }}><LoadingState label="Memuat Audit Log..." /></div> : loadError ? <div className="audit-error-state" style={{ padding: 20 }} role="alert"><strong>Audit Log gagal dimuat</strong><p>{loadError}</p><button className="btn" onClick={() => void load()}>Coba lagi</button></div> : !result || result.items.length === 0 ? <div style={{ padding: 20 }}><EmptyState title="Tidak ada aktivitas yang cocok" /></div> : <div className="table-scroll"><table><thead><tr><th>DATE / TIME</th><th>ACTOR</th><th>ACTION</th><th>TARGET</th><th>RESULT</th><th>SUMMARY</th><th>DETAILS</th></tr></thead><tbody>{result.items.map(event => <tr key={event.id}><td>{new Date(event.createdAt).toLocaleString("id-ID")}</td><td>{event.actor}</td><td>{event.actionLabel || event.action}</td><td>{event.targetType}/{event.targetId}</td><td>{event.result || "recorded"}</td><td>{event.summary}</td><td><button className="btn sm" onClick={() => void openDetail(event.id)}>Lihat</button></td></tr>)}</tbody></table></div>}
      {result && <div className="ps-table-footer"><span>{result.pagination.totalItems} aktivitas tercatat</span>{result.pagination.totalPages > 1 && <div className="admin-pagination" style={{ marginTop: 0 }}><button className="btn" disabled={page <= 1} onClick={() => setPage(page - 1)}>Sebelumnya</button><span>Halaman {page} dari {result.pagination.totalPages}</span><button className="btn" disabled={page >= result.pagination.totalPages} onClick={() => setPage(page + 1)}>Berikutnya</button></div>}</div>}
    </section>
    {detail && <div className="modal-bg"><div className="modal" role="dialog" aria-modal="true"><div className="modal-head"><div><p className="eyebrow">AUDIT DETAIL</p><h2>{detail.actionLabel || detail.action}</h2><p>{detail.actor} · {new Date(detail.createdAt).toLocaleString("id-ID")}</p></div><button className="close" aria-label="Tutup detail" onClick={() => setDetail(null)}>×</button></div><div className="modal-body"><p><b>Hasil:</b> {detail.result || "recorded"}</p><p><b>Target:</b> {detail.targetType}/{detail.targetId}</p><p><b>Ringkasan:</b> {detail.summary}</p>{detail.action === "employee.updated" ? <EmployeeChanges event={detail} /> : <div className="form-grid"><div><b>Sebelum</b><pre>{detail.beforeData ? JSON.stringify(detail.beforeData, null, 2) : "Snapshot before tidak tersedia."}</pre></div><div><b>Sesudah</b><pre>{detail.afterData ? JSON.stringify(detail.afterData, null, 2) : "Snapshot after tidak tersedia."}</pre></div></div>}</div></div></div>}
  </>;
}
