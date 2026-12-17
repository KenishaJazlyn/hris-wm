"use client";

import Link from "next/link";
import { FormEvent, useEffect, useMemo, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import { AdminIcon, ConfirmationModal, EmptyState, LoadingState, PendingButton } from "@/components/admin-ui";
import { api } from "@/lib/api";
import { useToast } from "@/components/toast";

type RecordKey = "family" | "emergency" | "formal" | "informal" | "experience" | "additional";
type ProfileRecord = Record<string, string>;
type HistoryItem = { action: string; details: unknown; createdAt: string; actor: string };
type Employee = {
  id: string; employeeCode: string; fullName: string; email: string; department: string; branchId: string | null; branchName: string;
  position: string; employmentType: string; employmentStatus: string; joinDate: string | null; contractEnd: string | null;
  managerId: string | null; managerName?: string; personal?: Record<string, unknown>; identity?: Record<string, unknown>;
  payroll?: Record<string, unknown>; version: number; totalSeeds?: number; activeSeeds?: number;
  wegrowPeriodStart?: string; wegrowPeriodEnd?: string;
  accountAccess?: { id: string; status: string; activationStatus: string; systemManaged: boolean; roles: string[] };
  resignDate?: string | null; resignReason?: string | null; deletedAt?: string | null;
  history?: HistoryItem[]; branchTransfers?: { from: string; to: string; effectiveDate: string; reason: string; status: string; createdAt: string }[];
};
type Branch = { id: string; name: string; status: string };
type Action = "transfer" | "resign" | null;
type MainSection = "personal" | "employment" | "education" | "additional" | "payroll" | "wegrow" | "account" | "history";
type RecordModal = { section: RecordKey; index: number; value: ProfileRecord } | null;
type ConfirmIntent = { type: "remove-record"; section: RecordKey; index: number } | { type: "delete-employee" };
type PendingEmployeeAction = { action: Exclude<Action, null>; payload: { destinationBranchId?: string; status?: string; effectiveDate: string; reason: string }; destination: string };

const recordSchemas: Record<RecordKey, { label: string; fields: { key: string; label: string; type?: string }[] }> = {
  family: { label: "Family Members", fields: [{ key: "name", label: "Full Name" }, { key: "relationship", label: "Relationship" }, { key: "birth", label: "Birthdate", type: "date" }, { key: "gender", label: "Gender" }, { key: "occupation", label: "Occupation" }, { key: "phone", label: "Phone Number", type: "tel" }] },
  emergency: { label: "Emergency Contact", fields: [{ key: "name", label: "Contact Name" }, { key: "relationship", label: "Relationship" }, { key: "phone", label: "Phone Number", type: "tel" }, { key: "alternate", label: "Alternative Phone Number", type: "tel" }] },
  formal: { label: "Formal Education", fields: [{ key: "institution", label: "Institution Name" }, { key: "degree", label: "Degree" }, { key: "study", label: "Field of Study" }, { key: "period", label: "Period" }, { key: "grade", label: "Grade" }] },
  informal: { label: "Informal Education", fields: [{ key: "name", label: "Training Name" }, { key: "organizer", label: "Organizer" }, { key: "date", label: "Date", type: "date" }, { key: "certificate", label: "Certificate / Reference" }] },
  experience: { label: "Working Experience", fields: [{ key: "company", label: "Company" }, { key: "position", label: "Job Position" }, { key: "start", label: "Start Date", type: "date" }, { key: "end", label: "End Date", type: "date" }, { key: "description", label: "Description" }] },
  additional: { label: "Additional Info", fields: [{ key: "label", label: "Information Name" }, { key: "value", label: "Information Value" }] },
};
const historyLabels: Record<string, string> = {
  "employee.created": "Employee created", "employee.updated": "Employee data updated", "employee.profile_added": "Profile record added",
  "employee.profile_updated": "Profile record updated", "employee.profile_removed": "Profile record removed",
  "employee.branch_transfer_scheduled": "Branch transfer scheduled", "employee.branch_transfer_effective": "Branch transfer effective",
  "employee.resignation_scheduled": "Resignation scheduled", "employee.resigned": "Employee resigned", "employee.deleted": "Employee removed from directory",
};
const fieldLabels: Record<string, string> = {
  firstName: "First Name", lastName: "Last Name", phone: "Phone Number", personalEmail: "Personal Email", alternatePhone: "Alternative Phone Number",
  birthPlace: "Place of Birth", birthday: "Birthdate", gender: "Gender", maritalStatus: "Marital Status", bloodType: "Blood Type", religion: "Religion", level: "Level",
  nik: "NIK", passportNumber: "Passport Number", passportExpiry: "Passport Expiry", ktpProvince: "KTP Province", ktpRegency: "KTP City / Regency",
  ktpDistrict: "KTP District", ktpVillage: "KTP Village", ktpStreet: "KTP Street Address", ktpPostal: "KTP Postal Code",
  domicileProvince: "Domicile Province", domicileRegency: "Domicile City / Regency", domicileDistrict: "Domicile District",
  domicileVillage: "Domicile Village", domicileStreet: "Domicile Street Address", domicilePostal: "Domicile Postal Code",
  bank: "Bank", bankAccount: "Nomor Rekening", npwp: "NPWP (NIK)", payrollStatus: "Status Payroll", bpjsTk: "BPJS Ketenagakerjaan (TK)", bpjsHealth: "BPJS Kesehatan",
};
const pretty = (key: string) => fieldLabels[key] ?? key.replace(/([A-Z])/g, " $1").replace(/^./, s => s.toUpperCase());
const display = (value: unknown) => value === null || value === undefined || value === "" ? "—" : typeof value === "boolean" ? value ? "Ya" : "Tidak" : String(value);
function initials(name: string) { const parts = name.trim().split(/\s+/).filter(Boolean); return parts.length ? (parts.length === 1 ? parts[0][0] : `${parts[0][0]}${parts[parts.length - 1][0]}`).toUpperCase() : null; }
function historySummary(details: unknown) {
  if (!details) return "";
  let value = details;
  if (typeof value === "string") {
    const text = value;
    try { value = JSON.parse(text); }
    catch {
      try {
        const binary = atob(text);
        const decoded = new TextDecoder().decode(Uint8Array.from(binary, char => char.charCodeAt(0)));
        value = JSON.parse(decoded);
      } catch { return text; }
    }
  }
  if (typeof value !== "object" || Array.isArray(value) || value === null) return String(value);
  const object = value as Record<string, unknown>;
  if (Array.isArray(object.changedFields)) return `Updated: ${object.changedFields.join(", ")}`;
  if (typeof object.section === "string") return `${recordSchemas[object.section as RecordKey]?.label ?? pretty(object.section)}${object.recordCount !== undefined ? ` · ${object.recordCount} record` : ""}`;
  return Object.entries(object).map(([key, item]) => `${pretty(key)}: ${display(item)}`).join(" · ");
}

export default function EmployeeDetailPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const toast = useToast();
  const [employee, setEmployee] = useState<Employee | null>(null);
  const [branches, setBranches] = useState<Branch[]>([]);
  const [permissions, setPermissions] = useState<string[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [action, setAction] = useState<Action>(null);
  const [section, setSection] = useState<MainSection>("personal");
  const [personalTab, setPersonalTab] = useState<"basic" | "family" | "emergency">("basic");
  const [educationTab, setEducationTab] = useState<"formal" | "informal" | "experience">("formal");
  const [recordModal, setRecordModal] = useState<RecordModal>(null);
  const [confirmIntent, setConfirmIntent] = useState<ConfirmIntent | null>(null);
  const [pendingEmployeeAction, setPendingEmployeeAction] = useState<PendingEmployeeAction | null>(null);

  const allowed = (permission: string) => permissions.includes("user.manage") || permissions.includes(`directory.employees.${permission}`);
  const canEdit = allowed("edit");
  const hasPrivateAccess = allowed("view_personal") || allowed("view_identity") || allowed("view_payroll") || canEdit;
  const active = employee?.employmentStatus === "Active" && !employee.deletedAt;
  const pendingTransfer = employee?.branchTransfers?.some(transfer => transfer.status === "Scheduled") ?? false;

  async function refresh() {
    const current = await api<Employee>(`directory/employees/${encodeURIComponent(id)}`);
    setEmployee(current);
  }

  useEffect(() => {
    let cancelled = false;
    Promise.all([api<Employee>(`directory/employees/${encodeURIComponent(id)}`), api<Branch[]>("branches"), api<{ permissions: string[] }>("auth/session")])
      .then(([current, availableBranches, session]) => { if (!cancelled) { setEmployee(current); setBranches(availableBranches); setPermissions(session.permissions); } })
      .catch(error => { if (!cancelled) toast((error as Error).message); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [id, toast]);

  const records = useMemo(() => (employee?.personal?.profileExtra ?? {}) as Partial<Record<RecordKey, ProfileRecord[]>>, [employee]);

  async function saveProfileRecords(nextRows: ProfileRecord[], change: "added" | "updated" | "removed") {
    if (!employee || !recordModal || !canEdit || busy) return;
    setBusy(true);
    try {
      await api(`directory/employees/${encodeURIComponent(employee.id)}/profile-records`, "PATCH", { section: recordModal.section, rows: nextRows, version: employee.version, change });
      setRecordModal(null);
      await refresh();
      toast("Data profil tersimpan.", "success");
    } catch (error) { toast((error as Error).message); }
    finally { setBusy(false); }
  }

  function openRecord(sectionKey: RecordKey, index = -1) {
    const row = index >= 0 ? records[sectionKey]?.[index] ?? {} : {};
    setRecordModal({ section: sectionKey, index, value: { ...row } });
  }

  async function submitRecord(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!recordModal) return;
    const form = new FormData(event.currentTarget);
    const schema = recordSchemas[recordModal.section];
    const row = Object.fromEntries(schema.fields.map(field => [field.key, String(form.get(field.key) ?? "").trim()]));
    const required = recordModal.section === "emergency" ? ["name", "phone"] : recordModal.section === "additional" ? ["label", "value"] : [schema.fields[0].key];
    if (required.some(key => !row[key])) { toast("Lengkapi field wajib."); return; }
    const existing = records[recordModal.section] ?? [];
    const nextRows = [...existing];
    if (recordModal.index < 0) nextRows.push(row);
    else nextRows[recordModal.index] = row;
    await saveProfileRecords(nextRows, recordModal.index < 0 ? "added" : "updated");
  }

  function removeRecord(sectionKey: RecordKey, index: number) {
    setConfirmIntent({ type: "remove-record", section: sectionKey, index });
  }

  async function confirmDestructiveAction() {
    if (!employee || !confirmIntent || busy) return;
    const intent = confirmIntent;
    setConfirmIntent(null);
    setBusy(true);
    try {
      if (intent.type === "remove-record") {
        const existing = records[intent.section] ?? [];
        await api(`directory/employees/${encodeURIComponent(employee.id)}/profile-records`, "PATCH", { section: intent.section, rows: existing.filter((_, rowIndex) => rowIndex !== intent.index), version: employee.version, change: "removed" });
        await refresh();
        toast("Data profil dihapus.", "success");
      } else {
        await api(`directory/employees/${encodeURIComponent(employee.id)}`, "DELETE");
        toast("Karyawan disembunyikan dari direktori.", "success");
        router.push("/directory");
      }
    } catch (error) { toast((error as Error).message); }
    finally { setBusy(false); }
  }

  async function submitAction(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!employee || !action) return;
    const form = new FormData(event.currentTarget);
    const payload = action === "transfer"
      ? { destinationBranchId: String(form.get("destinationBranchId") || ""), effectiveDate: String(form.get("effectiveDate") || ""), reason: String(form.get("reason") || "").trim() }
      : { status: String(form.get("status") || "Resigned"), effectiveDate: String(form.get("effectiveDate") || ""), reason: String(form.get("reason") || "").trim() };
    const destination = action === "transfer" ? branches.find(branch => branch.id === ("destinationBranchId" in payload ? payload.destinationBranchId : ""))?.name : ("status" in payload ? payload.status : "");
    setPendingEmployeeAction({ action, payload, destination: destination || "" });
  }

  async function confirmEmployeeAction() {
    if (!employee || !pendingEmployeeAction || busy) return;
    const pending = pendingEmployeeAction;
    setBusy(true);
    try { await api(`directory/employees/${encodeURIComponent(employee.id)}/${pending.action}`, "POST", pending.payload); setPendingEmployeeAction(null); setAction(null); await refresh(); toast(pending.action === "transfer" ? "Transfer cabang tersimpan." : "Resign tersimpan.", "success"); }
    catch (error) { toast((error as Error).message); }
    finally { setBusy(false); }
  }

  function softDelete() { if (employee) setConfirmIntent({ type: "delete-employee" }); }

  if (loading) return <LoadingState label="Memuat profil karyawan…" />;
  if (!employee) return <EmptyState title="Profil tidak tersedia">Karyawan tidak ditemukan atau akses profil tidak diizinkan.</EmptyState>;

  const privateNav: { key: MainSection; label: string; icon: "person" | "pages" | "categories" | "settings" | "sprout" | "assign" | "clock" }[] = [
    ...(allowed("view_personal") || allowed("view_identity") ? [{ key: "personal" as const, label: "Personal", icon: "person" as const }] : []),
    ...(canEdit || allowed("view_personal") ? [{ key: "employment" as const, label: "Employment", icon: "assign" as const }] : []),
    ...(allowed("view_personal") ? [{ key: "education" as const, label: "Education & Experience", icon: "pages" as const }, { key: "additional" as const, label: "Additional Info", icon: "categories" as const }] : []),
    ...(allowed("view_payroll") ? [{ key: "payroll" as const, label: "Payroll Information", icon: "settings" as const }] : []),
    ...(canEdit ? [{ key: "wegrow" as const, label: "We Grow", icon: "sprout" as const }, { key: "account" as const, label: "Account Access", icon: "assign" as const }, { key: "history" as const, label: "History", icon: "clock" as const }] : []),
  ];

  const managerValue = employee.managerId && employee.managerName
    ? <Link href={`/directory/${encodeURIComponent(employee.managerId)}`} aria-label={`Lihat profil ${employee.managerName}`}>{employee.managerName}</Link>
    : display(employee.managerName);
  const fieldGrid = (values: Record<string, unknown>, omit: string[] = []) => <div className="employee-profile-fields">{Object.entries(values).filter(([key]) => key !== "profileExtra" && key !== "domicileSame" && !omit.includes(key)).map(([key, value]) => <div key={key}><small>{pretty(key)}</small><strong>{key === "managerName" ? managerValue : display(value)}</strong></div>)}</div>;
  const profileSection = (title: string, values: Record<string, unknown>) => <section className="employee-profile-data"><h2>{title}</h2>{fieldGrid(values)}</section>;
  const recordTable = (key: RecordKey) => {
    const schema = recordSchemas[key];
    const rows = records[key] ?? [];
    return <section className="employee-profile-data"><div className="employee-profile-section-head"><div><h2>{schema.label}</h2><p>{rows.length} record</p></div>{canEdit && <button className="btn primary sm" type="button" onClick={() => openRecord(key)}>+ Add</button>}</div><div className="table-scroll"><table className="employee-profile-record-table"><thead><tr>{schema.fields.map(field => <th key={field.key}>{field.label}</th>)}{canEdit && <th>Actions</th>}</tr></thead><tbody>{rows.length ? rows.map((row, index) => <tr key={`${key}-${index}`}>{schema.fields.map(field => <td key={field.key}>{display(row[field.key])}</td>)}{canEdit && <td><div className="employee-record-actions"><button className="btn sm" type="button" onClick={() => openRecord(key, index)}>Edit</button><button className="btn sm danger" type="button" disabled={busy} onClick={() => void removeRecord(key, index)}>Delete</button></div></td>}</tr>) : <tr><td colSpan={schema.fields.length + (canEdit ? 1 : 0)} className="employee-profile-empty">Belum ada data.</td></tr>}</tbody></table></div></section>;
  };
  const statusBadge = <span className={`employee-profile-status ${active ? "is-active" : ""}`}>{employee.employmentStatus}</span>;
  const history = employee.history ?? [];
  const transfers = employee.branchTransfers ?? [];

  return <div className="employee-detail-page employee-profile-page">
    <div className="employee-profile-top"><Link className="btn" href="/directory">← Kembali ke Directory</Link><div className="employee-detail-actions">{canEdit && <Link className="btn primary" href={`/directory/${employee.id}/edit`}>Edit Employee</Link>}{active && !pendingTransfer && allowed("transfer_branch") && <button className="btn" type="button" onClick={() => setAction("transfer")}>Transfer Branch</button>}{active && !employee.resignDate && allowed("resign") && <button className="btn danger" type="button" onClick={() => setAction("resign")}>Update Status</button>}{employee.employmentStatus === "Resigned" && allowed("delete") && <button className="btn danger" type="button" onClick={() => void softDelete()}>Hapus dari direktori</button>}</div></div>
    {hasPrivateAccess ? <div className="employee-profile-layout">
      <aside className="panel employee-profile-sidebar"><div className="employee-profile-identity"><span className="employee-profile-avatar">{initials(employee.fullName) ?? <AdminIcon name="users" />}</span><h1>{employee.fullName}</h1><p>{employee.position || "Posisi belum ditentukan"}</p><span className="employee-profile-id">{employee.employeeCode}</span>{statusBadge}</div>
        <div className="employee-profile-nav-group"><h2>General Information</h2>{privateNav.filter(item => ["personal", "employment", "education", "additional"].includes(item.key)).map(item => <button key={item.key} type="button" className={section === item.key ? "active" : ""} onClick={() => setSection(item.key)}><AdminIcon name={item.icon} />{item.label}</button>)}</div>
        <div className="employee-profile-nav-group employee-profile-nav-secondary">{privateNav.filter(item => ["payroll", "wegrow", "account", "history"].includes(item.key)).map(item => <button key={item.key} type="button" className={section === item.key ? "active" : ""} onClick={() => setSection(item.key)}><AdminIcon name={item.icon} />{item.label}</button>)}</div>
      </aside>
      <main className="panel employee-profile-main">
        {section === "personal" && <><h1>Personal</h1><div className="employee-profile-inner-tabs"><button className={personalTab === "basic" ? "active" : ""} onClick={() => setPersonalTab("basic")}>Basic Info</button>{allowed("view_personal") && <><button className={personalTab === "family" ? "active" : ""} onClick={() => setPersonalTab("family")}>Family Members</button><button className={personalTab === "emergency" ? "active" : ""} onClick={() => setPersonalTab("emergency")}>Emergency Contact</button></>}</div>{personalTab === "basic" ? <>{allowed("view_personal") && profileSection("Personal Data", employee.personal ?? {})}{allowed("view_identity") && profileSection("Identity & Address", employee.identity ?? {})}</> : recordTable(personalTab)}</>}
        {section === "employment" && <><h1>Employment</h1>{profileSection("Employment Data", { employeeCode: employee.employeeCode, department: employee.department, position: employee.position, branch: employee.branchName, employmentType: employee.employmentType, employmentStatus: employee.employmentStatus, joinDate: employee.joinDate, contractEnd: employee.contractEnd, managerName: employee.managerName, email: employee.email, resignDate: employee.resignDate, resignReason: employee.resignReason })}{transfers.length > 0 && <section className="employee-profile-data"><h2>Branch Transfer History</h2><div className="employee-profile-history">{transfers.map((item, index) => <article key={`${item.createdAt}-${index}`}><strong>{item.from} → {item.to}</strong><span>{item.effectiveDate} · {item.status}</span><small>{item.reason}</small></article>)}</div></section>}</>}
        {section === "education" && <><h1>Education &amp; Experience</h1><div className="employee-profile-inner-tabs">{(["formal", "informal", "experience"] as const).map(key => <button key={key} className={educationTab === key ? "active" : ""} onClick={() => setEducationTab(key)}>{recordSchemas[key].label}</button>)}</div>{recordTable(educationTab)}</>}
        {section === "additional" && <><h1>Additional Info</h1>{recordTable("additional")}</>}
        {section === "payroll" && <><h1>Payroll Information</h1>{profileSection("Payroll Information", employee.payroll ?? {})}</>}
        {section === "wegrow" && <><h1>We Grow</h1><div className="employee-profile-seed-cards"><article><small>Total Seeds · Sejak bergabung</small><strong>{(employee.totalSeeds ?? 0).toLocaleString("id-ID", { maximumFractionDigits: 2 })}</strong><span>Approved sepanjang waktu</span></article><article><small>Active Seeds · Periode berjalan</small><strong>{(employee.activeSeeds ?? 0).toLocaleString("id-ID", { maximumFractionDigits: 2 })}</strong><span>{employee.wegrowPeriodStart && employee.wegrowPeriodEnd ? `${employee.wegrowPeriodStart} – ${employee.wegrowPeriodEnd} (23:59:59 WIB)` : "Periode aktif berjalan"}</span></article></div></>}
        {section === "account" && <><h1>Account Access</h1>{employee.accountAccess ? <>{profileSection("Account Information", { accountId: employee.accountAccess.id, accountStatus: employee.accountAccess.status, activationStatus: employee.accountAccess.activationStatus, companyEmail: employee.email, systemManaged: employee.accountAccess.systemManaged })}<section className="employee-profile-data"><h2>Assigned Roles</h2><div className="employee-profile-role-list">{employee.accountAccess.roles.length ? employee.accountAccess.roles.map(role => <span className="chip" key={role}>{role}</span>) : <p>Belum ada role.</p>}</div></section></> : <EmptyState title="Belum ada akun CMS">Akun belum dibuat untuk employee ini.</EmptyState>}</>}
        {section === "history" && <><h1>History</h1><section className="employee-profile-data"><h2>Riwayat Perubahan Karyawan</h2><div className="history-list employee-change-history">{history.length ? history.map((item, index) => <div key={`${item.createdAt}-${index}`}><strong>{historyLabels[item.action] ?? pretty(item.action.replace(/^employee\./, ""))}</strong><span>{historySummary(item.details) || "Tidak ada rincian perubahan."}</span><small>Diubah oleh <b>{item.actor || "Sistem"}</b> · {item.createdAt ? new Date(item.createdAt).toLocaleString("id-ID") : "—"}</small></div>) : <p>Belum ada riwayat aktivitas.</p>}</div></section></>}
      </main>
    </div> : <section className="panel employee-public-profile"><div className="employee-public-heading"><span className="employee-profile-avatar">{initials(employee.fullName) ?? <AdminIcon name="users" />}</span><div><h1>{employee.fullName}</h1><p>{employee.position || "Posisi belum ditentukan"}</p></div></div><div className="employee-profile-fields"><div><small>Divisi</small><strong>{display(employee.department)}</strong></div><div><small>Cabang</small><strong>{display(employee.branchName)}</strong></div><div><small>Email Perusahaan</small><strong>{display(employee.email)}</strong></div><div><small>Reporting Line</small><strong>{managerValue}</strong></div></div></section>}

    {action && <div className="admin-modal-backdrop" role="presentation" onClick={() => !busy && setAction(null)}><section className="admin-modal directory-action-modal" role="dialog" aria-modal="true" aria-labelledby="employee-action-title" onClick={event => event.stopPropagation()}><div className="admin-modal-head"><div><h2 id="employee-action-title">{action === "transfer" ? "Transfer Branch" : "Update Status"}</h2><p>{employee.fullName} · {employee.employeeCode}</p></div><button className="admin-icon-button" type="button" aria-label="Tutup form" onClick={() => setAction(null)}>×</button></div><form onSubmit={submitAction} className="directory-action-form">{action === "transfer" && <><label className="employee-form-field"><span>Cabang Tujuan <b className="employee-required">*</b></span><select name="destinationBranchId" required defaultValue=""><option value="">Pilih cabang aktif</option>{branches.filter(branch => branch.status === "Active" && branch.id !== employee.branchId).map(branch => <option key={branch.id} value={branch.id}>{branch.name}</option>)}</select></label></>}{action === "resign" && <label className="employee-form-field"><span>Status <b className="employee-required">*</b></span><select name="status" defaultValue="Resigned"><option value="Inactive">Inactive</option><option value="Resigned">Resigned</option></select></label>}<label className="employee-form-field"><span>{action === "transfer" ? "Tanggal Efektif" : "Tanggal Efektif"} <b className="employee-required">*</b></span><input type="date" name="effectiveDate" required min={action === "transfer" ? new Date().toLocaleDateString("en-CA") : employee.joinDate || undefined} /></label><small>Tanggal efektif mengikuti WIB. Status saat ini tetap berlaku sampai tanggal tersebut.</small><label className="employee-form-field"><span>Alasan</span><textarea name="reason" maxLength={1000} rows={3} /></label><div className="admin-modal-actions"><button className="btn" type="button" onClick={() => setAction(null)}>Batal</button><PendingButton className="btn primary" type="submit" busy={busy}>Simpan</PendingButton></div></form></section></div>}

    {recordModal && <div className="admin-modal-backdrop" role="presentation" onClick={() => !busy && setRecordModal(null)}><section className="admin-modal employee-record-modal" role="dialog" aria-modal="true" aria-labelledby="employee-record-title" onClick={event => event.stopPropagation()}><div className="admin-modal-head"><div><h2 id="employee-record-title">{recordModal.index < 0 ? "Add" : "Edit"} {recordSchemas[recordModal.section].label}</h2><p>Perubahan dicatat di History employee.</p></div><button className="admin-icon-button" type="button" disabled={busy} aria-label="Tutup form" onClick={() => setRecordModal(null)}>×</button></div><form className="employee-record-form" onSubmit={submitRecord}>{recordSchemas[recordModal.section].fields.map((field, index) => <label className="employee-form-field" key={field.key}><span>{field.label}{(index === 0 || recordModal.section === "emergency" && field.key === "phone" || recordModal.section === "additional" && field.key === "value") && <b className="employee-required"> *</b>}</span><input name={field.key} type={field.type ?? "text"} defaultValue={recordModal.value[field.key] ?? ""} required={index === 0 || recordModal.section === "emergency" && field.key === "phone" || recordModal.section === "additional" && field.key === "value"} /></label>)}<div className="admin-modal-actions"><button className="btn" type="button" disabled={busy} onClick={() => setRecordModal(null)}>Batal</button><PendingButton className="btn primary" type="submit" busy={busy}>Simpan</PendingButton></div></form></section></div>}
    {confirmIntent && <ConfirmationModal title={confirmIntent.type === "delete-employee" ? "Hapus dari direktori?" : "Hapus data profil?"} description={confirmIntent.type === "delete-employee" ? `Hapus ${employee.fullName} dari direktori? Riwayat tetap disimpan.` : `Hapus ${recordSchemas[confirmIntent.section].label.toLowerCase()} ini dari profil?`} confirmLabel={confirmIntent.type === "delete-employee" ? "Hapus karyawan" : "Hapus data"} busy={busy} onCancel={() => setConfirmIntent(null)} onConfirm={() => void confirmDestructiveAction()} />}
    {pendingEmployeeAction && <ConfirmationModal title={pendingEmployeeAction.action === "transfer" ? "Konfirmasi transfer cabang" : "Konfirmasi perubahan status"} description={`Konfirmasi ${pendingEmployeeAction.action === "transfer" ? "transfer ke" : "perubahan status ke"} ${pendingEmployeeAction.destination} untuk ${employee.fullName}, efektif ${pendingEmployeeAction.payload.effectiveDate} WIB?`} confirmLabel="Konfirmasi" busy={busy} onCancel={() => setPendingEmployeeAction(null)} onConfirm={() => void confirmEmployeeAction()} />}
  </div>;
}
