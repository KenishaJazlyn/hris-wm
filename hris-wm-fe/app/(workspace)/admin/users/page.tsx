"use client";

import { FormEvent, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { createPortal } from "react-dom";
import { useRouter } from "next/navigation";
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
function roleLabel(key:string){return key.split(/[_\s-]+/).filter(Boolean).map(part=>part.charAt(0).toUpperCase()+part.slice(1)).join(" ")}

export default function UsersPage() {
  const router=useRouter();
  const [result, setResult] = useState<UserList | null>(null);
  const [roles, setRoles] = useState<Role[]>([]);
  const [branches, setBranches] = useState<Branch[]>([]);
  const [q, setQ] = useState("");
  const [roleFilter,setRoleFilter]=useState("");
  const [statusFilter,setStatusFilter]=useState("");
  const [page, setPage] = useState(1);
  const toast = useToast();
  const [editing, setEditing] = useState<AdminUser | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [confirmUser, setConfirmUser] = useState<AdminUser | null>(null);
  const [resetUser, setResetUser] = useState<AdminUser | null>(null);
  const [resetBusy, setResetBusy] = useState(false);
  const [eligible,setEligible]=useState<EligibleEmployee[]>([]);
  const [employeeQuery,setEmployeeQuery]=useState("");
  const [employeeId,setEmployeeId]=useState("");
  const [employeePickerOpen,setEmployeePickerOpen]=useState(false);
  const [employeesWithoutAccount,setEmployeesWithoutAccount]=useState(0);
  const [pendingSave,setPendingSave]=useState<{user:AdminUser;status:string;roles:string[]}|null>(null);
  const [userSummary,setUserSummary]=useState<UserSummary|null>(null);
  const [openMenu,setOpenMenu]=useState<string|null>(null);
  const [menuPosition,setMenuPosition]=useState<{top:number;left:number}|null>(null);
  const requestSeqRef = useRef(0);

  async function load(query = q, currentPage = page, selectedRole=roleFilter, selectedStatus=statusFilter) {
    const seq = ++requestSeqRef.current;
    try {
      const params=new URLSearchParams({q:query,page:String(currentPage),limit:"25"});
      if(selectedRole)params.set("role",selectedRole);
      if(selectedStatus)params.set("status",selectedStatus);
      const data=await api<UserList>(`admin/users?${params}`);
      if (seq !== requestSeqRef.current) return;
      setResult(data);
    } catch (e) {
      if (seq !== requestSeqRef.current) return;
      toast((e as Error).message);
    }
  }
  async function loadEmployeeCount(){try{const result=await api<{count:number}>("admin/users/eligible-employees?countOnly=true");setEmployeesWithoutAccount(result.count)}catch{setEmployeesWithoutAccount(0)}}
  useEffect(() => {
    api<UserSummary>("admin/users?summary=true").then(setUserSummary).catch(()=>undefined);
    loadEmployeeCount();
    api<Role[]>("admin/roles").then(setRoles).catch(() => undefined);
    api<Branch[]>("branches").then(setBranches).catch(() => undefined);
  }, []);
  useEffect(() => {
    const timer = setTimeout(() => { void load(q, page, roleFilter, statusFilter); }, 250);
    return () => clearTimeout(timer);
  }, [q, roleFilter, statusFilter, page]);
  useEffect(()=>{if(!showForm||editing)return;let cancelled=false;const timer=setTimeout(()=>{api<EligibleEmployee[]>(`admin/users/eligible-employees?q=${encodeURIComponent(employeeQuery)}`).then(items=>{if(!cancelled)setEligible(items)}).catch(error=>{if(!cancelled)toast((error as Error).message)})},250);return()=>{cancelled=true;clearTimeout(timer)}},[showForm,editing,employeeQuery,toast]);

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault(); if(!editing&&!employeeId){toast("Pilih karyawan dari daftar hasil pencarian.");setEmployeePickerOpen(true);return} const form = new FormData(e.currentTarget);const selectedRoles = form.getAll("roles").map(String);if(editing){setPendingSave({user:editing,status:String(form.get("status")||editing.status),roles:selectedRoles});return}setBusy(true);
    try {const result=await api<{activationStatus:string}>("admin/users","POST",{employeeId,roles:selectedRoles});toast(result.activationStatus==="sent"?"User dibuat. Password sementara sudah dikirim ke email perusahaan.":"User dibuat, tetapi email belum terkirim. Akun masih nonaktif; gunakan Kirim ulang aktivasi.",result.activationStatus==="sent"?"success":undefined);setShowForm(false);setEmployeeId("");await load();await loadEmployeeCount()}catch(err){toast((err as Error).message)}finally{setBusy(false)}
  }
  async function confirmSaveAccess(){if(!pendingSave)return;const {user,status,roles:selectedRoles}=pendingSave;setBusy(true);try{if(status!==user.status){await api(`admin/users/${user.id}/${status==="Active"?"activate":"deactivate"}`,"POST",{})}await api(`admin/users/${user.id}/roles`,"PUT",{roles:selectedRoles});setPendingSave(null);setShowForm(false);setEditing(null);toast("Akses user berhasil diperbarui.","success");await load()}catch(error){toast((error as Error).message)}finally{setBusy(false)}}
  async function resend(user:AdminUser){setResetBusy(true);try{const result=await api<{deliveryStatus:string}>(`admin/users/${user.id}/resend-activation`,"POST",{});setResetUser(null);toast(result.deliveryStatus==="sent"?"Password sementara baru sudah dikirim ke email perusahaan.":"Reset berlaku, tetapi email belum terkirim. Reset ulang untuk mengirim credential baru.",result.deliveryStatus==="sent"?"success":undefined);await load()}catch(error){toast((error as Error).message)}finally{setResetBusy(false)}}
  async function toggle(user: AdminUser) { setConfirmUser(user); }
  async function confirmToggle() { if (!confirmUser) return; const user = confirmUser; setBusy(true); try { await api(`admin/users/${user.id}/${user.status === "Active" ? "deactivate" : "activate"}`, "POST", {}); setConfirmUser(null); toast(`User berhasil ${user.status === "Active" ? "dinonaktifkan" : "diaktifkan"}.`, "success"); await load(); } catch (e) { toast((e as Error).message); } finally { setBusy(false); } }

  return <>
    <PageBanner eyebrow="ADMINISTRASI" title="User Management" description="Kelola akun, status akses, dan role pengguna People Space." action={<button className="btn primary" type="button" onClick={() => { setEditing(null); setEmployeeId(""); setEmployeeQuery(""); setShowForm(true); }}><AdminIcon name="users" /> Add User</button>} />
    <div className="panel ps-tabs-card"><UserManagementTabs /></div>
    <div className="stats user-account-stats"><div className="stat"><small>Total User Accounts</small><strong className="num">{userSummary?.total ?? "—"}</strong><span className="foot">Akun terdaftar</span></div><div className="stat"><small>Active Accounts</small><strong className="num">{userSummary?.active ?? "—"}</strong><span className="foot">Status akun aktif</span></div><div className="stat"><small>Employees without Account</small><strong className="num">{employeesWithoutAccount}</strong><span className="foot">Karyawan aktif belum memiliki akses</span></div></div>
    <div className="panel ps-filter-card">
      <input className="ps-search-input" aria-label="Cari user" placeholder="Cari nama atau email..." value={q} onChange={e => { setQ(e.target.value); setPage(1); }} />
      <select aria-label="Filter role" value={roleFilter} onChange={event=>{setRoleFilter(event.target.value);setPage(1)}}><option value="">Semua role</option>{roles.map(role=><option key={role.key} value={role.key}>{role.name}</option>)}</select>
      <select aria-label="Filter status akun" value={statusFilter} onChange={event=>{setStatusFilter(event.target.value);setPage(1)}}><option value="">Semua status akun</option><option value="Active">Active</option><option value="Inactive">Inactive</option></select>
      <button className="btn sm" type="button" onClick={()=>{setQ("");setRoleFilter("");setStatusFilter("");setPage(1)}}>Reset</button>
    </div>
    <section className="panel ps-table-card">
      {!result ? <div style={{ padding: 20 }}><LoadingState label="Memuat daftar user…" /></div> : result.items.length === 0 ? <div style={{ padding: 20 }}><EmptyState title="Belum ada user">Coba ubah pencarian atau tambahkan user baru.</EmptyState></div> : <div className="table-scroll user-management-table-scroll"><table><thead><tr><th>Employee</th><th>CMS Account / Email</th><th>Assigned Roles</th><th>Account Status</th><th>Actions</th></tr></thead><tbody>{result.items.map(user => <tr key={user.id} className="user-row-clickable" tabIndex={0} aria-label={`Detail akun ${user.employeeName || user.name}`} onClick={event=>{if((event.target as HTMLElement).closest("a,button"))return;router.push(`/admin/users/${user.id}`)}} onKeyDown={event=>{if(event.target===event.currentTarget&&(event.key==="Enter"||event.key===" ")){event.preventDefault();router.push(`/admin/users/${user.id}`)}}}><td className="user-name-email"><Link className="user-employee-link" href={`/admin/users/${user.id}`}><strong>{user.employeeName || user.name}</strong></Link><small>{user.employeeCode || "Employee"}</small></td><td className="user-name-email"><Link className="user-account-link" href={`/admin/users/${user.id}`}>{user.email}</Link><small>{user.systemManaged ? "System account" : "CMS Account"}</small></td><td><div style={{ display: "flex", flexWrap: "wrap", gap: 6 }}>{(user.roles.length > 0 ? user.roles : ["employee"]).map(key => <span key={key} className="idp-status-badge user-account-badge" data-tone="neutral">{roles.find(role => role.key === key)?.name ?? roleLabel(key)}</span>)}</div></td><td><span className="idp-status-badge user-account-badge" data-tone={user.status === "Active" ? "success" : "danger"}>{user.status === "Active" ? "Active" : "Inactive"}</span></td><td><div className="user-actions-menu"><button className="user-actions-trigger" type="button" aria-label={`Aksi untuk ${user.name}`} aria-haspopup="menu" aria-expanded={openMenu===user.id} onClick={event=>{if(openMenu===user.id){setOpenMenu(null);return}const rect=event.currentTarget.getBoundingClientRect();const height=260;const topbarBottom=document.querySelector(".admin-topbar")?.getBoundingClientRect().bottom??0;const below=rect.bottom+6;const above=rect.top-height-6;setMenuPosition({top:window.innerHeight-below>=height?below:above>=topbarBottom+8?above:Math.max(topbarBottom+8,Math.min(below,window.innerHeight-height-8)),left:Math.max(8,Math.min(rect.right-200,window.innerWidth-208))});setOpenMenu(user.id)}}><AdminIcon name="more" /></button>{openMenu===user.id&&<>{menuPosition&&createPortal(<><button className="user-menu-dismiss" aria-label="Tutup menu" tabIndex={-1} onClick={()=>setOpenMenu(null)} /><div className="user-actions-popover user-actions-popover-portal" role="menu" style={{top:menuPosition.top,left:menuPosition.left}}><Link role="menuitem" href={`/admin/users/${user.id}`} onClick={()=>setOpenMenu(null)}>View Details</Link><button role="menuitem" type="button" disabled={user.systemManaged} onClick={()=>{setOpenMenu(null);if(!user.systemManaged){setEditing(user);setShowForm(true)}}}>Manage Access</button><button role="menuitem" type="button" disabled={user.systemManaged} onClick={()=>{setOpenMenu(null);if(!user.systemManaged)setResetUser(user)}}>Reset Password</button><button role="menuitem" type="button" disabled={user.systemManaged||user.status==="Active"} onClick={()=>{setOpenMenu(null);if(!user.systemManaged&&user.status!=="Active")void toggle(user)}}>Activate Account</button><button role="menuitem" type="button" disabled={user.systemManaged||user.status!=="Active"} onClick={()=>{setOpenMenu(null);if(!user.systemManaged&&user.status==="Active")void toggle(user)}}>Deactivate Account</button></div></>,document.body)}</>}</div></td></tr>)}</tbody></table></div>}
      {result && <div className="ps-table-footer"><span>Menampilkan {result.items.length} dari {result.pagination.totalItems} akun terdaftar</span>{result.pagination.totalPages > 1 && <div className="admin-pagination" style={{ marginTop: 0 }}><button className="btn" disabled={page <= 1} onClick={() => setPage(page - 1)}>Sebelumnya</button><span>Halaman {page} dari {result.pagination.totalPages}</span><button className="btn" disabled={page >= result.pagination.totalPages} onClick={() => setPage(page + 1)}>Berikutnya</button></div>}</div>}
    </section>
    {showForm && <div className="admin-modal-backdrop"><section className="admin-modal user-access-modal" role="dialog" aria-modal="true" aria-labelledby="user-form-title"><div className="admin-modal-head"><div><p className="eyebrow">USER MANAGEMENT</p><h2 id="user-form-title">{editing ? "Manage Access" : "Add User"}</h2></div><button className="admin-icon-button" type="button" aria-label="Tutup" onClick={() => setShowForm(false)}><AdminIcon name="close" /></button></div><form className="admin-user-form" onSubmit={submit}>{editing ? <><div className="user-identity-summary"><strong>{editing.name}</strong><span>{editing.email}</span><small>{editing.department || "—"} · {editing.branchName || "—"}</small><small>Identitas mengikuti Employee Directory</small></div><label>Status akun<select name="status" defaultValue={editing.status}><option value="Active">Active</option><option value="Inactive">Inactive</option></select></label></> : <><div className="employee-picker"><label htmlFor="employee-search">Cari dan pilih karyawan</label><input id="employee-search" role="combobox" aria-expanded={employeePickerOpen} aria-controls="employee-options" aria-autocomplete="list" required={!employeeId} value={employeeQuery} onFocus={()=>setEmployeePickerOpen(true)} onChange={event=>{setEmployeeQuery(event.target.value);setEmployeeId("");setEmployeePickerOpen(true)}} onKeyDown={event=>{if(event.key==="Escape")setEmployeePickerOpen(false)}} placeholder="Ketik nama, email, atau Employee ID" autoComplete="off" />{employeePickerOpen&&<div id="employee-options" className="employee-picker-options" role="listbox">{eligible.length===0?<div className="employee-picker-empty">Tidak ada karyawan yang cocok</div>:eligible.map(employee=><button type="button" role="option" aria-selected={employee.id===employeeId} key={employee.id} onClick={()=>{setEmployeeId(employee.id);setEmployeeQuery(`${employee.name} · ${employee.email}`);setEmployeePickerOpen(false)}}><strong>{employee.name}</strong><small>{employee.email} · {employee.department}</small></button>)}</div>}</div>{employeeId&&<p className="admin-user-note">Nama dan email diambil dari Employee Directory. Password sementara akan dikirim ke email perusahaan.</p>}</>}<fieldset className="admin-role-picker"><legend>Roles</legend><label><input type="checkbox" checked disabled /><span>Employee</span></label>{roles.filter(r => r.assignable && r.key !== "employee").map(r => <label key={r.key}><input type="checkbox" name="roles" value={r.key} defaultChecked={editing?.roles.includes(r.key)} disabled={Boolean(editing?.systemManaged)} /><span>{r.name}</span></label>)}</fieldset><div className="admin-modal-actions"><button className="btn" type="button" onClick={() => setShowForm(false)}>Batal</button><PendingButton className="btn primary" type="submit" busy={busy}>{editing?"Simpan perubahan":"Buat user"}</PendingButton></div></form></section></div>}
    {pendingSave&&<ConfirmationModal title="Simpan perubahan akses?" description={`Status akun dan role ${pendingSave.user.name} akan diperbarui sesuai pilihan.`} confirmLabel="Simpan perubahan" busy={busy} onCancel={()=>setPendingSave(null)} onConfirm={()=>void confirmSaveAccess()} />}
    {resetUser&&<ConfirmationModal title="Reset password akun?" description={`Password sementara baru akan dibuat untuk ${resetUser.employeeName||resetUser.name} dan dikirim ke ${resetUser.email}. Jika pengiriman gagal, reset tetap berlaku; reset ulang akan membuat credential baru.`} confirmLabel="Reset Password" busy={resetBusy} onCancel={()=>setResetUser(null)} onConfirm={()=>void resend(resetUser)} />}
    {confirmUser && <ConfirmationModal title={`${confirmUser.status === "Active" ? "Nonaktifkan" : "Aktifkan"} user?`} description={`Status akun ${confirmUser.name} akan diubah.${confirmUser.status === "Active" ? " Session aktif user akan dicabut." : " User dapat login kembali."}`} confirmLabel={confirmUser.status === "Active" ? "Nonaktifkan" : "Aktifkan"} busy={busy} onCancel={() => setConfirmUser(null)} onConfirm={() => void confirmToggle()} />}
  </>;
}




