"use client";

import { FormEvent, useEffect, useState } from "react";
import { ActionButton, AdminIcon, ConfirmationModal, EmptyState, LoadingState, PendingButton, StatusBadge } from "@/components/admin-ui";
import { PageBanner } from "@/components/workspace";
import { api } from "@/lib/api";
import { useToast } from "@/components/toast";
import { QRGraphic } from "@/components/attendance-qr";

type Master = { id: string; code: string; name: string; status: string; employeeCount?: number; latitude?:number; longitude?:number; radiusM?:number; locationConfigured?:boolean; scheduleType?:"monthly"|"fixed"; fixedStart?:string; fixedEnd?:string; fixedDays?:number[]; description?:string };
type Kind = "branches" | "divisions";

export default function MasterDataPage() {
  const [kind, setKind] = useState<Kind>("branches");
  const [items, setItems] = useState<Master[] | null>(null);
  const [editing, setEditing] = useState<Master | null>(null);
  const [open, setOpen] = useState(false);
  const [scheduleType,setScheduleType]=useState<"monthly"|"fixed">("monthly");
  const [qrValue,setQrValue]=useState("");
  const [qrBranch,setQrBranch]=useState("");
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [confirmBranch, setConfirmBranch] = useState<Master | null>(null);
  const [confirmBranchEdit, setConfirmBranchEdit] = useState<{ item: Master; body: Record<string, unknown>; nextStatus: string } | null>(null);
  const [q, setQ] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [page,setPage]=useState(1);

  const endpoint = (next: Kind) => `admin/${next}`;
  async function load(next = kind) { setItems(null); try { const query = next === "branches" ? `?q=${encodeURIComponent(q)}&status=${encodeURIComponent(statusFilter)}` : ""; setItems(await api<Master[]>(`${endpoint(next)}${query}`)); } catch (e) { toast((e as Error).message); setItems([]); } }
  useEffect(() => { load(); setPage(1); }, [kind]);
  useEffect(() => { if(kind!=="branches")return;const timer=setTimeout(()=>{setPage(1);void load()},250);return()=>clearTimeout(timer) }, [q,statusFilter]);
  async function saveMaster(body: Record<string, unknown>, target: Master | null) { setBusy(true); try { if (target) await api(`${endpoint(kind)}/${target.id}`, "PATCH", body); else await api(endpoint(kind), "POST", body); setOpen(false); setEditing(null); toast(target ? "Data berhasil diperbarui." : "Data berhasil dibuat.", "success"); await load(); } catch (e) { toast((e as Error).message); } finally { setBusy(false); } }
  async function submit(event: FormEvent<HTMLFormElement>) { event.preventDefault(); const form = new FormData(event.currentTarget); const branchFields = kind==="branches"?{latitude:Number(form.get("latitude")),longitude:Number(form.get("longitude")),radiusM:Number(form.get("radiusM")),scheduleType,fixedStart:scheduleType==="fixed"?String(form.get("fixedStart")||""):undefined,fixedEnd:scheduleType==="fixed"?String(form.get("fixedEnd")||""):undefined,fixedDays:scheduleType==="fixed"?form.getAll("fixedDays").map(Number):undefined,description:String(form.get("description")||"")}:{}; const body = { code: String(form.get("code") || ""), name: String(form.get("name") || ""), status: String(form.get("status") || editing?.status || "Active"),...branchFields }; if (editing) { // Branch code is immutable and PATCH /admin/branches/:id does not accept it.
      const updateBody = kind === "branches" ? { name: body.name, status: body.status, ...branchFields } : body;
      if (kind === "branches" && body.status !== editing.status) { setConfirmBranchEdit({ item: editing, body: updateBody, nextStatus: body.status }); return; }
      await saveMaster(updateBody, editing);
    } else await saveMaster(body, null); }
  async function confirmBranchEditStatus() { if (!confirmBranchEdit) return; const pending = confirmBranchEdit; await saveMaster(pending.body, pending.item); if (!busy) setConfirmBranchEdit(null); }
  async function changeBranchStatus(item: Master) { if (kind === "branches") setConfirmBranch(item); }
  async function confirmBranchStatus() { if (!confirmBranch) return; const item = confirmBranch; const next = item.status === "Active" ? "Inactive" : "Active"; setBusy(true); try { await api(`${endpoint("branches")}/${item.id}`, "PATCH", { status: next }); setConfirmBranch(null); toast(`Branch berhasil ${next === "Inactive" ? "dinonaktifkan" : "diaktifkan"}.`, "success"); await load(); } catch (e) { toast((e as Error).message); } finally { setBusy(false); } }
  function openCreate() {
    setEditing(null);
    setScheduleType("monthly");
    setOpen(true);
  }
  async function showBranchQR(item:Master){try{const result=await api<{qrValue:string}>(`attendance/locations/${item.id}/qr`);setQrValue(result.qrValue);setQrBranch(item.name)}catch(error){toast((error as Error).message)}}
  const title = kind === "branches" ? "Cabang" : "Divisi";
  return <>
    <PageBanner eyebrow="ADMINISTRASI" title="Branch Management" description="Kelola cabang perusahaan, geofence, jadwal, dan divisi." action={<button type="button" className="btn primary" onClick={openCreate}><AdminIcon name="catalog" /> Tambah {title}</button>} />
    <div className="panel ps-tabs-card"><div className="master-tabs"><button type="button" className={kind === "branches" ? "active" : ""} onClick={() => setKind("branches")}>Cabang</button><button type="button" className={kind === "divisions" ? "active" : ""} onClick={() => setKind("divisions")}>Divisi</button></div></div>
    {kind === "branches" && (
      <div className="panel ps-filter-card">
        <input className="ps-search-input" aria-label="Cari branch" placeholder="Cari nama atau kode cabang..." value={q} onChange={e => setQ(e.target.value)} />
        <select aria-label="Filter status branch" value={statusFilter} onChange={e => { setStatusFilter(e.target.value); }}><option value="">Semua status</option><option value="Active">Active</option><option value="Inactive">Inactive</option></select>
        <button className="btn sm" type="button" onClick={()=>{setQ("");setStatusFilter("")}}>Reset</button>
      </div>
    )}
    <section className="panel ps-table-card">{!items ? <div style={{ padding: 20 }}><LoadingState /></div> : items.length === 0 ? <div style={{ padding: 20 }}><EmptyState title={`Belum ada ${title.toLowerCase()}`}>Tambahkan data master baru.</EmptyState></div> : <div className="table-scroll"><table><thead><tr><th>{kind === "branches" ? "Branch Code" : "Code"}</th><th>{kind === "branches" ? "Branch Name" : "Nama"}</th>{kind === "branches" && <><th>Schedule</th><th>Geofence</th><th>Employee Count</th></>}<th>Status</th><th>Action</th></tr></thead><tbody>{items.slice((page-1)*10,page*10).map(item => <tr key={item.id}><td>{item.code}</td><td><strong>{item.name}</strong></td>{kind === "branches" && <><td>{item.scheduleType === "fixed" ? "Fixed" : "Monthly"}</td><td>{item.locationConfigured ? `${item.radiusM} m` : "Belum diatur"}</td><td>{item.employeeCount ?? 0}</td></>}<td><StatusBadge active={item.status === "Active"} on="Aktif" off="Nonaktif" /></td><td><ActionButton variant="edit" onClick={() => { setEditing(item); setScheduleType(item.scheduleType ?? "monthly"); setOpen(true); }}>Edit</ActionButton>{kind === "branches" && item.locationConfigured && <button className="btn sm" type="button" onClick={() => void showBranchQR(item)}>Lihat QR</button>}{kind === "branches" && <ActionButton variant={item.status === "Active" ? "deactivate" : "activate"} disabled={busy} onClick={() => void changeBranchStatus(item)}>{item.status === "Active" ? "Deactivate" : "Activate"}</ActionButton>}</td></tr>)}</tbody></table></div>}{items&&items.length>0&&<div className="ps-table-footer"><span>Menampilkan {items.slice((page-1)*10,page*10).length} dari {items.length} {title.toLowerCase()}</span><div className="admin-pagination" style={{ marginTop: 0 }}><button className="btn" disabled={page<=1} onClick={()=>setPage(page-1)}>Sebelumnya</button><span>Halaman {page} dari {Math.max(1,Math.ceil(items.length/10))}</span><button className="btn" disabled={page>=Math.ceil(items.length/10)} onClick={()=>setPage(page+1)}>Berikutnya</button></div></div>}</section>
    {open && <div className="admin-modal-backdrop"><section className="admin-modal branch-settings-modal" role="dialog" aria-modal="true"><div className="admin-modal-head"><div><p className="eyebrow">MASTER DATA</p><h2>{editing ? `Edit ${title}` : `Tambah ${title}`}</h2></div><button type="button" className="admin-icon-button" onClick={() => setOpen(false)}><AdminIcon name="close" /></button></div><form className="admin-user-form" onSubmit={submit}><label>Code<input name="code" required defaultValue={editing?.code ?? ""} disabled={Boolean(editing)} /></label><label>Nama<input name="name" required defaultValue={editing?.name ?? ""} /></label>{kind === "branches" && <><label>Latitude<input name="latitude" type="number" step="any" min="-90" max="90" required defaultValue={editing?.locationConfigured ? editing.latitude : ""} /></label><label>Longitude<input name="longitude" type="number" step="any" min="-180" max="180" required defaultValue={editing?.locationConfigured ? editing.longitude : ""} /></label><label>Radius (meter)<input name="radiusM" type="number" min="20" max="2000" required defaultValue={editing?.radiusM ?? 100} /></label><label>Schedule type<select name="scheduleType" value={scheduleType} onChange={event=>setScheduleType(event.target.value as "monthly"|"fixed")}><option value="monthly">Monthly Schedule</option><option value="fixed">Fixed Schedule</option></select></label>{scheduleType==="fixed" && <><label>Jam mulai<input name="fixedStart" type="time" required defaultValue={editing?.fixedStart || "09:00"} /></label><label>Jam selesai<input name="fixedEnd" type="time" required defaultValue={editing?.fixedEnd || "17:00"} /></label><fieldset className="branch-fixed-days"><legend>Hari kerja</legend>{["Min","Sen","Sel","Rab","Kam","Jum","Sab"].map((label,index)=><label key={label}><input type="checkbox" name="fixedDays" value={index} defaultChecked={(editing?.fixedDays ?? [1,2,3,4,5]).includes(index)} />{label}</label>)}</fieldset></>}<label className="branch-description">Keterangan (opsional)<textarea name="description" rows={3} maxLength={1000} defaultValue={editing?.description ?? ""} /></label></>}{kind !== "branches" && <label>Status<select name="status" defaultValue={editing?.status ?? "Active"}><option>Active</option><option>Inactive</option></select></label>}<div className="admin-modal-actions"><button className="btn" type="button" onClick={() => setOpen(false)}>Batal</button><PendingButton className="btn primary" type="submit" busy={busy}>Simpan</PendingButton></div></form></section></div>}
    {confirmBranch && <ConfirmationModal title={`${confirmBranch.status === "Active" ? "Deactivate" : "Activate"} branch?`} description={confirmBranch.status === "Active" ? `Branch ${confirmBranch.name} hanya bisa dinonaktifkan setelah semua employee aktif dipindahkan ke branch lain atau dinonaktifkan. Histori branch tetap tersimpan.` : `Status branch ${confirmBranch.name} akan diaktifkan kembali.`} confirmLabel={confirmBranch.status === "Active" ? "Deactivate" : "Activate"} busy={busy} onCancel={() => setConfirmBranch(null)} onConfirm={() => void confirmBranchStatus()} />}
    {confirmBranchEdit && <ConfirmationModal title={`${confirmBranchEdit.nextStatus === "Inactive" ? "Nonaktifkan" : "Aktifkan"} branch?`} description={`Status branch ${confirmBranchEdit.item.name} akan diubah menjadi ${confirmBranchEdit.nextStatus}.`} confirmLabel={confirmBranchEdit.nextStatus === "Inactive" ? "Nonaktifkan" : "Aktifkan"} busy={busy} onCancel={() => setConfirmBranchEdit(null)} onConfirm={() => void confirmBranchEditStatus()} />}
    {qrValue && <div className="admin-modal-backdrop" role="presentation" onClick={()=>setQrValue("")}><section className="admin-modal branch-qr-modal" role="dialog" aria-modal="true" aria-label={`QR permanen ${qrBranch}`} onClick={event=>event.stopPropagation()}><div className="admin-modal-head"><h2>QR permanen · {qrBranch}</h2><button type="button" className="admin-icon-button" onClick={()=>setQrValue("")} aria-label="Tutup QR">×</button></div><QRGraphic value={qrValue}/><code>{qrValue}</code><p>QR ini tetap berlaku saat koordinat atau radius diperbarui.</p><div className="admin-modal-actions"><button className="btn" type="button" onClick={()=>window.print()}>Cetak</button><button className="btn primary" type="button" onClick={()=>setQrValue("")}>Tutup</button></div></section></div>}
  </>;
}
