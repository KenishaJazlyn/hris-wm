"use client";

import { FormEvent, useEffect, useState } from "react";
import { ActionButton, AdminIcon, ConfirmationModal, EmptyState, LoadingState, PendingButton, StatusBadge } from "@/components/admin-ui";
import { PageBanner } from "@/components/workspace";
import { api } from "@/lib/api";
import { useToast } from "@/components/toast";

type Master = { id: string; code: string; name: string; status: string; employeeCount?: number };
type Kind = "branches" | "divisions" | "ga/damage-types";

export default function MasterDataPage() {
  const [kind, setKind] = useState<Kind>("branches");
  const [items, setItems] = useState<Master[] | null>(null);
  const [editing, setEditing] = useState<Master | null>(null);
  const [open, setOpen] = useState(false);
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [confirmBranch, setConfirmBranch] = useState<Master | null>(null);
  const [q, setQ] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [page,setPage]=useState(1);

  const endpoint = (next: Kind) => next === "ga/damage-types" ? "admin/ga/damage-types" : `admin/${next}`;
  async function load(next = kind) { setItems(null); try { const query = next === "branches" ? `?q=${encodeURIComponent(q)}&status=${encodeURIComponent(statusFilter)}` : ""; setItems(await api<Master[]>(`${endpoint(next)}${query}`)); } catch (e) { toast((e as Error).message); setItems([]); } }
  useEffect(() => { load(); setPage(1); }, [kind]);
  useEffect(() => { if(kind!=="branches")return;const timer=setTimeout(()=>{setPage(1);void load()},250);return()=>clearTimeout(timer) }, [q,statusFilter]);
  async function submit(event: FormEvent<HTMLFormElement>) { event.preventDefault(); setBusy(true); const form = new FormData(event.currentTarget); const body = { code: String(form.get("code") || ""), name: String(form.get("name") || ""), status: String(form.get("status") || "Active") }; try { if (editing) { if (kind === "branches" && body.status !== editing.status && !window.confirm(`${body.status === "Inactive" ? "Nonaktifkan" : "Aktifkan"} branch ${editing.name}?`)) return; await api(`${endpoint(kind)}/${editing.id}`, "PATCH", body); } else await api(endpoint(kind), "POST", body); setOpen(false); setEditing(null); toast(editing ? "Data berhasil diperbarui." : "Data berhasil dibuat.", "success"); await load(); } catch (e) { toast((e as Error).message); } finally { setBusy(false); } }
  async function changeBranchStatus(item: Master) { if (kind === "branches") setConfirmBranch(item); }
  async function confirmBranchStatus() { if (!confirmBranch) return; const item = confirmBranch; const next = item.status === "Active" ? "Inactive" : "Active"; setBusy(true); try { await api(`${endpoint("branches")}/${item.id}`, "PATCH", { status: next }); setConfirmBranch(null); toast(`Branch berhasil ${next === "Inactive" ? "dinonaktifkan" : "diaktifkan"}.`, "success"); await load(); } catch (e) { toast((e as Error).message); } finally { setBusy(false); } }
  function openCreate() {
    setEditing(null);
    setOpen(true);
  }
  const title = kind === "branches" ? "Cabang" : kind === "divisions" ? "Divisi" : "Jenis Kerusakan";
  return <>
    <PageBanner eyebrow="ADMINISTRASI" title="Master Data" description="Kelola data organisasi dan referensi yang digunakan di People Space." action={<button type="button" className="btn primary" onClick={openCreate}><AdminIcon name="catalog" /> Tambah {title}</button>} />
    <div className="master-tabs"><button type="button" className={kind === "branches" ? "active" : ""} onClick={() => setKind("branches")}>Cabang</button><button type="button" className={kind === "divisions" ? "active" : ""} onClick={() => setKind("divisions")}>Divisi</button><button type="button" className={kind === "ga/damage-types" ? "active" : ""} onClick={() => setKind("ga/damage-types")}>Jenis Kerusakan</button></div>
    <section className="panel"><div className="list-toolbar"><div><h2>Daftar {title}</h2><p>Data inactive tidak tersedia untuk pilihan baru.</p></div>{kind === "branches" && <div className="admin-user-search"><input aria-label="Cari branch" placeholder="Cari nama atau kode" value={q} onChange={e => setQ(e.target.value)} /><select aria-label="Filter status branch" value={statusFilter} onChange={e => { setStatusFilter(e.target.value); }}><option value="">Semua status</option><option value="Active">Active</option><option value="Inactive">Inactive</option></select><button className="btn" onClick={()=>{setQ("");setStatusFilter("")}}>Atur ulang</button></div>}</div>{!items ? <LoadingState /> : items.length === 0 ? <EmptyState title={`Belum ada ${title.toLowerCase()}`}>Tambahkan data master baru.</EmptyState> : <div className="table-scroll"><table><thead><tr><th>{kind === "branches" ? "Branch Code" : "Code"}</th><th>{kind === "branches" ? "Branch Name" : "Nama"}</th>{kind === "branches" && <th>Employee Count</th>}<th>Status</th><th>Action</th></tr></thead><tbody>{items.slice((page-1)*10,page*10).map(item => <tr key={item.id}><td>{item.code}</td><td><strong>{item.name}</strong></td>{kind === "branches" && <td>{item.employeeCount ?? 0}</td>}<td><StatusBadge active={item.status === "Active"} on="Aktif" off="Nonaktif" /></td><td><ActionButton variant="edit" onClick={() => { setEditing(item); setOpen(true); }}>Edit</ActionButton>{kind === "branches" && <ActionButton variant={item.status === "Active" ? "deactivate" : "activate"} disabled={busy} onClick={() => void changeBranchStatus(item)}>{item.status === "Active" ? "Deactivate" : "Activate"}</ActionButton>}</td></tr>)}</tbody></table></div>}{items&&items.length>0&&<div className="admin-pagination"><button className="btn" disabled={page<=1} onClick={()=>setPage(page-1)}>Sebelumnya</button><span>Halaman {page} dari {Math.max(1,Math.ceil(items.length/10))}</span><button className="btn" disabled={page>=Math.ceil(items.length/10)} onClick={()=>setPage(page+1)}>Berikutnya</button></div>}</section>
    {open && <div className="admin-modal-backdrop"><section className="admin-modal" role="dialog" aria-modal="true"><div className="admin-modal-head"><div><p className="eyebrow">MASTER DATA</p><h2>{editing ? `Edit ${title}` : `Tambah ${title}`}</h2></div><button type="button" className="admin-icon-button" onClick={() => setOpen(false)}><AdminIcon name="close" /></button></div><form className="admin-user-form" onSubmit={submit}><label>Code<input name="code" required defaultValue={editing?.code ?? ""} disabled={Boolean(editing)} /></label><label>Nama<input name="name" required defaultValue={editing?.name ?? ""} /></label>{kind !== "branches" && <label>Status<select name="status" defaultValue={editing?.status ?? "Active"}><option>Active</option><option>Inactive</option></select></label>}<div className="admin-modal-actions"><button className="btn" type="button" onClick={() => setOpen(false)}>Batal</button><PendingButton className="btn primary" type="submit" busy={busy}>Simpan</PendingButton></div></form></section></div>}
    {confirmBranch && <ConfirmationModal title={`${confirmBranch.status === "Active" ? "Deactivate" : "Activate"} branch?`} description={`Status branch ${confirmBranch.name} akan diubah. User dan histori request yang sudah terhubung tetap dipertahankan.`} confirmLabel={confirmBranch.status === "Active" ? "Deactivate" : "Activate"} busy={busy} onCancel={() => setConfirmBranch(null)} onConfirm={() => void confirmBranchStatus()} />}
  </>;
}
