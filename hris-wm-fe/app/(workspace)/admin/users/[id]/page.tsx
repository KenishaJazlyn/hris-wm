"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { EmptyState, LoadingState, ConfirmationModal } from "@/components/admin-ui";
import { PageBanner } from "@/components/workspace";
import { api, type AdminUser } from "@/lib/api";
import { useToast } from "@/components/toast";

type Role = { key: string; name: string };

export default function UserDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [user, setUser] = useState<AdminUser | null>(null);
  const [roles, setRoles] = useState<Role[]>([]);
  const [loading, setLoading] = useState(true);
  const [confirmReset, setConfirmReset] = useState(false);
  const [resetBusy, setResetBusy] = useState(false);
  const [confirmStatus, setConfirmStatus] = useState(false);
  const [statusBusy, setStatusBusy] = useState(false);
  const toast = useToast();

  useEffect(() => {
    let cancelled = false;
    Promise.all([api<AdminUser>(`admin/users/${encodeURIComponent(id)}`), api<Role[]>("admin/roles")])
      .then(([account, availableRoles]) => {
        if (cancelled) return;
        setUser(account);
        setRoles(availableRoles);
      })
      .catch((error) => { if (!cancelled) toast((error as Error).message); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [id, toast]);

  if (loading) return <LoadingState label="Memuat detail akun…" />;
  if (!user) return <EmptyState title="Akun tidak ditemukan">Akun mungkin sudah dihapus atau tidak dapat diakses.</EmptyState>;

  const assignedRoles = user.roles.map((key) => roles.find((role) => role.key === key)?.name ?? key.replace(/[_-]+/g, " ").replace(/\b\w/g, (letter) => letter.toUpperCase()));
  async function resetPassword() {
    setResetBusy(true);
    try {
      const result = await api<{ deliveryStatus: string }>(`admin/users/${encodeURIComponent(id)}/resend-activation`, "POST", {});
      setConfirmReset(false);
      toast(result.deliveryStatus === "sent" ? "Password sementara baru sudah dikirim ke email perusahaan." : "Reset tersimpan, tetapi email belum terkirim. Coba reset ulang untuk mengirim credential baru.", result.deliveryStatus === "sent" ? "success" : undefined);
    } catch (error) { toast((error as Error).message); }
    finally { setResetBusy(false); }
  }
  async function changeStatus() {
    if (!user) return;
    const nextStatus = user.status === "Active" ? "Inactive" : "Active";
    setStatusBusy(true);
    try {
      const updated = await api<AdminUser>(`admin/users/${encodeURIComponent(id)}/${nextStatus === "Active" ? "activate" : "deactivate"}`, "POST", {});
      setUser(updated);
      setConfirmStatus(false);
      toast(`Akun berhasil ${nextStatus === "Active" ? "diaktifkan" : "dinonaktifkan"}.`, "success");
    } catch (error) { toast((error as Error).message); }
    finally { setStatusBusy(false); }
  }
  return <div className="user-detail-page">
    <PageBanner eyebrow="USER MANAGEMENT" title={user.employeeName || user.name} description="Detail akun CMS dan akses pengguna." action={<div className="user-detail-actions"><button className="btn" type="button" disabled={user.systemManaged || (user.status !== "Active" && !!user.employeeId && user.employmentStatus !== "Active")} onClick={() => setConfirmStatus(true)}>{user.status === "Active" ? "Deactivate User" : "Activate User"}</button><button className="btn" type="button" disabled={user.systemManaged} onClick={() => setConfirmReset(true)}>Reset Password</button><Link className="btn" href="/admin/users">Kembali ke User List</Link></div>} />
    <section className="panel user-detail-panel">
      <div className="user-detail-heading"><div><p className="eyebrow">ACCOUNT DETAILS</p><h2>{user.employeeName || user.name}</h2><p>{user.employeeCode || "Employee belum tertaut"}</p></div><span className="idp-status-badge" data-tone={user.status === "Active" ? "success" : "danger"}>{user.status === "Active" ? "Active" : "Inactive"}</span></div>
      <div className="user-detail-grid">
        <article><small>CMS Account / Email</small><strong>{user.email}</strong></article>
        <article><small>Linked Employee</small>{user.employeeId ? <Link href={`/directory/${user.employeeId}`}>{user.employeeName || user.name}{user.employeeCode ? ` · ${user.employeeCode}` : ""}</Link> : <strong>Belum tertaut</strong>}</article>
        <article><small>Account Status</small><strong>{user.status}</strong></article>
        <article><small>Account Type</small><strong>{user.systemManaged ? "System managed" : "Employee account"}</strong></article>
        {user.employeeId && <article><small>Employment Status</small><strong>{user.employmentStatus || "Unknown"}</strong></article>}
      </div>
      <div className="user-detail-roles"><h3>Assigned Roles</h3>{assignedRoles.length ? <div className="user-detail-role-list">{assignedRoles.map((role, index) => <span className="idp-status-badge" data-tone="info" key={`${user.roles[index]}-${role}`}>{role}</span>)}</div> : <p className="muted">Belum ada role yang ditetapkan.</p>}</div>
    </section>
    {confirmReset && <ConfirmationModal title="Reset password akun?" description={`Password sementara baru akan dibuat untuk ${user.employeeName || user.name} dan dikirim ke ${user.email}. Jika pengiriman gagal, reset tetap berlaku dan Anda dapat mengulangi reset untuk mengirim credential baru.`} confirmLabel="Reset Password" busy={resetBusy} onCancel={() => setConfirmReset(false)} onConfirm={() => void resetPassword()} />}
    {confirmStatus && <ConfirmationModal title={`${user.status === "Active" ? "Nonaktifkan" : "Aktifkan"} akun?`} description={user.status === "Active" ? `Akun ${user.employeeName || user.name} akan dinonaktifkan dan semua sesi aktifnya dicabut.` : `Akun ${user.employeeName || user.name} akan diaktifkan sehingga pengguna dapat login kembali. Pastikan status employee Active.`} confirmLabel={user.status === "Active" ? "Deactivate User" : "Activate User"} busy={statusBusy} onCancel={() => setConfirmStatus(false)} onConfirm={() => void changeStatus()} />}
  </div>;
}
