"use client";

import { FormEvent, ReactNode, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { AdminIcon, ConfirmationModal, EmptyState, LoadingState, PendingButton } from "@/components/admin-ui";
import { PageBanner } from "@/components/workspace";
import { api, downloadEmployeeExport } from "@/lib/api";
import { useToast } from "@/components/toast";
import { DirectoryImport, downloadEmployeeTemplate } from "@/components/directory-import";

type Employee = {
  id: string;
  employeeCode: string;
  fullName: string;
  email: string;
  department: string;
  branchId: string | null;
  branchName: string;
  position: string;
  employmentType: string;
  employmentStatus: string;
  joinDate: string | null;
  contractEnd: string | null;
  managerId: string | null;
  personal?: Record<string, unknown>;
  identity?: Record<string, unknown>;
  payroll?: Record<string, unknown>;
  version: number;
  totalSeeds: number;
  activeSeeds: number;
  resignDate?: string | null;
};
type Result = { items: Employee[]; summary: { total: number; active: number; resigned: number; newJoiners: number }; pagination: { page: number; limit: number; totalPages: number; totalItems: number }; filters: { departments: string[]; employmentTypes: string[]; branches: { id: string; name: string }[] } };
type Branch = { id: string; name: string; status: string };
type EmployeeAction = "transfer" | "resign";
type PendingAction = { employee: Employee; action: EmployeeAction; destinationBranchId: string; status: string; effectiveDate: string; reason: string };

const PRIVILEGED_DIRECTORY_PERMISSIONS = [
  "user.manage",
  "directory.employees.create",
  "directory.employees.edit",
  "directory.employees.export",
  "directory.employees.import",
  "directory.employees.view_personal",
  "directory.employees.view_identity",
  "directory.employees.view_payroll",
  "directory.employees.transfer_branch",
  "directory.employees.resign",
];

function initials(name: string) {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  return parts.length ? (parts.length === 1 ? parts[0].slice(0, 1) : `${parts[0][0]}${parts[parts.length - 1][0]}`).toUpperCase() : null;
}

export default function DirectoryPage() {
  const [activeTab, setActiveTab] = useState<"directory" | "organization">("directory");
  const [result, setResult] = useState<Result | null>(null);
  const [orgEmployees, setOrgEmployees] = useState<Employee[]>([]);
  const [orgLoading, setOrgLoading] = useState(false);
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState("all");
  const [branch, setBranch] = useState("all");
  const [department, setDepartment] = useState("all");
  const [employmentType, setEmploymentType] = useState("all");
  const [page, setPage] = useState(1);
  const [roles, setRoles] = useState<string[]>([]);
  const [permissions, setPermissions] = useState<string[]>([]);
  const [sessionLoaded, setSessionLoaded] = useState(false);
  const [branches, setBranches] = useState<Branch[]>([]);
  const [action, setAction] = useState<{ employee: Employee; type: EmployeeAction } | null>(null);
  const [pending, setPending] = useState<PendingAction | null>(null);
  const [busy, setBusy] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [openEmployeeMenu,setOpenEmployeeMenu]=useState<string|null>(null);
  const [exporting,setExporting]=useState(false);
  const toast = useToast();
  const router = useRouter();
  const canCreate = permissions.includes("user.manage") || permissions.includes("directory.employees.create");
  const canEdit = permissions.includes("user.manage") || permissions.includes("directory.employees.edit");
  const canExport = permissions.includes("user.manage") || permissions.includes("directory.employees.export");
  const canImport = (permissions.includes("user.manage") || permissions.includes("directory.employees.import")) && canCreate && ["view_personal","view_identity","view_payroll"].every(key=>permissions.includes("user.manage")||permissions.includes(`directory.employees.${key}`));
  const canTransfer = permissions.includes("user.manage") || permissions.includes("directory.employees.transfer_branch");
  const canResign = permissions.includes("user.manage") || permissions.includes("directory.employees.resign");
  const canViewEmployment =
    roles.includes("superadmin") ||
    roles.includes("hr_staff") ||
    permissions.some((permission) => PRIVILEGED_DIRECTORY_PERMISSIONS.includes(permission));

  async function load() {
    try {
      const params = canViewEmployment
        ? new URLSearchParams({ q: query, status, branch: branch === "all" ? "" : branch, department: department === "all" ? "" : department, type: employmentType === "all" ? "" : employmentType, page: String(page) })
        : new URLSearchParams({ q: query, status: "Active", branch: "", department: "", type: "", page: String(page) });
      setResult(await api<Result>(`directory/employees?${params}`));
    } catch (error) { toast((error as Error).message); }
  }

  useEffect(() => {
    if (!sessionLoaded) return;
    void load();
  }, [sessionLoaded, canViewEmployment, query, status, branch, department, employmentType, page]);
  useEffect(() => {
    api<{ roles?: string[]; permissions?: string[] }>("auth/session")
      .then((user) => {
        setRoles(user.roles ?? []);
        setPermissions(user.permissions ?? []);
      })
      .catch(() => undefined)
      .finally(() => setSessionLoaded(true));
  }, []);
  useEffect(() => {
    if (!sessionLoaded || !canViewEmployment) return;
    api<Branch[]>("branches").then(setBranches).catch(() => undefined);
  }, [sessionLoaded, canViewEmployment]);
  useEffect(() => {
    if (!sessionLoaded || !canViewEmployment || activeTab !== "organization") return;
    let cancelled = false;
    setOrgLoading(true);
    (async () => {
      try {
        const all: Employee[] = [];
        let page = 1;
        let pages = 1;
        do {
          const data = await api<Result>(`directory/employees?status=${encodeURIComponent(status)}&branch=${encodeURIComponent(branch === "all" ? "" : branch)}&department=${encodeURIComponent(department === "all" ? "" : department)}&type=${encodeURIComponent(employmentType === "all" ? "" : employmentType)}&page=${page}&limit=250`);
          all.push(...data.items);
          pages = data.pagination.totalPages;
          page += 1;
        } while (page <= pages);
        if (!cancelled) setOrgEmployees(all);
      } catch (error) { if (!cancelled) toast((error as Error).message); }
      finally { if (!cancelled) setOrgLoading(false); }
    })();
    return () => { cancelled = true; };
  }, [activeTab, status, branch, department, employmentType, toast]);

  function prepareAction(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!action) return;
    const form = new FormData(event.currentTarget);
    const destinationBranchId = String(form.get("destinationBranchId") || "");
    const effectiveDate = String(form.get("effectiveDate") || "");
    const reason = String(form.get("reason") || "").trim();
    const nextStatus = String(form.get("status") || "Resigned");
    if (!effectiveDate || !reason) {
      toast("Lengkapi tanggal efektif dan alasan.");
      return;
    }
    if (action.type === "transfer" && (!destinationBranchId || destinationBranchId === action.employee.branchId)) {
      toast("Pilih cabang tujuan yang berbeda.");
      return;
    }
    if (action.type === "resign" && !["Inactive", "Resigned"].includes(nextStatus)) return;
    setPending({ employee: action.employee, action: action.type, destinationBranchId, status: nextStatus, effectiveDate, reason });
  }

  async function confirmAction() {
    if (!pending || busy) return;
    setBusy(true);
    try {
      await api(`directory/employees/${encodeURIComponent(pending.employee.id)}/${pending.action}`, "POST", pending.action === "transfer" ? { destinationBranchId: pending.destinationBranchId, effectiveDate: pending.effectiveDate, reason: pending.reason } : { status: pending.status, effectiveDate: pending.effectiveDate, reason: pending.reason });
      setPending(null);
      setAction(null);
      await load();
      toast(pending.action === "transfer" ? "Transfer cabang tersimpan." : "Resign tersimpan.", "success");
    } catch (error) { toast((error as Error).message); }
    finally { setBusy(false); }
  }

  async function exportExcel() {
    if (exporting) return;
    setExporting(true);
    try {
      const params = new URLSearchParams({ q: query, status, branch: branch === "all" ? "" : branch, department: department === "all" ? "" : department, type: employmentType === "all" ? "" : employmentType });
      const count = await downloadEmployeeExport(params.toString());
      if (!count) toast("Tidak ada employee yang sesuai filter export.");
      else toast(`Export ${count} employee berhasil diunduh.`, "success");
    } catch (error) { toast((error as Error).message); }
    finally { setExporting(false); }
  }

  const grouped = orgEmployees.reduce<Record<string, Employee[]>>((groups, employee) => { const key = employee.department?.trim() || "Belum ditentukan"; (groups[key] ??= []).push(employee); return groups; }, {});
  function renderTree(employee: Employee, members: Employee[], visited = new Set<string>()): ReactNode {
    if (visited.has(employee.id)) return null;
    const next = new Set(visited).add(employee.id);
    const children = members.filter(candidate => candidate.managerId === employee.id);
    return <li key={employee.id}><article className="org-chart-employee"><span className={`directory-employee-avatar org-employee-avatar org-employee-avatar-${divisionColor(employee.department)}`} aria-hidden="true">{initials(employee.fullName) ?? <AdminIcon name="users" />}</span><span><strong>{employee.fullName || "Karyawan"}</strong><small>{employee.position || "Posisi belum ditentukan"} · {employee.branchName || "Cabang belum ditentukan"}</small></span></article>{children.length > 0 && <ul>{children.map(child => renderTree(child, members, next))}</ul>}</li>;
  }
  const divisionColor = (division: string) => {
    if (/finance|data/i.test(division)) return "finance";
    if (/hrga|legal/i.test(division)) return "people";
    if (/operation/i.test(division)) return "operations";
    if (/brand|communication/i.test(division)) return "brand";
    if (/business development/i.test(division)) return "business";
    if (/physio/i.test(division)) return "clinical";
    return "other";
  };
  return !sessionLoaded ? (
    <>
      <PageBanner eyebrow="PEOPLE" title="Employee Directory" description="Memuat direktori karyawan…" />
      <section className="panel directory-table-card">
        <LoadingState label="Memuat direktori…" />
      </section>
    </>
  ) : !canViewEmployment ? (
    <>
      <PageBanner eyebrow="PEOPLE" title="Employee Directory" description="Temukan rekan kerja melalui nama, divisi, dan email perusahaan." />
      <div className="panel directory-filter-card">
        <input className="directory-search-input" type="search" aria-label="Cari karyawan" placeholder="Cari nama, divisi, atau email…" value={query} onChange={(event) => { setQuery(event.target.value); setPage(1); }} />
        {query && <button className="btn sm" type="button" onClick={() => { setQuery(""); setPage(1); }}>Reset</button>}
      </div>
      <section className="panel directory-table-card">
        {!result ? (
          <LoadingState label="Memuat direktori…" />
        ) : !result.items.length ? (
          <EmptyState title="Tidak ada karyawan">Tidak ada karyawan yang sesuai pencarian.</EmptyState>
        ) : (
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>Nama</th>
                  <th>Divisi</th>
                  <th>Email</th>
                </tr>
              </thead>
              <tbody>
                {result.items.map((employee) => (
                  <tr
                    key={employee.id}
                    className="clickable-row"
                    tabIndex={0}
                    onClick={() => router.push(`/directory/${employee.id}`)}
                    onKeyDown={(event) => {
                      if (event.target !== event.currentTarget) return;
                      if (event.key === "Enter" || event.key === " ") {
                        event.preventDefault();
                        router.push(`/directory/${employee.id}`);
                      }
                    }}
                  >
                    <td data-label="Nama"><strong>{employee.fullName || "Karyawan"}</strong></td>
                    <td data-label="Divisi">{employee.department || "—"}</td>
                    <td data-label="Email">{employee.email || "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {result && (
          <div className="directory-pagination">
            <span>Menampilkan {result.items.length ? (page - 1) * result.pagination.limit + 1 : 0}–{Math.min(page * result.pagination.limit, result.pagination.totalItems)} dari {result.pagination.totalItems} karyawan · Hanya data umum yang tersedia untuk Employee</span>
            <div className="admin-pagination">
              <button className="btn" disabled={page <= 1} onClick={() => setPage(page - 1)}>Sebelumnya</button>
              <span>Halaman {page} dari {Math.max(result.pagination.totalPages, 1)}</span>
              <button className="btn" disabled={page >= result.pagination.totalPages} onClick={() => setPage(page + 1)}>Berikutnya</button>
            </div>
          </div>
        )}
      </section>
    </>
  ) : <>
    <PageBanner eyebrow="PEOPLE" title="Employee Directory" description="Satu sumber data kepegawaian untuk profil karyawan dan layanan People Space." action={<div className="directory-banner-buttons directory-admin-only">{canImport && <button className="btn" type="button" onClick={() => void downloadEmployeeTemplate(branches)}>Unduh Template Excel</button>}{canImport && <button className="btn" type="button" onClick={()=>setImportOpen(true)}>Import Excel / CSV</button>}{canCreate && <button className="btn primary" type="button" onClick={() => router.push("/directory/new")}>＋ Add Employee</button>}</div>} />
    <div className="directory-summary" aria-label="Ringkasan karyawan">{([ ["Total Karyawan", result?.summary.total, "Seluruh status"], ["Active", result?.summary.active, "Karyawan aktif"], ["Resigned", result?.summary.resigned, "Histori tetap tersimpan"], ["New Joiner 90 Hari", result?.summary.newJoiners, "Berdasarkan join date"] ] as const).map(([label, value, foot]) => <section className="panel directory-summary-card" key={label}><span>{label}</span><strong>{value ?? "—"}</strong><small>{foot}</small></section>)}</div>
    <div className="panel directory-tabs-card"><nav className="directory-tabs" aria-label="Employee Directory views"><button type="button" className={activeTab === "directory" ? "active" : ""} aria-current={activeTab === "directory" ? "page" : undefined} onClick={() => setActiveTab("directory")}>Directory</button><button type="button" className={activeTab === "organization" ? "active" : ""} aria-current={activeTab === "organization" ? "page" : undefined} onClick={() => setActiveTab("organization")}>Organization Chart</button></nav></div>
    {activeTab === "directory" ? <>
    <div className="panel directory-filter-card">
      <input className="directory-search-input" aria-label="Cari karyawan" placeholder="Cari nama, Employee ID, email, posisi..." value={query} onChange={(event) => { setQuery(event.target.value); setPage(1); }} />
      <select aria-label="Filter cabang" value={branch} onChange={(event) => { setBranch(event.target.value); setPage(1); }}><option value="all">Semua Cabang</option>{result?.filters?.branches.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</select>
      <select aria-label="Filter divisi" value={department} onChange={(event) => { setDepartment(event.target.value); setPage(1); }}><option value="all">Semua Divisi</option>{result?.filters?.departments.map((item) => <option key={item}>{item}</option>)}</select>
      <select aria-label="Filter status" value={status} onChange={(event) => { setStatus(event.target.value); setPage(1); }}><option value="all">Semua Status</option><option>Active</option><option>Inactive</option><option>Resigned</option></select>
      <select aria-label="Filter tipe karyawan" value={employmentType} onChange={(event) => { setEmploymentType(event.target.value); setPage(1); }}><option value="all">Semua Tipe</option>{result?.filters?.employmentTypes.map((item) => <option key={item}>{item}</option>)}</select>
      <button className="btn sm" type="button" onClick={() => { setQuery(""); setStatus("all"); setBranch("all"); setDepartment("all"); setEmploymentType("all"); setPage(1); }}>Reset</button>
      {canExport && <button className="btn sm" type="button" disabled={exporting} onClick={() => void exportExcel()}>{exporting ? "Exporting…" : "Export Excel"}</button>}
    </div>
    <section className="panel directory-table-card">
      {!result ? <LoadingState label="Memuat direktori…" /> : !result.items.length ? <EmptyState title="Belum ada karyawan">Coba ubah pencarian atau tambahkan karyawan.</EmptyState> : <div className="table-scroll"><table><thead><tr><th>Employee</th><th>Employee ID</th><th>Job Position</th><th>Department</th><th>Branch</th><th>Employment</th><th>Join Date</th><th>Total Seeds</th><th>Active Seeds</th><th>Status</th><th>Actions</th></tr></thead><tbody>{result.items.map((employee) => <tr key={employee.id} className="clickable-row" tabIndex={0} onClick={() => router.push(`/directory/${employee.id}`)} onKeyDown={(event) => { if (event.target !== event.currentTarget) return; if (event.key === "Enter" || event.key === " ") { event.preventDefault(); router.push(`/directory/${employee.id}`); } }}><td data-label="Employee" className="directory-name-email"><span className={`directory-employee-avatar directory-employee-avatar-${divisionColor(employee.department)}`} aria-hidden="true">{initials(employee.fullName) ?? <AdminIcon name="users" />}</span><span className="directory-employee-copy"><strong>{employee.fullName || "Karyawan"}</strong><small>{employee.email || "—"}</small></span></td><td data-label="Employee ID">{employee.employeeCode}</td><td data-label="Job Position">{employee.position || "—"}</td><td data-label="Department">{employee.department || "—"}</td><td data-label="Branch">{employee.branchName || "—"}</td><td data-label="Employment">{employee.employmentType}</td><td data-label="Join Date">{employee.joinDate || "—"}</td><td data-label="Total Seeds">{employee.totalSeeds.toLocaleString()}</td><td data-label="Active Seeds">{employee.activeSeeds.toLocaleString()}</td><td data-label="Status"><span className="idp-status-badge" data-tone={employee.employmentStatus === "Active" ? "success" : employee.employmentStatus === "Resigned" ? "danger" : "neutral"}>{employee.employmentStatus}</span></td><td data-label="" className="directory-admin-only"><div className="user-actions-menu" onClick={event=>event.stopPropagation()}><button className="user-actions-trigger" type="button" aria-label={`Aksi untuk ${employee.fullName}`} aria-haspopup="menu" aria-expanded={openEmployeeMenu===employee.id} onClick={()=>setOpenEmployeeMenu(openEmployeeMenu===employee.id?null:employee.id)}><AdminIcon name="more" /></button>{openEmployeeMenu===employee.id&&<><button className="user-menu-dismiss" aria-label="Tutup menu" tabIndex={-1} onClick={()=>setOpenEmployeeMenu(null)} /><div className={`user-actions-popover${result.items.at(-1)?.id === employee.id ? " user-actions-popover-up" : ""}`} role="menu"><button role="menuitem" type="button" onClick={()=>{setOpenEmployeeMenu(null);router.push(`/directory/${employee.id}`)}}>View Employee&apos;s Info</button>{canEdit&&<button role="menuitem" type="button" onClick={()=>{setOpenEmployeeMenu(null);router.push(`/directory/${employee.id}/edit`)}}>Edit Employee</button>}{employee.employmentStatus === "Active" && !!employee.branchId && !employee.resignDate && canTransfer&&<button role="menuitem" type="button" onClick={()=>{setOpenEmployeeMenu(null);setAction({employee,type:"transfer"})}}>Transfer Branch</button>}{employee.employmentStatus === "Active" && !employee.resignDate && canResign&&<button className="user-menu-danger" role="menuitem" type="button" onClick={()=>{setOpenEmployeeMenu(null);setAction({employee,type:"resign"})}}>Resign</button>}</div></>}</div></td></tr>)}</tbody></table></div>}
      {result && <div className="directory-pagination"><span>Menampilkan {result.items.length ? (page-1)*result.pagination.limit+1 : 0}–{Math.min(page*result.pagination.limit,result.pagination.totalItems)} dari {result.pagination.totalItems} karyawan</span><div className="admin-pagination"><button className="btn" disabled={page <= 1} onClick={() => setPage(page - 1)}>Sebelumnya</button><span>Halaman {page} dari {Math.max(result.pagination.totalPages,1)}</span><button className="btn" disabled={page >= result.pagination.totalPages} onClick={() => setPage(page + 1)}>Berikutnya</button></div></div>}
    </section>
    </> : <section className="organization-chart-grid">{orgLoading ? <section className="panel"><LoadingState label="Memuat struktur organisasi…" /></section> : Object.entries(grouped).sort(([a], [b]) => a.localeCompare(b, "id")).map(([division, members]) => {
      const ids = new Set(members.map(employee => employee.id));
      const roots = members.filter(employee => !employee.managerId || !ids.has(employee.managerId));
      const treeRoots = roots.length ? roots : members;
      const color = divisionColor(division);
      return <section className="panel organization-division" key={division}><header><div><p className="eyebrow">DIVISI</p><h2><span className={`org-division-icon org-division-icon-${color}`}><AdminIcon name="users" /></span>{division}</h2></div><span className="chip">{members.length} employee</span></header>{members.length ? <ul className="org-chart-tree">{treeRoots.map(employee => renderTree(employee, members))}</ul> : <p>Belum ada employee di divisi ini.</p>}</section>;
    })}{!orgLoading && !Object.keys(grouped).length && <section className="panel"><EmptyState title="Belum ada struktur organisasi">Tidak ada employee yang cocok dengan filter saat ini.</EmptyState></section>}</section>}
    {action && <div className="admin-modal-backdrop" role="presentation" onClick={() => !busy && setAction(null)}><section className="admin-modal directory-action-modal" role="dialog" aria-modal="true" aria-labelledby="directory-action-title" onClick={(event) => event.stopPropagation()}><div className="admin-modal-head"><div><h2 id="directory-action-title">{action.type === "transfer" ? "Transfer Branch" : "Resign Employee"}</h2><p>{action.employee.fullName} · {action.employee.employeeCode}</p></div><button className="admin-icon-button" type="button" aria-label="Tutup form" onClick={() => setAction(null)}>×</button></div><form onSubmit={prepareAction} className="directory-action-form">{action.type === "transfer" && <><label className="employee-form-field"><span>Current branch</span><input disabled value={action.employee.branchName || "Belum ada cabang"} /></label><label className="employee-form-field"><span>Destination branch <b className="employee-required">*</b></span><select name="destinationBranchId" required defaultValue=""><option value="">Pilih cabang</option>{branches.filter((item) => item.status === "Active" && item.id !== action.employee.branchId).map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label></>}<label className="employee-form-field"><span>{action.type === "transfer" ? "Effective date" : "Resignation date"} <b className="employee-required">*</b></span><input type="date" name="effectiveDate" required min={action.type === "transfer" ? new Date().toLocaleDateString("en-CA") : action.employee.joinDate || undefined} /></label><label className="employee-form-field"><span>Reason <b className="employee-required">*</b></span><textarea name="reason" required maxLength={1000} rows={3} /></label><div className="admin-modal-actions"><button className="btn" type="button" onClick={() => setAction(null)}>Batal</button><PendingButton className="btn primary" type="submit" busy={busy}>Lanjutkan</PendingButton></div></form></section></div>}
    {pending && <ConfirmationModal title={pending.action === "transfer" ? "Konfirmasi transfer cabang?" : "Konfirmasi resign?"} description={`${pending.employee.fullName} · ${pending.action === "transfer" ? `${pending.employee.branchName || "Belum ada cabang"} → ${branches.find((item) => item.id === pending.destinationBranchId)?.name || "Cabang tujuan"}` : "Resign"} · ${pending.effectiveDate} · ${pending.reason}`} confirmLabel={pending.action === "transfer" ? "Konfirmasi transfer" : "Konfirmasi resign"} busy={busy} onCancel={() => setPending(null)} onConfirm={() => void confirmAction()} />}
    {importOpen && <DirectoryImport branches={branches} onClose={()=>setImportOpen(false)} onImported={()=>{setImportOpen(false);void load()}} />}
  </>;
}
