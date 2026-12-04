"use client";

import { FormEvent, useEffect, useState } from "react";
import { AdminIcon, EmptyState, LoadingState, PendingButton, StatusBadge } from "@/components/admin-ui";
import { PageHeading } from "@/components/workspace";
import { api } from "@/lib/api";

type Master = { id: string; code: string; name: string; status: string };
type Kind = "branches" | "divisions" | "ga/damage-types";

export default function MasterDataPage() {
  const [kind, setKind] = useState<Kind>("branches");
  const [items, setItems] = useState<Master[]>([]);
  const [editing, setEditing] = useState<Master | null>(null);
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const endpoint = (next: Kind) => next === "ga/damage-types" ? "admin/ga/damage-types" : `admin/${next}`;
  async function load(next = kind) { setError(""); try { setItems(await api<Master[]>(endpoint(next))); } catch (e) { setError((e as Error).message); } }
  useEffect(() => { load(); }, [kind]);
  async function submit(event: FormEvent<HTMLFormElement>) { event.preventDefault(); setBusy(true); setError(""); const form = new FormData(event.currentTarget); const body = { code: String(form.get("code") || ""), name: String(form.get("name") || ""), status: String(form.get("status") || "Active") }; try { if (editing) await api(`${endpoint(kind)}/${editing.id}`, "PATCH", body); else await api(endpoint(kind), "POST", body); setOpen(false); setEditing(null); await load(); } catch (e) { setError((e as Error).message); } finally { setBusy(false); } }
  function openCreate() {
    setError("");
    setEditing(null);
    setOpen(true);
  }
  const title = kind === "branches" ? "Cabang" : kind === "divisions" ? "Divisi" : "Jenis Kerusakan";
  return <>
    <PageHeading eyebrow="ADMINISTRASI" title="Master Data" description="Kelola data organisasi dan referensi yang digunakan di People Space." action={<button type="button" className="btn primary" onClick={openCreate}><AdminIcon name="catalog" /> Tambah {title}</button>} />
    {error && <div className="state-panel error-panel" role="alert"><strong>Permintaan gagal</strong><p>{error}</p></div>}
    <div className="master-tabs"><button type="button" className={kind === "branches" ? "active" : ""} onClick={() => setKind("branches")}>Cabang</button><button type="button" className={kind === "divisions" ? "active" : ""} onClick={() => setKind("divisions")}>Divisi</button><button type="button" className={kind === "ga/damage-types" ? "active" : ""} onClick={() => setKind("ga/damage-types")}>Jenis Kerusakan</button></div>
    <section className="panel"><div className="list-toolbar"><div><h2>Daftar {title}</h2><p>Data inactive tidak tersedia untuk pilihan baru.</p></div></div>{!items ? <LoadingState /> : items.length === 0 ? <EmptyState title={`Belum ada ${title.toLowerCase()}`}>Tambahkan data master baru.</EmptyState> : <div className="table-scroll"><table><thead><tr><th>Code</th><th>Nama</th><th>Status</th><th>Aksi</th></tr></thead><tbody>{items.map(item => <tr key={item.id}><td>{item.code}</td><td><strong>{item.name}</strong></td><td><StatusBadge active={item.status === "Active"} on="Aktif" off="Nonaktif" /></td><td><button className="text-button" onClick={() => { setEditing(item); setOpen(true); }}>Edit</button></td></tr>)}</tbody></table></div>}</section>
    {open && <div className="admin-modal-backdrop"><section className="admin-modal" role="dialog" aria-modal="true"><div className="admin-modal-head"><div><p className="eyebrow">MASTER DATA</p><h2>{editing ? `Edit ${title}` : `Tambah ${title}`}</h2></div><button type="button" className="admin-icon-button" onClick={() => setOpen(false)}><AdminIcon name="close" /></button></div><form className="admin-user-form" onSubmit={submit}><label>Code<input name="code" required defaultValue={editing?.code ?? ""} disabled={Boolean(editing)} /></label><label>Nama<input name="name" required defaultValue={editing?.name ?? ""} /></label><label>Status<select name="status" defaultValue={editing?.status ?? "Active"}><option>Active</option><option>Inactive</option></select></label><div className="admin-modal-actions"><button className="btn" type="button" onClick={() => setOpen(false)}>Batal</button><PendingButton className="btn primary" type="submit" busy={busy}>Simpan</PendingButton></div></form></section></div>}
  </>;
}
