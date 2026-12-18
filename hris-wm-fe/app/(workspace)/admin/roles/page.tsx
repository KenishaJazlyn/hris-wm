"use client";
import { FormEvent, useEffect, useMemo, useState } from "react";
import {
  ActionButton,
  ConfirmationModal,
  EmptyState,
  LoadingState,
  PendingButton,
} from "@/components/admin-ui";
import { PageBanner } from "@/components/workspace";
import { UserManagementTabs } from "@/components/user-management-tabs";
import { useSearchParams } from "next/navigation";
import { useToast } from "@/components/toast";
import { api } from "@/lib/api";
type Role = {
  id: string;
  key: string;
  name: string;
  description: string;
  systemDefault: boolean;
  assignable: boolean;
  assignedUsers: number;
};
type Permission = { key: string; description: string };
type User = { id: string; name: string; email: string; systemManaged: boolean; roles: string[] };
function permissionAction(key: string) {
  return key.split(".").at(-1) || "";
}
function permissionActionOrder(action: string) {
  if (["view", "read", "read_own", "read_queue", "read_all", "list"].includes(action)) return 0;
  if (action === "create") return 1;
  if (["update", "edit"].includes(action)) return 2;
  if (action === "delete") return 3;
  return 4;
}
function permissionActionLabel(action: string) {
  const labels: Record<string, string> = {
    view: "View", read: "View", read_own: "View Own", read_queue: "View Queue", read_all: "View All", list: "View List",
    create: "Create", update: "Update", edit: "Edit", delete: "Delete",
  };
  return labels[action] || action.replaceAll("_", " ").replace(/\b\w/g, (letter) => letter.toUpperCase());
}
const permissionModuleMeta: Record<string, { section: string; label: string; description: string }> = {
  "directory.employees": { section: "Employee Data", label: "Employee Directory", description: "Employee records, work details, and personal information." },
  manpower: { section: "Employee Services", label: "Manpower Request", description: "Create and review workforce requests and manage their recruitment status." },
  ga: { section: "Employee Services", label: "General Affairs Request", description: "Submit and review workplace, equipment, and facility requests." },
  idp: { section: "Employee Services", label: "Individual Development Plan", description: "Submit and review employee development and training plans." },
  loan: { section: "Employee Services", label: "Employee Loan", description: "Submit and process employee loan requests." },
  legal: { section: "Employee Services", label: "Legal Request", description: "Submit and process employee legal requests." },
  referral: { section: "Employee Services", label: "Employee Referral", description: "Submit and review candidate referrals and incentives." },
  attendance: { section: "Workforce & Programs", label: "Attendance", description: "View attendance, clock in and out, and manage corrections." },
  wegrow: { section: "Workforce & Programs", label: "WeGrow", description: "Configure activities and review employee submissions." },
  system: { section: "System Administration", label: "System Settings", description: "Configure system-wide settings and access." },
  branch: { section: "System Administration", label: "Branch Management", description: "View and manage company branches." },
  user: { section: "System Administration", label: "User Management", description: "Manage user accounts and role assignments." },
  role: { section: "System Administration", label: "Role Management", description: "Create roles and manage their permissions." },
  permission: { section: "System Administration", label: "Permission Management", description: "Configure the permissions assigned to roles." },
  audit: { section: "System Administration", label: "Audit Trail", description: "View and export administrative activity." },
};
export default function RolesPage() {
  const activeTab = useSearchParams().get("tab") === "rbac" ? "rbac" : "roles";
  const toast = useToast();
  const [roles, setRoles] = useState<Role[] | null>(null),
    [permissions, setPermissions] = useState<Permission[]>([]),
    [selected, setSelected] = useState<Role | null>(null),
    [selectedKeys, setSelectedKeys] = useState<string[]>([]),
    [roleQuery, setRoleQuery] = useState(""),
    [rolePage,setRolePage]=useState(1),
    [matrixQuery, setMatrixQuery] = useState(""),
    [collapsed, setCollapsed] = useState<Record<string, boolean>>({}),
    [users, setUsers] = useState<User[] | null>(null),
    [userQuery, setUserQuery] = useState(""),
    [selectedUsers, setSelectedUsers] = useState<string[]>([]),
    [show, setShow] = useState(false),
    [showAssign, setShowAssign] = useState(false),
    [deleting, setDeleting] = useState<Role | null>(null),
    [deleteBlocked, setDeleteBlocked] = useState<{ role: Role; count: number; members: { id: string; name: string; email: string }[] } | null>(null),
    [editing, setEditing] = useState<Role | null>(null),
    [confirmAction, setConfirmAction] = useState<
      "assign" | "permissions" | null
    >(null),
    [busy, setBusy] = useState(false);
  async function load() {
    try {
      const loadedRoles = await api<Role[]>("admin/roles");
      setRoles(loadedRoles);
      setPermissions(await api<Permission[]>("admin/permissions"));
      const employee = loadedRoles.find((role) => role.key === "employee");
      if (employee) void choose(employee);
    } catch (e) {
      toast((e as Error).message);
    }
  }
  useEffect(() => {
    void load();
  }, []);
  async function choose(role: Role) {
    setSelected(role);
    try {
      const d = await api<{ permissionKeys: string[] }>(
        `admin/roles/${role.id}/permissions`,
      );
      setSelectedKeys(d.permissionKeys);
    } catch (e) {
      toast((e as Error).message);
    }
  }
  async function saveRole(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const f = new FormData(e.currentTarget),
      name = String(f.get("name") || "").trim(),
      description = String(f.get("description") || "");
    setBusy(true);
    try {
      if (editing)
        await api(`admin/roles/${editing.id}`, "PATCH", { name, description });
      else
        await api("admin/roles", "POST", {
          name,
          key: name
            .toLowerCase()
            .replace(/[^a-z0-9]+/g, "_")
            .replace(/^_|_$/g, ""),
          description,
        });
      setShow(false);
      setEditing(null);
      toast(
        editing ? "Role berhasil diperbarui." : "Role berhasil dibuat.",
        "success",
      );
      await load();
    } catch (e) {
      toast((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function openAssign(role: Role) {
    setSelected(role);
    setShowAssign(true);
    setUsers(null);
    setUserQuery("");
    try {
      const d = await api<{ items: User[] }>("admin/users?limit=100&q=");
      const available = d.items.filter((u) => !u.systemManaged);
      setUsers(available);
      setSelectedUsers(available.filter((u) => u.roles.includes(role.key)).map((u) => u.id));
    } catch (e) {
      setUsers([]);
      toast((e as Error).message);
    }
  }
  async function searchAssignUsers() {
    setUsers(null);
    try {
      const d = await api<{ items: User[] }>(`admin/users?limit=100&q=${encodeURIComponent(userQuery.trim())}`);
      setUsers(d.items.filter((u) => !u.systemManaged));
    } catch (e) {
      setUsers([]);
      toast((e as Error).message);
    }
  }
  async function confirmAssign() {
    if (!selected) return;
    setBusy(true);
    try {
      await api(`admin/roles/${selected.id}/assign`, "POST", {
        userIds: selectedUsers,
      });
      setConfirmAction(null);
      setShowAssign(false);
      setSelectedUsers([]);
      toast("Role berhasil di-assign ke user terpilih.", "success");
    } catch (e) {
      toast((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function confirmPermissions() {
    if (!selected) return;
    setBusy(true);
    try {
      await api(`admin/roles/${selected.id}/permissions`, "PUT", {
        permissionKeys: selectedKeys,
      });
      setConfirmAction(null);
      toast("Permission berhasil disimpan.", "success");
    } catch (e) {
      toast((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function confirmDelete() {
    if (!deleting) return;
    setBusy(true);
    try {
      await api(`admin/roles/${deleting.id}`, "DELETE");
      const removed = deleting;
      setDeleting(null);
      setDeleteBlocked(null);
      if (selected?.id === removed.id) { setSelected(null); setSelectedKeys([]); }
      toast(`Role ${removed.name} berhasil dihapus.`, "success");
      await load();
    } catch (e) {
      const error = e as Error & { status?: number; data?: { memberCount?: number; members?: { id: string; name: string; email: string }[] } };
      if (error.status === 409 && deleting) setDeleteBlocked({ role: deleting, count: error.data?.memberCount ?? deleting.assignedUsers, members: error.data?.members ?? [] });
      else toast(error.message);
    } finally { setBusy(false); }
  }
  const visible = (roles || []).filter((r) =>
    `${r.name} ${r.description} ${r.key}`
      .toLowerCase()
      .includes(roleQuery.toLowerCase()),
  );
  const permissionMatrix = useMemo(() => {
    const rows = new Map<string, Map<string, Permission>>();
    const columns = new Set<string>();
    permissions.filter((p) => `${p.key} ${p.description}`.toLowerCase().includes(matrixQuery.toLowerCase())).forEach((permission) => {
      const parts = permission.key.split(".");
      const action = permissionAction(permission.key);
      parts.pop();
      const module = parts.join(".");
      columns.add(action);
      if (!rows.has(module)) rows.set(module, new Map());
      rows.get(module)!.set(action, permission);
    });
    const orderedColumns = Array.from(columns).sort((a, b) => {
      const orderDifference = permissionActionOrder(a) - permissionActionOrder(b);
      if (orderDifference !== 0) return orderDifference;
      return a.localeCompare(b);
    });
    return { columns: orderedColumns, rows: Array.from(rows.entries()) };
  }, [permissions, matrixQuery]);
  if (confirmAction)
    return (
      <>
        <PageBanner title="Roles & RBAC" description="" />
        <ConfirmationModal
          title={
            confirmAction === "assign"
              ? `Assign role ${selected?.name}?`
              : "Simpan permission?"
          }
          description={
            confirmAction === "assign"
              ? `Role akan diberikan ke ${selectedUsers.length} user terpilih.`
              : `Perubahan permission untuk ${selected?.name} akan langsung berlaku setelah refresh session.`
          }
          confirmLabel={
            confirmAction === "assign" ? "Assign Role" : "Simpan Permission"
          }
          busy={busy}
          onCancel={() => setConfirmAction(null)}
          onConfirm={() =>
            void (confirmAction === "assign"
              ? confirmAssign()
              : confirmPermissions())
          }
        />
      </>
    );
  return (
    <>
      <PageBanner
        title="User Management"
        description="Kelola role custom dan permission efektif pengguna."
        action={
          <button
            className="btn primary"
            onClick={() => {
              setEditing(null);
              setShow(true);
            }}
          >
            + Create Role
          </button>
        }
      />
      <div className="panel ps-tabs-card"><UserManagementTabs /></div>
      <div className={`roles-rbac-layout user-management-${activeTab}`}>
        <section className="panel roles-list-panel">
          <div className="roles-panel-heading">
            <div>
              <h2>Roles</h2>
              <p>Pilih role untuk mengatur permission.</p>
            </div>
            <span className="roles-count">{visible.length}</span>
          </div>
          <input
            className="roles-search"
            aria-label="Cari role"
            placeholder="Cari nama role..."
            value={roleQuery}
            onChange={(e) => {setRoleQuery(e.target.value);setRolePage(1)}}
          />
          {!roles ? (
            <LoadingState />
          ) : visible.length === 0 ? (
            <EmptyState title="Role tidak ditemukan" />
          ) : (
            <><div className="table-scroll"><table className="roles-table"><thead><tr><th>Roles</th><th>Description</th><th>Assigned users</th><th>Action</th></tr></thead><tbody>{visible.slice((rolePage-1)*10,rolePage*10).map(role => <tr key={role.id} className="clickable-row" tabIndex={0} onClick={()=>void choose(role)} onKeyDown={e=>{if(e.key==="Enter"||e.key===" "){e.preventDefault();void choose(role)}}}><td><strong>{role.name}</strong><br/><span className={`role-badge ${role.systemDefault ? "default" : "custom"}`}>{role.systemDefault ? "System Default" : "Custom"}</span></td><td>{role.description || "-"}</td><td>{role.assignedUsers ?? 0}</td><td><div className="role-item-actions"><button className="btn sm" type="button" onClick={e => {e.stopPropagation();void choose(role)}}>Detail</button>{role.key === "superadmin" ? <span className="muted">System managed</span> : <><button className="btn sm" type="button" onClick={e => {e.stopPropagation();void openAssign(role)}}>Assign</button>{!role.systemDefault && <><button className="btn sm" type="button" onClick={e => {e.stopPropagation();setEditing(role); setShow(true); }}>Edit</button><button className="btn sm" type="button" onClick={e => {e.stopPropagation();setDeleting(role);setDeleteBlocked(null);}}>Delete</button></>}</>}</div></td></tr>)}</tbody></table></div><div className="admin-pagination"><button className="btn" disabled={rolePage<=1} onClick={()=>setRolePage(rolePage-1)}>Sebelumnya</button><span>Halaman {rolePage} dari {Math.max(1,Math.ceil(visible.length/10))}</span><button className="btn" disabled={rolePage>=Math.ceil(visible.length/10)} onClick={()=>setRolePage(rolePage+1)}>Berikutnya</button></div></>
          )}
        </section>
        <section className="panel permission-matrix-panel">
          <div className="permission-panel-heading">
            <label className="rbac-role-select-label">Edit role<select className="rbac-role-select" value={selected?.id ?? ""} onChange={e => { const role = visible.find(item => item.id === e.target.value); if (role) void choose(role); }}><option value="">Pilih role</option>{visible.map(role => <option key={role.id} value={role.id}>{role.name}</option>)}</select></label>
            <div className="rbac-role-summary"><h2>{selected?.name || "Pilih role"}</h2>{selected && <p>{selected.description || "Tidak ada deskripsi role."}</p>}</div>
            <div className="rbac-role-actions">{selected && selected.key !== "superadmin" && <><button className="btn" type="button" disabled={selected.systemDefault} onClick={() => { setEditing(selected); setShow(true); }}>Edit details</button><button className="btn" type="button" onClick={() => void openAssign(selected)}>Assign employees</button>{!selected.systemDefault && <button className="btn" type="button" onClick={() => { setDeleting(selected); setDeleteBlocked(null); }}>Delete role</button>}</>}</div>
          </div>
          {selected && (
            <input
              className="matrix-search"
              aria-label="Cari permission"
              placeholder="Cari permission atau module..."
              value={matrixQuery}
              onChange={(e) => setMatrixQuery(e.target.value)}
            />
          )}{" "}
          {!selected ? (
            <EmptyState title="Pilih role">
              Permission role akan tampil di sini.
            </EmptyState>
          ) : permissionMatrix.rows.length === 0 ? (
            <EmptyState title="Permission tidak ditemukan" />
          ) : (
            <div className="permission-module-groups">{Object.entries(permissionMatrix.rows.reduce<Record<string, [string, Map<string, Permission>][]>>((groups, row) => {
              const [module] = row;
              const section = permissionModuleMeta[module]?.section ?? "Other Permissions";
              (groups[section] ??= []).push(row);
              return groups;
            }, {})).sort(([a], [b]) => ["Employee Data", "Employee Services", "Workforce & Programs", "System Administration", "Other Permissions"].indexOf(a) - ["Employee Data", "Employee Services", "Workforce & Programs", "System Administration", "Other Permissions"].indexOf(b)).map(([section, modules]) => <section className="permission-section" key={section}><h3>{section}</h3>{modules.map(([module, entries]) => {
              const meta = permissionModuleMeta[module] ?? { label: module.replaceAll(".", " ").replace(/\b\w/g, letter => letter.toUpperCase()), description: "Permissions for this module." };
              const modulePermissions = Array.from(entries.entries()).sort(([a], [b]) => permissionActionOrder(a) - permissionActionOrder(b) || a.localeCompare(b));
              return <article className="permission-module-card" key={module}><div className="permission-module-heading"><h4>{meta.label}</h4><p>{meta.description}</p></div><div className="permission-module-options">{modulePermissions.map(([action, permission]) => <label className="permission-option-card" key={permission.key}><input aria-label={permission.key} type="checkbox" checked={selectedKeys.includes(permission.key)} disabled={selected.systemDefault || busy} onChange={e => setSelectedKeys(keys => e.target.checked ? [...keys, permission.key] : keys.filter(key => key !== permission.key))} /><span><strong>{permissionActionLabel(action)}</strong><small>{permission.description}</small></span></label>)}</div></article>;
            })}</section>)}</div>
          )}
          {selected && <div className="rbac-matrix-footer"><button className="btn" type="button" onClick={() => void choose(selected)}>Batal</button><PendingButton className="btn primary" busy={busy} disabled={selected.systemDefault} onClick={() => setConfirmAction("permissions")}>Save Permission</PendingButton></div>}
        </section>
      </div>
      {deleting && !deleteBlocked && <ConfirmationModal title={`Hapus role ${deleting.name}?`} description={`Role custom “${deleting.name}” akan dihapus permanen dan tidak lagi tersedia untuk assignment.`} confirmLabel="Hapus Role" busy={busy} onCancel={() => setDeleting(null)} onConfirm={() => void confirmDelete()} />}
      {deleteBlocked && <div className="admin-modal-backdrop"><section className="admin-modal" role="dialog" aria-modal="true"><h2>Role masih digunakan</h2><p>Role <strong>{deleteBlocked.role.name}</strong> masih ditetapkan pada {deleteBlocked.count} akun. Lepaskan role ini dari semua akun, lalu coba hapus kembali.</p>{deleteBlocked.members.length > 0 && <ul>{deleteBlocked.members.map(member => <li key={member.id}>{member.name} · {member.email}</li>)}</ul>}<div className="admin-modal-actions"><button className="btn primary" type="button" onClick={() => { setDeleteBlocked(null); setDeleting(null); }}>Tutup</button></div></section></div>}
      {show && (
        <div className="admin-modal-backdrop">
          <section className="admin-modal" role="dialog" aria-modal="true">
            <h2>{editing ? "Edit Role" : "Create Role"}</h2>
            <form className="admin-user-form" onSubmit={saveRole}>
              <label>
                Role Name
                <input
                  name="name"
                  required
                  defaultValue={editing?.name ?? ""}
                />
              </label>
              <label>
                Description
                <textarea
                  name="description"
                  rows={4}
                  defaultValue={editing?.description ?? ""}
                />
              </label>
              <div className="admin-modal-actions">
                <button
                  className="btn"
                  type="button"
                  onClick={() => {
                    setShow(false);
                    setEditing(null);
                  }}
                >
                  Batal
                </button>
                <PendingButton className="btn primary" busy={busy}>
                  Simpan
                </PendingButton>
              </div>
            </form>
          </section>
        </div>
      )}
      {showAssign && (
        <div className="admin-modal-backdrop">
          <section className="admin-modal assign-role-modal" role="dialog" aria-modal="true">
            <div className="admin-modal-head"><div><p className="eyebrow">ROLE ASSIGNMENT</p><h2>Assign {selected?.name}</h2><p className="muted">Pilih satu atau beberapa karyawan. Branch dan department tidak membatasi assignment.</p></div><button className="admin-icon-button" type="button" aria-label="Tutup" onClick={() => setShowAssign(false)}>×</button></div>
            <form className="admin-user-search assign-user-search" onSubmit={e => { e.preventDefault(); void searchAssignUsers(); }}><input aria-label="Cari karyawan" placeholder="Cari berdasarkan nama atau email" value={userQuery} onChange={e => setUserQuery(e.target.value)} /><button className="btn" type="submit">Cari</button></form>
            <div className="admin-role-picker">
              {users === null ? <LoadingState label="Memuat karyawan…" /> : users.length === 0 ? <p className="muted assign-empty">Karyawan tidak ditemukan.</p> : users.map((u) => (
                <label key={u.id}>
                  <input
                    type="checkbox"
                    checked={selectedUsers.includes(u.id)}
                    onChange={(e) =>
                      setSelectedUsers((ids) =>
                        e.target.checked
                          ? [...ids, u.id]
                          : ids.filter((id) => id !== u.id),
                      )
                    }
                  />
                  <span><strong>{u.name}</strong><small>{u.email}</small></span>
                </label>
              ))}
            </div>
            <div className="admin-modal-actions">
              <button
                className="btn"
                type="button"
                onClick={() => setShowAssign(false)}
              >
                Batal
              </button>
              <button
                className="btn primary"
                type="button"
                disabled={!selectedUsers.length}
                onClick={() => setConfirmAction("assign")}
              >
                Assign
              </button>
            </div>
          </section>
        </div>
      )}
    </>
  );
}
