"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { EmptyState, LoadingState } from "@/components/admin-ui";
import { PageBanner } from "@/components/workspace";
import { UserManagementTabs } from "@/components/user-management-tabs";
import { api, type AdminUser } from "@/lib/api";
import { useToast } from "@/components/toast";

type Role = { key: string; name: string };

export default function UserDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [user, setUser] = useState<AdminUser | null>(null);
  const [roles, setRoles] = useState<Role[]>([]);
  const [loading, setLoading] = useState(true);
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
  return <div className="user-detail-page">
    <PageBanner eyebrow="USER MANAGEMENT" title={user.employeeName || user.name} description="Detail akun CMS dan akses pengguna." action={<Link className="btn" href="/admin/users">Kembali ke User List</Link>} />
    <UserManagementTabs />
    <section className="panel user-detail-panel">
      <div className="user-detail-heading"><div><p className="eyebrow">ACCOUNT DETAILS</p><h2>{user.employeeName || user.name}</h2><p>{user.employeeCode || "Employee belum tertaut"}</p></div><span className="idp-status-badge" data-tone={user.status === "Active" ? "success" : "danger"}>{user.status === "Active" ? "Active" : "Inactive"}</span></div>
      <div className="user-detail-grid">
        <article><small>CMS Account / Email</small><strong>{user.email}</strong></article>
        <article><small>Linked Employee</small>{user.employeeId ? <Link href={`/directory/${user.employeeId}`}>{user.employeeName || user.name}{user.employeeCode ? ` · ${user.employeeCode}` : ""}</Link> : <strong>Belum tertaut</strong>}</article>
        <article><small>Account Status</small><strong>{user.status}</strong></article>
        <article><small>Account Type</small><strong>{user.systemManaged ? "System managed" : "Employee account"}</strong></article>
      </div>
      <div className="user-detail-roles"><h3>Assigned Roles</h3>{assignedRoles.length ? <div className="user-detail-role-list">{assignedRoles.map((role, index) => <span className="idp-status-badge" data-tone="info" key={`${user.roles[index]}-${role}`}>{role}</span>)}</div> : <p className="muted">Belum ada role yang ditetapkan.</p>}</div>
    </section>
  </div>;
}
