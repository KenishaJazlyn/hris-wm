"use client";
import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { api } from "@/lib/api";
import { PageHeading } from "@/components/workspace";
import { RequestStatusBadge } from "@/components/request-detail";
import { StatusKpis } from "@/components/status-kpis";

type Request = { id:string; requestNumber:string; service:string; title:string; status:string; submittedAt:string|null; href:string };
type Result = { items:Request[]; pagination:{page:number;limit:number;totalItems:number;totalPages:number} };
const serviceTone = (service:string) => service.includes("Manpower") ? "blue" : service.includes("Loan") ? "violet" : service.includes("General Affairs") ? "teal" : service.includes("Development") ? "amber" : service.includes("Legal") ? "rose" : "slate";
const serviceLabels:Record<string,string> = {"Manpower Request":"Permintaan Tenaga Kerja","Employee Loan":"Pinjaman Karyawan","General Affairs Request":"Layanan Umum","Individual Development Plan":"Rencana Pengembangan Individu","Legal Request":"Layanan Hukum"};
const serviceLabel = (service:string) => serviceLabels[service] ?? service;

export default function MyRequestsPage() {
 const [result,setResult] = useState<Result|null>(null), [error,setError] = useState(""), [service,setService] = useState(""), [page,setPage] = useState(1);
 const pageSize = 10;
 async function load() { try { setError(""); setResult(await api<Result>("my-requests")); } catch (e) { setError((e as Error).message); } }
 useEffect(() => { void load(); }, []);
 const services = useMemo(() => [...new Set(result?.items.map(item => item.service) ?? [])].sort(), [result]);
 const filtered = useMemo(() => result?.items.filter(item => !service || item.service === service) ?? [], [result,service]);
 const totalPages = Math.max(1, Math.ceil(filtered.length / pageSize));
 return <><PageHeading eyebrow="RUANG KERJA SAYA" title="Permintaan Saya" description="Pantau status pengajuan layanan Anda dari satu tempat." />
  {result && <StatusKpis items={result.items} />}
  <section className="panel"><div className="list-toolbar"><div><h2>Semua pengajuan</h2><p>{filtered.length} pengajuan ditemukan.</p></div><div className="manpower-toolbar"><select aria-label="Filter berdasarkan layanan" value={service} onChange={event => {setService(event.target.value);setPage(1);}}><option value="">Semua layanan</option>{services.map(name => <option value={name} key={name}>{serviceLabel(name)}</option>)}</select>{service && <button className="btn" onClick={() => {setService("");setPage(1);}}>Atur ulang</button>}</div></div>
  {error ? <div className="state-panel error-panel"><strong>Pengajuan belum dapat dimuat</strong><p>{error}</p><button className="text-button" onClick={() => void load()}>Coba lagi</button></div> : !result ? <div className="table-skeleton" /> : filtered.length === 0 ? <div className="empty-state"><h3>{service ? "Tidak ada pengajuan untuk layanan ini" : "Belum ada pengajuan"}</h3><p>{service ? "Pilih layanan lain untuk melihat pengajuan." : "Pengajuan layanan yang Anda kirim akan muncul di sini."}</p></div> : <div className="table-scroll"><table><thead><tr><th>Nomor</th><th>Layanan</th><th>Pengajuan</th><th>Tanggal</th><th>Status</th><th>Aksi</th></tr></thead><tbody>{filtered.slice((page-1)*pageSize,page*pageSize).map(item => <tr key={item.id} className="clickable-row" tabIndex={0} onClick={() => window.location.assign(item.href)} onKeyDown={event => {if(event.key === "Enter" || event.key === " "){event.preventDefault();window.location.assign(item.href);}}}><td><Link href={item.href}>{item.requestNumber}</Link></td><td><span className="service-badge" data-tone={serviceTone(item.service)}>{serviceLabel(item.service)}</span></td><td>{item.title}</td><td>{item.submittedAt ? new Date(item.submittedAt).toLocaleDateString("id-ID") : "—"}</td><td><RequestStatusBadge status={item.status} /></td><td><Link className="btn sm" href={item.href} onClick={event => event.stopPropagation()}>Detail</Link></td></tr>)}</tbody></table></div>}
  {result && filtered.length > 0 && <div className="admin-pagination"><button className="btn" disabled={page <= 1} onClick={() => setPage(page-1)}>Sebelumnya</button><span>Halaman {page} dari {totalPages}</span><button className="btn" disabled={page >= totalPages} onClick={() => setPage(page+1)}>Berikutnya</button></div>}</section></>;
}
