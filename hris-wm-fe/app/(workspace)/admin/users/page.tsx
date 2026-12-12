"use client";

import { FormEvent, useEffect, useState } from "react";
import { ActionButton, AdminIcon, ConfirmationModal, EmptyState, LoadingState, PendingButton, StatusBadge } from "@/components/admin-ui";
import { PageBanner } from "@/components/workspace";
import { api, type AdminUser } from "@/lib/api";
import { useToast } from "@/components/toast";
import { UserManagementTabs } from "@/components/user-management-tabs";

type Role = { key: string; name: string; assignable: boolean; systemDefault: boolean };
type Branch = { id: string; name: string; code: string; status: string };
type UserList = { items: AdminUser[]; pagination: { totalItems: number; totalPages: number } };

export default function UsersPage() {
  const [result, setResult] = useState<UserList | null>(null);
  const [roles, setRoles] = useState<Role[]>([]);
  const [branches, setBranches] = useState<Branch[]>([]);
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);
  const toast = useToast();
  const [editing, setEditing] = useState<AdminUser | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [confirmUser, setConfirmUser] = useState<AdminUser | null>(null);

  async function load(query = q, currentPage = page) { try { setResult(await api<UserList>(`admin/users?q=${encodeURIComponent(query)}&page=${currentPage}&limit=25`)); } catch (e) { toast((e as Error).message); } }
  useEffect(() => { load(); api<Role[]>("admin/roles").then(setRoles).catch(() => undefined); api<Branch[]>("branches").then(setBranches).catch(() => undefined); }, [page]);
  useEffect(() => { const timer=setTimeout(()=>{setPage(1);void load(q,1)},250);return()=>clearTimeout(timer) }, [q]);

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault(); setBusy(true); const form = new FormData(e.currentTarget);
    try { const selectedRoles = form.getAll("roles").map(String); const profile = { name: String(form.get("name") || ""), email: String(form.get("email") || ""), department: String(form.get("department") || ""), branchId: String(form.get("branchId") || "") || null, status: String(form.get("status") || "Active") }; if (editing) { await api(`admin/users/${editing.id}`, "PATCH", profile); await api(`admin/users/${editing.id}/roles`, "PUT", { roles: selectedRoles }); } else await api("admin/users", "POST", { ...profile, roles: selectedRoles }); setShowForm(false); setEditing(null); toast(editing ? "User berhasil diperbarui." : "User berhasil dibuat.", "success"); await load(); } catch (err) { toast((err as Error).message); } finally { setBusy(false); }
  }
  async function toggle(user: AdminUser) { setConfirmUser(user); }
  async function confirmToggle() { if (!confirmUser) return; const user = confirmUser; setBusy(true); try { await api(`admin/users/${user.id}/${user.status === "Active" ? "deactivate" : "activate"}`, "POST", {}); setConfirmUser(null); toast(`User berhasil ${user.status === "Active" ? "dinonaktifkan" : "diaktifkan"}.`, "success"); await load(); } catch (e) { toast((e as Error).message); } finally { setBusy(false); } }

  return <>
    <PageBanner eyebrow="ADMINISTRASI" title="Manajemen User" description="Kelola akun, status akses, dan role pengguna People Space." action={<button className="btn primary" type="button" onClick={() => { setEditing(null); setShowForm(true); }}><AdminIcon name="users" /> Tambah user</button>} />
    <UserManagementTabs />
    <section className="panel admin-user-panel">
      <div className="list-toolbar"><div><h2>Semua user</h2><p>{result?.pagination.totalItems ?? "—"} akun terdaftar</p></div><div className="admin-user-search"><input aria-label="Cari user" placeholder="Cari nama atau email" value={q} onChange={e => setQ(e.target.value)} /><button className="btn" type="button" onClick={()=>{setQ("");setPage(1)}}>Atur ulang</button></div></div>
      {!result ? <LoadingState label="Memuat daftar user…" /> : result.items.length === 0 ? <EmptyState title="Belum ada user">Coba ubah pencarian atau tambahkan user baru.</EmptyState> : <div className="table-scroll"><table><thead><tr><th>Nama</th><th>Email</th><th>Department</th><th>Branch</th><th>Assigned Roles</th><th>Account Status</th><th>Action</th></tr></thead><tbody>{result.items.map(user => <tr key={user.id}><td><strong>{user.name}</strong>{user.systemManaged && <small className="admin-user-note">System managed</small>}</td><td>{user.email}</td><td>{user.department || "—"}</td><td>{user.branchName || "—"}</td><td>{user.roles.join(", ") || "employee"}</td><td><StatusBadge active={user.status === "Active"} on="Aktif" off="Nonaktif" /></td><td><div className="admin-user-actions"><ActionButton variant="edit" type="button" onClick={() => { setEditing(user); setShowForm(true); }}>Edit</ActionButton>{!user.systemManaged && <ActionButton variant={user.status === "Active" ? "deactivate" : "activate"} type="button" onClick={() => toggle(user)}>{user.status === "Active" ? "Nonaktifkan" : "Aktifkan"}</ActionButton>}</div></td></tr>)}</tbody></table></div>}
      {result && result.pagination.totalPages > 1 && <div className="admin-pagination"><button className="btn" disabled={page <= 1} onClick={() => setPage(page - 1)}>Sebelumnya</button><span>Halaman {page} dari {result.pagination.totalPages}</span><button className="btn" disabled={page >= result.pagination.totalPages} onClick={() => setPage(page + 1)}>Berikutnya</button></div>}
    </section>
    {showForm && <div className="admin-modal-backdrop"><section className="admin-modal" role="dialog" aria-modal="true" aria-labelledby="user-form-title"><div className="admin-modal-head"><div><p className="eyebrow">USER MANAGEMENT</p><h2 id="user-form-title">{editing ? "Edit user" : "Tambah user"}</h2></div><button className="admin-icon-button" type="button" aria-label="Tutup" onClick={() => setShowForm(false)}><AdminIcon name="close" /></button></div><form className="admin-user-form" onSubmit={submit}><label>Nama lengkap<input name="name" required defaultValue={editing?.name ?? ""} /></label><label>Email perusahaan<input name="email" type="email" required defaultValue={editing?.email ?? ""} /></label><label>Department<input name="department" defaultValue={editing?.department ?? ""} /></label><label>Branch<select name="branchId" defaultValue={editing?.branchId ?? ""}><option value="">Tanpa branch</option>{branches.filter(b => b.status === "Active" || b.id === editing?.branchId).map(b => <option key={b.id} value={b.id}>{b.name} ({b.code})</option>)}</select></label><label>Status<select name="status" defaultValue={editing?.status ?? "Active"}><option value="Active">Active</option><option value="Inactive">Inactive</option></select></label><fieldset className="admin-role-picker"><legend>Peran</legend><label><input type="checkbox" name="roles" value="employee" defaultChecked disabled /> Employee <small>(baseline wajib)</small></label>{roles.filter(r => r.assignable && r.key !== "employee").map(r => <label key={r.key}><input type="checkbox" name="roles" value={r.key} defaultChecked={editing?.roles.includes(r.key)} disabled={Boolean(editing?.systemManaged)} /> {r.name}</label>)}</fieldset><div className="admin-modal-actions"><button className="btn" type="button" onClick={() => setShowForm(false)}>Batal</button><PendingButton className="btn primary" type="submit" busy={busy}>Simpan user</PendingButton></div></form></section></div>}
    {confirmUser && <ConfirmationModal title={`${confirmUser.status === "Active" ? "Nonaktifkan" : "Aktifkan"} user?`} description={`Status akun ${confirmUser.name} akan diubah.${confirmUser.status === "Active" ? " Session aktif user akan dicabut." : " User dapat login kembali."}`} confirmLabel={confirmUser.status === "Active" ? "Nonaktifkan" : "Aktifkan"} busy={busy} onCancel={() => setConfirmUser(null)} onConfirm={() => void confirmToggle()} />}
  </>;
}
