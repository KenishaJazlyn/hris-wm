"use client";

import { FormEvent, useEffect, useState } from "react";
import { AdminIcon, EmptyState, LoadingState, PendingButton, StatusBadge } from "@/components/admin-ui";
import { PageHeading } from "@/components/workspace";
import { api, type AdminUser } from "@/lib/api";

type Role = { key: string; name: string; assignable: boolean; systemDefault: boolean };
type UserList = { items: AdminUser[]; pagination: { totalItems: number; totalPages: number } };

export default function UsersPage() {
  const [result, setResult] = useState<UserList | null>(null);
  const [roles, setRoles] = useState<Role[]>([]);
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);
  const [error, setError] = useState("");
  const [editing, setEditing] = useState<AdminUser | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [busy, setBusy] = useState(false);

  async function load() { setError(""); try { setResult(await api<UserList>(`admin/users?q=${encodeURIComponent(q)}&page=${page}&limit=25`)); } catch (e) { setError((e as Error).message); } }
  useEffect(() => { load(); api<Role[]>("admin/roles").then(setRoles).catch(() => undefined); }, [page]);

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault(); setBusy(true); setError(""); const form = new FormData(e.currentTarget);
    try { const selectedRoles = form.getAll("roles").map(String); const body = { name: String(form.get("name") || ""), email: String(form.get("email") || ""), department: String(form.get("department") || ""), roles: selectedRoles }; if (editing) { await api(`admin/users/${editing.id}`, "PATCH", body); await api(`admin/users/${editing.id}/roles`, "PUT", { roles: selectedRoles }); } else await api("admin/users", "POST", body); setShowForm(false); setEditing(null); await load(); } catch (err) { setError((err as Error).message); } finally { setBusy(false); }
  }
  async function toggle(user: AdminUser) { setError(""); try { await api(`admin/users/${user.id}/${user.status === "Active" ? "deactivate" : "activate"}`, "POST", {}); await load(); } catch (e) { setError((e as Error).message); } }

  return <>
    <PageHeading eyebrow="ADMINISTRASI" title="Manajemen User" description="Kelola akun, status akses, dan role pengguna People Space." action={<button className="btn primary" type="button" onClick={() => { setEditing(null); setShowForm(true); }}><AdminIcon name="users" /> Tambah user</button>} />
    {error && <div className="state-panel error-panel" role="alert"><AdminIcon name="error" /><div><strong>Permintaan gagal</strong><p>{error}</p></div></div>}
    <section className="panel admin-user-panel">
      <div className="list-toolbar"><div><h2>Semua user</h2><p>{result?.pagination.totalItems ?? "—"} akun terdaftar</p></div><form className="admin-user-search" onSubmit={e => { e.preventDefault(); setPage(1); load(); }}><input aria-label="Cari user" placeholder="Cari nama atau email" value={q} onChange={e => setQ(e.target.value)} /><button className="btn" type="submit"><AdminIcon name="search" /> Cari</button></form></div>
      {!result ? <LoadingState label="Memuat daftar user…" /> : result.items.length === 0 ? <EmptyState title="Belum ada user">Coba ubah pencarian atau tambahkan user baru.</EmptyState> : <div className="table-scroll"><table><thead><tr><th>Nama</th><th>Email</th><th>Department</th><th>Role</th><th>Status</th><th>Aksi</th></tr></thead><tbody>{result.items.map(user => <tr key={user.id}><td><strong>{user.name}</strong>{user.systemManaged && <small className="admin-user-note">System managed</small>}</td><td>{user.email}</td><td>{user.department || "—"}</td><td>{user.roles.join(", ") || "employee"}</td><td><StatusBadge active={user.status === "Active"} on="Aktif" off="Nonaktif" /></td><td><div className="admin-user-actions"><button className="text-button" type="button" onClick={() => { setEditing(user); setShowForm(true); }}>Edit</button>{!user.systemManaged && <button className="text-button" type="button" onClick={() => toggle(user)}>{user.status === "Active" ? "Nonaktifkan" : "Aktifkan"}</button>}</div></td></tr>)}</tbody></table></div>}
      {result && result.pagination.totalPages > 1 && <div className="admin-pagination"><button className="btn" disabled={page <= 1} onClick={() => setPage(page - 1)}>Sebelumnya</button><span>Halaman {page} dari {result.pagination.totalPages}</span><button className="btn" disabled={page >= result.pagination.totalPages} onClick={() => setPage(page + 1)}>Berikutnya</button></div>}
    </section>
    {showForm && <div className="admin-modal-backdrop"><section className="admin-modal" role="dialog" aria-modal="true" aria-labelledby="user-form-title"><div className="admin-modal-head"><div><p className="eyebrow">USER MANAGEMENT</p><h2 id="user-form-title">{editing ? "Edit user" : "Tambah user"}</h2></div><button className="admin-icon-button" type="button" aria-label="Tutup" onClick={() => setShowForm(false)}><AdminIcon name="close" /></button></div><form className="admin-user-form" onSubmit={submit}><label>Nama lengkap<input name="name" required defaultValue={editing?.name ?? ""} /></label><label>Email perusahaan<input name="email" type="email" required defaultValue={editing?.email ?? ""} disabled={Boolean(editing)} /></label><label>Department<input name="department" defaultValue={editing?.department ?? ""} /></label><fieldset className="admin-role-picker"><legend>Role</legend><label><input type="checkbox" name="roles" value="employee" defaultChecked disabled /> Employee <small>(baseline wajib)</small></label>{roles.filter(r => r.assignable && r.key !== "employee").map(r => <label key={r.key}><input type="checkbox" name="roles" value={r.key} defaultChecked={editing?.roles.includes(r.key)} disabled={Boolean(editing?.systemManaged)} /> {r.name}</label>)}</fieldset><div className="admin-modal-actions"><button className="btn" type="button" onClick={() => setShowForm(false)}>Batal</button><PendingButton className="btn primary" type="submit" busy={busy}>Simpan user</PendingButton></div></form></section></div>}
  </>;
}
