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
type UserSummary = { total: number; active: number };
type EligibleEmployee = { id:string; name:string; email:string; department:string; branchId:string|null };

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
  const [eligible,setEligible]=useState<EligibleEmployee[]>([]);
  const [employeeQuery,setEmployeeQuery]=useState("");
  const [employeeId,setEmployeeId]=useState("");
  const [employeePickerOpen,setEmployeePickerOpen]=useState(false);
  const [employeesWithoutAccount,setEmployeesWithoutAccount]=useState(0);
  const [pendingSave,setPendingSave]=useState<{user:AdminUser;status:string;roles:string[]}|null>(null);
  const [userSummary,setUserSummary]=useState<UserSummary|null>(null);

  async function load(query = q, currentPage = page) { try { const data=await api<UserList>(`admin/users?q=${encodeURIComponent(query)}&page=${currentPage}&limit=25`);setResult(data)} catch (e) { toast((e as Error).message); } }
  async function loadEmployeeCount(){try{const result=await api<{count:number}>("admin/users/eligible-employees?countOnly=true");setEmployeesWithoutAccount(result.count)}catch{setEmployeesWithoutAccount(0)}}
  useEffect(() => { load();if(page===1&&q===""){api<UserSummary>("admin/users?summary=true").then(setUserSummary).catch(()=>undefined);loadEmployeeCount();api<Role[]>("admin/roles").then(setRoles).catch(() => undefined);api<Branch[]>("branches").then(setBranches).catch(() => undefined)} }, [page]);
  useEffect(()=>{if(q===""){void load(q,1)}},[q]);
  useEffect(() => { const timer=setTimeout(()=>{setPage(1);void load(q,1)},250);return()=>clearTimeout(timer) }, [q]);
  useEffect(()=>{if(!showForm||editing)return;let cancelled=false;const timer=setTimeout(()=>{api<EligibleEmployee[]>(`admin/users/eligible-employees?q=${encodeURIComponent(employeeQuery)}`).then(items=>{if(!cancelled)setEligible(items)}).catch(error=>{if(!cancelled)toast((error as Error).message)})},250);return()=>{cancelled=true;clearTimeout(timer)}},[showForm,editing,employeeQuery,toast]);

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault(); if(!editing&&!employeeId){toast("Pilih karyawan dari daftar hasil pencarian.");setEmployeePickerOpen(true);return} const form = new FormData(e.currentTarget);const selectedRoles = form.getAll("roles").map(String);if(editing){setPendingSave({user:editing,status:String(form.get("status")||editing.status),roles:selectedRoles});return}setBusy(true);
    try {const result=await api<{activationStatus:string}>("admin/users","POST",{employeeId,roles:selectedRoles});toast(result.activationStatus==="sent"?"User dibuat. Password sementara sudah dikirim ke email perusahaan.":"User dibuat, tetapi email belum terkirim. Akun masih nonaktif; gunakan Kirim ulang aktivasi.",result.activationStatus==="sent"?"success":undefined);setShowForm(false);setEmployeeId("");await load();await loadEmployeeCount()}catch(err){toast((err as Error).message)}finally{setBusy(false)}
  }
  async function confirmSaveAccess(){if(!pendingSave)return;const {user,status,roles:selectedRoles}=pendingSave;setBusy(true);try{if(status!==user.status){await api(`admin/users/${user.id}/${status==="Active"?"activate":"deactivate"}`,"POST",{})}await api(`admin/users/${user.id}/roles`,"PUT",{roles:selectedRoles});setPendingSave(null);setShowForm(false);setEditing(null);toast("Akses user berhasil diperbarui.","success");await load()}catch(error){toast((error as Error).message)}finally{setBusy(false)}}
  async function resend(user:AdminUser){setBusy(true);try{const result=await api<{activationStatus:string}>(`admin/users/${user.id}/resend-activation`,"POST",{});toast(result.activationStatus==="sent"?"Password sementara baru sudah dikirim.":"Email belum terkirim. Akun tetap nonaktif.",result.activationStatus==="sent"?"success":undefined);await load()}catch(error){toast((error as Error).message)}finally{setBusy(false)}}
  async function toggle(user: AdminUser) { setConfirmUser(user); }
  async function confirmToggle() { if (!confirmUser) return; const user = confirmUser; setBusy(true); try { await api(`admin/users/${user.id}/${user.status === "Active" ? "deactivate" : "activate"}`, "POST", {}); setConfirmUser(null); toast(`User berhasil ${user.status === "Active" ? "dinonaktifkan" : "diaktifkan"}.`, "success"); await load(); } catch (e) { toast((e as Error).message); } finally { setBusy(false); } }

  return <>
    <PageBanner eyebrow="ADMINISTRASI" title="Manajemen User" description="Kelola akun, status akses, dan role pengguna People Space." action={<button className="btn primary" type="button" onClick={() => { setEditing(null); setEmployeeId(""); setEmployeeQuery(""); setShowForm(true); }}><AdminIcon name="users" /> Tambah user</button>} />
    <UserManagementTabs />
    <section className="panel admin-user-panel">
      <div className="stats user-account-stats"><div className="stat"><small>Total User Accounts</small><strong className="num">{userSummary?.total ?? "—"}</strong><span className="foot">Akun terdaftar</span></div><div className="stat"><small>Active Accounts</small><strong className="num">{userSummary?.active ?? "—"}</strong><span className="foot">Status akun aktif</span></div><div className="stat"><small>Employees without Account</small><strong className="num">{employeesWithoutAccount}</strong><span className="foot">Karyawan aktif belum memiliki akses</span></div></div>
      <div className="list-toolbar"><div><h2>Semua user</h2><p>{result?.pagination.totalItems ?? "—"} akun terdaftar</p></div><div className="admin-user-search"><input aria-label="Cari user" placeholder="Cari nama atau email" value={q} onChange={e => setQ(e.target.value)} /><button className="btn" type="button" onClick={()=>{setQ("");setPage(1)}}>Atur ulang</button></div></div>
      {!result ? <LoadingState label="Memuat daftar user…" /> : result.items.length === 0 ? <EmptyState title="Belum ada user">Coba ubah pencarian atau tambahkan user baru.</EmptyState> : <div className="table-scroll"><table><thead><tr><th>Nama</th><th>Email</th><th>Department</th><th>Branch</th><th>Assigned Roles</th><th>Account Status</th><th>Aktivasi</th><th>Action</th></tr></thead><tbody>{result.items.map(user => <tr key={user.id}><td><strong>{user.name}</strong>{user.systemManaged && <small className="admin-user-note">System managed</small>}</td><td>{user.email}</td><td>{user.department || "—"}</td><td>{user.branchName || "—"}</td><td>{user.roles.join(", ") || "employee"}</td><td><StatusBadge active={user.status === "Active"} on="Aktif" off="Nonaktif" /></td><td>{user.activationStatus==="sent"?"Menunggu password baru":user.activationStatus==="failed"?"Email gagal":user.activationStatus==="pending"?"Menunggu pengiriman":"Selesai"}</td><td><div className="admin-user-actions">{!user.systemManaged&&<button className="btn sm" type="button" onClick={() => { setEditing(user); setShowForm(true); }}>Kelola akses</button>}{!user.systemManaged && user.activationStatus!=="complete"&&user.activationStatus&& <button className="btn sm" type="button" disabled={busy} onClick={()=>void resend(user)}>Reset password</button>}</div></td></tr>)}</tbody></table></div>}
      {result && result.pagination.totalPages > 1 && <div className="admin-pagination"><button className="btn" disabled={page <= 1} onClick={() => setPage(page - 1)}>Sebelumnya</button><span>Halaman {page} dari {result.pagination.totalPages}</span><button className="btn" disabled={page >= result.pagination.totalPages} onClick={() => setPage(page + 1)}>Berikutnya</button></div>}
    </section>
    {showForm && <div className="admin-modal-backdrop"><section className="admin-modal" role="dialog" aria-modal="true" aria-labelledby="user-form-title"><div className="admin-modal-head"><div><p className="eyebrow">USER MANAGEMENT</p><h2 id="user-form-title">{editing ? "Kelola akses" : "Tambah user"}</h2></div><button className="admin-icon-button" type="button" aria-label="Tutup" onClick={() => setShowForm(false)}><AdminIcon name="close" /></button></div><form className="admin-user-form" onSubmit={submit}>{editing ? <><div className="user-identity-summary"><strong>{editing.name}</strong><span>{editing.email}</span><small>{editing.department || "—"} · {editing.branchName || "—"}</small><small>Identitas mengikuti Employee Directory</small></div><label>Status akun<select name="status" defaultValue={editing.status}><option value="Active">Active</option><option value="Inactive">Inactive</option></select></label></> : <><div className="employee-picker"><label htmlFor="employee-search">Cari dan pilih karyawan</label><input id="employee-search" role="combobox" aria-expanded={employeePickerOpen} aria-controls="employee-options" aria-autocomplete="list" required={!employeeId} value={employeeQuery} onFocus={()=>setEmployeePickerOpen(true)} onChange={event=>{setEmployeeQuery(event.target.value);setEmployeeId("");setEmployeePickerOpen(true)}} onKeyDown={event=>{if(event.key==="Escape")setEmployeePickerOpen(false)}} placeholder="Ketik nama, email, atau Employee ID" autoComplete="off" />{employeePickerOpen&&<div id="employee-options" className="employee-picker-options" role="listbox">{eligible.length===0?<div className="employee-picker-empty">Tidak ada karyawan yang cocok</div>:eligible.map(employee=><button type="button" role="option" aria-selected={employee.id===employeeId} key={employee.id} onClick={()=>{setEmployeeId(employee.id);setEmployeeQuery(`${employee.name} · ${employee.email}`);setEmployeePickerOpen(false)}}><strong>{employee.name}</strong><small>{employee.email} · {employee.department}</small></button>)}</div>}</div>{employeeId&&<p className="admin-user-note">Nama dan email diambil dari Employee Directory. Password sementara akan dikirim ke email perusahaan.</p>}</>}<fieldset className="admin-role-picker"><legend>Peran</legend><label><input type="checkbox" name="roles" value="employee" defaultChecked disabled /> Employee <small>(baseline wajib)</small></label>{roles.filter(r => r.assignable && r.key !== "employee").map(r => <label key={r.key}><input type="checkbox" name="roles" value={r.key} defaultChecked={editing?.roles.includes(r.key)} disabled={Boolean(editing?.systemManaged)} /> {r.name}</label>)}</fieldset><div className="admin-modal-actions"><button className="btn" type="button" onClick={() => setShowForm(false)}>Batal</button><PendingButton className="btn primary" type="submit" busy={busy}>{editing?"Simpan perubahan":"Buat user"}</PendingButton></div></form></section></div>}
    {pendingSave&&<ConfirmationModal title="Simpan perubahan akses?" description={`Status akun dan role ${pendingSave.user.name} akan diperbarui sesuai pilihan.`} confirmLabel="Simpan perubahan" busy={busy} onCancel={()=>setPendingSave(null)} onConfirm={()=>void confirmSaveAccess()} />}
    {confirmUser && <ConfirmationModal title={`${confirmUser.status === "Active" ? "Nonaktifkan" : "Aktifkan"} user?`} description={`Status akun ${confirmUser.name} akan diubah.${confirmUser.status === "Active" ? " Session aktif user akan dicabut." : " User dapat login kembali."}`} confirmLabel={confirmUser.status === "Active" ? "Nonaktifkan" : "Aktifkan"} busy={busy} onCancel={() => setConfirmUser(null)} onConfirm={() => void confirmToggle()} />}
  </>;
}
