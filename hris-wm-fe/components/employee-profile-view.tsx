"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import type { ReactNode } from "react";
import { useMemo, useState } from "react";
import { AdminIcon, EmptyState } from "@/components/admin-ui";
import { api } from "@/lib/api";
import { useIsMobile } from "@/lib/use-is-mobile";

export type RecordKey = "family" | "emergency" | "formal" | "informal" | "experience" | "additional";
export type ProfileRecord = Record<string, string>;
export type HistoryItem = { action: string; details: unknown; createdAt: string; actor: string };
export type EmployeeProfile = {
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
  managerName?: string;
  personal?: Record<string, unknown>;
  identity?: Record<string, unknown>;
  payroll?: Record<string, unknown>;
  version: number;
  totalSeeds?: number;
  activeSeeds?: number;
  wegrowPeriodStart?: string;
  wegrowPeriodEnd?: string;
  accountAccess?: { id: string; status: string; activationStatus: string; systemManaged: boolean; roles: string[] };
  resignDate?: string | null;
  resignReason?: string | null;
  deletedAt?: string | null;
  history?: HistoryItem[];
  branchTransfers?: { from: string; to: string; effectiveDate: string; reason: string; status: string; createdAt: string }[];
};
export type MainSection = "personal" | "employment" | "education" | "additional" | "payroll" | "wegrow" | "account" | "history";

export const recordSchemas: Record<RecordKey, { label: string; fields: { key: string; label: string; type?: string }[] }> = {
  family: { label: "Family Members", fields: [{ key: "name", label: "Full Name" }, { key: "relationship", label: "Relationship" }, { key: "birth", label: "Birthdate", type: "date" }, { key: "gender", label: "Gender" }, { key: "occupation", label: "Occupation" }, { key: "phone", label: "Phone Number", type: "tel" }] },
  emergency: { label: "Emergency Contact", fields: [{ key: "name", label: "Contact Name" }, { key: "relationship", label: "Relationship" }, { key: "phone", label: "Phone Number", type: "tel" }, { key: "alternate", label: "Alternative Phone Number", type: "tel" }] },
  formal: { label: "Formal Education", fields: [{ key: "institution", label: "Institution Name" }, { key: "degree", label: "Degree" }, { key: "study", label: "Field of Study" }, { key: "period", label: "Period" }, { key: "grade", label: "Grade" }] },
  informal: { label: "Informal Education", fields: [{ key: "name", label: "Training Name" }, { key: "organizer", label: "Organizer" }, { key: "date", label: "Date", type: "date" }, { key: "certificate", label: "Certificate / Reference" }] },
  experience: { label: "Working Experience", fields: [{ key: "company", label: "Company" }, { key: "position", label: "Job Position" }, { key: "start", label: "Start Date", type: "date" }, { key: "end", label: "End Date", type: "date" }, { key: "description", label: "Description" }] },
  additional: { label: "Additional Info", fields: [{ key: "label", label: "Information Name" }, { key: "value", label: "Information Value" }] },
};

const historyLabels: Record<string, string> = {
  "employee.created": "Employee created",
  "employee.updated": "Employee data updated",
  "employee.profile_added": "Profile record added",
  "employee.profile_updated": "Profile record updated",
  "employee.profile_removed": "Profile record removed",
  "employee.branch_transfer_scheduled": "Branch transfer scheduled",
  "employee.branch_transfer_effective": "Branch transfer effective",
  "employee.resignation_scheduled": "Resignation scheduled",
  "employee.resigned": "Employee resigned",
  "employee.deleted": "Employee removed from directory",
};

const fieldLabels: Record<string, string> = {
  firstName: "Nama Depan", lastName: "Nama Belakang", phone: "No. Handphone", personalEmail: "Email Pribadi", alternatePhone: "No. HP Cadangan",
  birthPlace: "Tempat Lahir", birthday: "Tanggal Lahir", gender: "Jenis Kelamin", maritalStatus: "Status Pernikahan", bloodType: "Golongan Darah", religion: "Agama",
  nik: "NIK", passportNumber: "Nomor Paspor", passportExpiry: "Masa Berlaku Paspor",
  ktpStreet: "Alamat KTP", ktpVillage: "Kelurahan KTP", ktpDistrict: "Kecamatan KTP", ktpRegency: "Kota / Kabupaten KTP", ktpProvince: "Provinsi KTP", ktpPostal: "Kode Pos KTP",
  domicileStreet: "Alamat Domisili", domicileVillage: "Kelurahan Domisili", domicileDistrict: "Kecamatan Domisili", domicileRegency: "Kota / Kabupaten Domisili", domicileProvince: "Provinsi Domisili", domicilePostal: "Kode Pos Domisili",
  employeeCode: "Employee ID", department: "Divisi", position: "Pekerjaan / Role", level: "Level", branch: "Cabang",
  employmentType: "Status Pekerjaan", employmentStatus: "Status Karyawan", joinDate: "Tanggal Bergabung", contractEnd: "Tanggal Akhir Kontrak",
  tenure: "Masa Kerja", managerName: "Jalur Persetujuan / Direct Report", email: "Email Perusahaan",
  resignDate: "Resignation Date", resignReason: "Reason", resignStatus: "Status",
  bank: "Bank", bankAccount: "Nomor Rekening", npwp: "NPWP (NIK)", payrollStatus: "Status Payroll", bpjsTk: "BPJS Ketenagakerjaan (TK)", bpjsHealth: "BPJS Kesehatan",
};

const personalFieldOrder = ["firstName", "lastName", "phone", "personalEmail", "alternatePhone", "birthPlace", "birthday", "gender", "maritalStatus", "bloodType", "religion"];
const identityFieldOrder = ["nik", "passportNumber", "passportExpiry", "ktpStreet", "ktpVillage", "ktpDistrict", "ktpRegency", "ktpProvince", "ktpPostal", "domicileStreet", "domicileVillage", "domicileDistrict", "domicileRegency", "domicileProvince", "domicilePostal"];
const employmentFieldOrder = ["employeeCode", "department", "position", "level", "branch", "employmentType", "employmentStatus", "joinDate", "contractEnd", "tenure", "managerName", "email"];
const payrollFieldOrder = ["bank", "bankAccount", "npwp", "payrollStatus", "bpjsTk", "bpjsHealth"];

function tenureDaysLabel(joinDate: string | null | undefined) {
  if (!joinDate) return "—";
  const start = new Date(`${joinDate}T00:00:00+07:00`).getTime();
  if (Number.isNaN(start)) return "—";
  const days = Math.max(0, Math.floor((Date.now() - start) / 86400000));
  return `${days} hari`;
}

export const pretty = (key: string) => fieldLabels[key] ?? key.replace(/([A-Z])/g, " $1").replace(/^./, s => s.toUpperCase());
export const display = (value: unknown) => value === null || value === undefined || value === "" ? "—" : typeof value === "boolean" ? (value ? "Ya" : "Tidak") : String(value);
export function initials(name: string) {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  return parts.length ? (parts.length === 1 ? parts[0][0] : `${parts[0][0]}${parts[parts.length - 1][0]}`).toUpperCase() : null;
}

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

export function EmployeeProfileView({
  employee,
  account,
  mode,
  permissions = [],
  busy = false,
  topBar,
  onOpenRecord,
  onRemoveRecord,
}: {
  employee: EmployeeProfile;
  account?: { email?: string; roles?: string[] };
  mode: "self" | "directory";
  permissions?: string[];
  busy?: boolean;
  topBar?: ReactNode;
  onOpenRecord?: (section: RecordKey, index?: number) => void;
  onRemoveRecord?: (section: RecordKey, index: number) => void;
}) {
  const router = useRouter();
  const isMobile = useIsMobile();
  const [section, setSection] = useState<MainSection>("personal");
  const [personalTab, setPersonalTab] = useState<"basic" | "family" | "emergency">("basic");
  const [educationTab, setEducationTab] = useState<"formal" | "informal" | "experience">("formal");
  const [mobileDetailOpen, setMobileDetailOpen] = useState(false);
  const [signingOut, setSigningOut] = useState(false);

  async function handleSignOut() {
    if (signingOut) return;
    setSigningOut(true);
    try { await api("auth/logout", "POST", {}); } catch { /* ignore */ }
    router.replace("/login");
    router.refresh();
  }

  const allowed = (permission: string) => permissions.includes("user.manage") || permissions.includes(`directory.employees.${permission}`);
  const isSelf = mode === "self";
  const canEdit = !isSelf && allowed("edit");
  const canViewPersonal = isSelf || allowed("view_personal");
  const canViewIdentity = isSelf || allowed("view_identity");
  const canViewPayroll = isSelf || allowed("view_payroll");
  const hasPrivateAccess = isSelf || canViewPersonal || canViewIdentity || canViewPayroll || canEdit;
  const active = employee.employmentStatus === "Active" && !employee.deletedAt;
  const records = useMemo(() => (employee.personal?.profileExtra ?? {}) as Partial<Record<RecordKey, ProfileRecord[]>>, [employee]);
  const history = employee.history ?? [];
  const transfers = employee.branchTransfers ?? [];

  const navItems: { key: MainSection; label: string; icon: "person" | "pages" | "categories" | "settings" | "sprout" | "assign" | "clock" }[] = [
    ...(canViewPersonal || canViewIdentity ? [{ key: "personal" as const, label: "Personal", icon: "person" as const }] : []),
    ...(isSelf || canEdit || canViewPersonal ? [{ key: "employment" as const, label: "Employment", icon: "assign" as const }] : []),
    ...(canViewPersonal ? [{ key: "education" as const, label: "Education & Experience", icon: "pages" as const }, { key: "additional" as const, label: "Additional Info", icon: "categories" as const }] : []),
    ...(canViewPayroll ? [{ key: "payroll" as const, label: "Payroll Information", icon: "settings" as const }] : []),
    ...(isSelf || canEdit ? [{ key: "wegrow" as const, label: "WeGrow", icon: "sprout" as const }, { key: "account" as const, label: "Account Access", icon: "assign" as const }, { key: "history" as const, label: "History", icon: "clock" as const }] : []),
  ];

  const canLinkManager = !isSelf && !!employee.managerId && !!employee.managerName;
  const managerValue = canLinkManager && employee.managerId
    ? <Link href={`/directory/${encodeURIComponent(employee.managerId)}`} aria-label={`Lihat profil ${employee.managerName}`}>{employee.managerName}</Link>
    : display(employee.managerName);
  const fieldGrid = (values: Record<string, unknown>, omit: string[] = [], order: string[] = []) => {
    const entries = Object.entries(values).filter(([key]) => key !== "profileExtra" && key !== "domicileSame" && !omit.includes(key));
    if (order.length) {
      const rank = new Map(order.map((k, idx) => [k, idx]));
      entries.sort(([a], [b]) => (rank.get(a) ?? 999) - (rank.get(b) ?? 999));
    }
    return (
      <div className="employee-profile-fields">
        {entries.map(([key, value]) => (
          <div key={key}>
            <small>{pretty(key)}</small>
            <strong>{key === "managerName" ? managerValue : display(value)}</strong>
          </div>
        ))}
      </div>
    );
  };
  const profileSection = (title: string, values: Record<string, unknown>, omit: string[] = [], order: string[] = []) => (
    <section className="employee-profile-data"><h2>{title}</h2>{fieldGrid(values, omit, order)}</section>
  );
  const recordTable = (key: RecordKey) => {
    const schema = recordSchemas[key];
    const rows = records[key] ?? [];
    return (
      <section className="employee-profile-data">
        <div className="employee-profile-section-head">
          <div><h2>{schema.label}</h2><p>{rows.length} record</p></div>
          {canEdit && onOpenRecord && <button className="btn primary sm" type="button" onClick={() => onOpenRecord(key)}>+ Add</button>}
        </div>
        <div className="table-scroll">
          <table className="employee-profile-record-table">
            <thead><tr>{schema.fields.map(field => <th key={field.key}>{field.label}</th>)}{canEdit && <th>Actions</th>}</tr></thead>
            <tbody>
              {rows.length ? rows.map((row, index) => (
                <tr key={`${key}-${index}`}>
                  {schema.fields.map(field => <td key={field.key}>{display(row[field.key])}</td>)}
                  {canEdit && onOpenRecord && onRemoveRecord && (
                    <td><div className="employee-record-actions"><button className="btn sm" type="button" onClick={() => onOpenRecord(key, index)}>Edit</button><button className="btn sm danger" type="button" disabled={busy} onClick={() => onRemoveRecord(key, index)}>Delete</button></div></td>
                  )}
                </tr>
              )) : (
                <tr><td colSpan={schema.fields.length + (canEdit ? 1 : 0)} className="employee-profile-empty">Belum ada data.</td></tr>
              )}
            </tbody>
          </table>
        </div>
      </section>
    );
  };

  return (
    <div className="employee-detail-page employee-profile-page">
      {topBar}
      {hasPrivateAccess ? (
        <div className={`employee-profile-layout${isSelf ? ` v83-self-profile ${mobileDetailOpen ? "v84-detail-open" : "v84-menu-open"}` : ""}`}>
          {isSelf && (
            <div className="v84-profile-menu">
              <section className="v84-profile-summary">
                <span className="employee-profile-avatar">{initials(employee.fullName) ?? <AdminIcon name="users" />}</span>
                <div className="v84-summary-text">
                  <h2>{employee.fullName}</h2>
                  <p>{employee.position || "Posisi belum ditentukan"} · {employee.branchName || "—"}</p>
                  <small>{employee.employeeCode}</small>
                  <span className={`employee-profile-status ${active ? "is-active" : ""}`}>{employee.employmentStatus}</span>
                </div>
              </section>
              {navItems.some(item => ["personal", "employment", "education", "additional"].includes(item.key)) && (
                <section className="v84-menu-section">
                  <h2>General Information</h2>
                  <div className="v84-menu-list">
                    {navItems.filter(item => ["personal", "employment", "education", "additional"].includes(item.key)).map(item => (
                      <button
                        key={item.key}
                        type="button"
                        className="v84-profile-link"
                        onClick={() => {
                          setSection(item.key);
                          setPersonalTab("basic");
                          setEducationTab("formal");
                          setMobileDetailOpen(true);
                          window.scrollTo(0, 0);
                        }}
                      >
                        <AdminIcon name={item.icon} />
                        <span>{item.label}</span>
                        <svg className="v84-chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden="true"><path d="m9 18 6-6-6-6" /></svg>
                      </button>
                    ))}
                  </div>
                </section>
              )}
              {navItems.some(item => ["payroll", "wegrow", "account", "history"].includes(item.key)) && (
                <section className="v84-menu-section">
                  <h2>Other Information</h2>
                  <div className="v84-menu-list">
                    {navItems.filter(item => ["payroll", "wegrow", "account", "history"].includes(item.key)).map(item => (
                      <button
                        key={item.key}
                        type="button"
                        className="v84-profile-link"
                        onClick={() => {
                          setSection(item.key);
                          setMobileDetailOpen(true);
                          window.scrollTo(0, 0);
                        }}
                      >
                        <AdminIcon name={item.icon} />
                        <span>{item.label}</span>
                        <svg className="v84-chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden="true"><path d="m9 18 6-6-6-6" /></svg>
                      </button>
                    ))}
                  </div>
                </section>
              )}
              <section className="v84-menu-section">
                <div className="v84-menu-list">
                  <button
                    type="button"
                    className="v84-profile-link v91-signout"
                    disabled={signingOut}
                    onClick={() => void handleSignOut()}
                  >
                    <AdminIcon name="logout" />
                    <span>{signingOut ? "Signing out…" : "Sign out"}</span>
                  </button>
                </div>
              </section>
            </div>
          )}
          <aside className="panel employee-profile-sidebar">
            <div className="employee-profile-identity">
              <span className="employee-profile-avatar">{initials(employee.fullName) ?? <AdminIcon name="users" />}</span>
              <h1>{employee.fullName}</h1>
              <p>{employee.position || "Posisi belum ditentukan"}</p>
              <span className="employee-profile-id">{employee.employeeCode}</span>
              <span className={`employee-profile-status ${active ? "is-active" : ""}`}>{employee.employmentStatus}</span>
            </div>
            <div className="employee-profile-nav-group">
              <h2>General Information</h2>
              {navItems.filter(item => ["personal", "employment", "education", "additional"].includes(item.key)).map(item => (
                <button key={item.key} type="button" className={section === item.key ? "active" : ""} onClick={() => setSection(item.key)}><AdminIcon name={item.icon} />{item.label}</button>
              ))}
            </div>
            <div className="employee-profile-nav-group employee-profile-nav-secondary">
              {navItems.filter(item => ["payroll", "wegrow", "account", "history"].includes(item.key)).map(item => (
                <button key={item.key} type="button" className={section === item.key ? "active" : ""} onClick={() => setSection(item.key)}><AdminIcon name={item.icon} />{item.label}</button>
              ))}
            </div>
          </aside>
          <main className="panel employee-profile-main">
            {isSelf && (
              <button
                type="button"
                className="v84-profile-back"
                onClick={() => {
                  setMobileDetailOpen(false);
                  window.scrollTo(0, 0);
                }}
              >
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="m12 19-7-7 7-7M5 12h14" /></svg>
                My Profile
              </button>
            )}
            {section === "personal" && (
              <>
                <h1>Personal</h1>
                <div className="employee-profile-inner-tabs">
                  <button className={personalTab === "basic" ? "active" : ""} onClick={() => setPersonalTab("basic")}>Basic Info</button>
                  {canViewPersonal && (
                    <>
                      <button className={personalTab === "family" ? "active" : ""} onClick={() => setPersonalTab("family")}>Family</button>
                      <button className={personalTab === "emergency" ? "active" : ""} onClick={() => setPersonalTab("emergency")}>Emergency Contact</button>
                    </>
                  )}
                </div>
                {personalTab === "basic" ? (
                  <>
                    {canViewPersonal && profileSection("Personal Data", employee.personal ?? {}, ["level"], personalFieldOrder)}
                    {canViewIdentity && profileSection("Identity & Address", employee.identity ?? {}, [], identityFieldOrder)}
                  </>
                ) : recordTable(personalTab)}
              </>
            )}
            {section === "employment" && (
              <>
                <h1>Employment</h1>
                {profileSection("Employment Data", {
                  employeeCode: employee.employeeCode,
                  department: employee.department,
                  position: employee.position,
                  level: employee.personal?.level,
                  branch: employee.branchName,
                  employmentType: employee.employmentType,
                  employmentStatus: employee.employmentStatus,
                  joinDate: employee.joinDate,
                  contractEnd: employee.contractEnd,
                  tenure: tenureDaysLabel(employee.joinDate),
                  managerName: employee.managerName,
                  email: employee.email,
                }, [], employmentFieldOrder)}
                {employee.resignDate && profileSection("Resignation", {
                  resignDate: employee.resignDate,
                  resignReason: employee.resignReason,
                  resignStatus: employee.employmentStatus === "Resigned" ? "Effective" : "Scheduled",
                })}
                {transfers.length > 0 && (
                  <section className="employee-profile-data">
                    <h2>Branch Transfer History</h2>
                    <div className="employee-profile-history">
                      {transfers.map((item, index) => (
                        <article key={`${item.createdAt}-${index}`}><strong>{item.from} → {item.to}</strong><span>{item.effectiveDate} · {item.status}</span><small>{item.reason}</small></article>
                      ))}
                    </div>
                  </section>
                )}
              </>
            )}
            {section === "education" && (
              <>
                <h1>Education &amp; Experience</h1>
                <div className="employee-profile-inner-tabs">
                  {(["formal", "informal", "experience"] as const).map(key => (
                    <button key={key} className={educationTab === key ? "active" : ""} onClick={() => setEducationTab(key)}>{recordSchemas[key].label}</button>
                  ))}
                </div>
                {recordTable(educationTab)}
              </>
            )}
            {section === "additional" && <><h1>Additional Info</h1>{recordTable("additional")}</>}
            {section === "payroll" && (
              <>
                <h1>Payroll Information</h1>
                <section className="employee-profile-data">
                  <h2>Payroll Data</h2>
                  <p className="muted" style={{ marginBottom: 14 }}>
                    Informasi rekening, pajak, dan BPJS hanya dapat diakses oleh pihak yang mempunyai izin melihat data internal karyawan.
                  </p>
                  {fieldGrid(employee.payroll ?? {}, [], payrollFieldOrder)}
                </section>
              </>
            )}
            {section === "wegrow" && (
              <>
                <h1>WeGrow</h1>
                <div className="employee-profile-seed-cards">
                  <article><small>Total Seeds · Sejak bergabung</small><strong>{(employee.totalSeeds ?? 0).toLocaleString("id-ID", { maximumFractionDigits: 2 })}</strong><span>Approved sepanjang waktu</span></article>
                  <article><small>Active Seeds · Periode berjalan</small><strong>{(employee.activeSeeds ?? 0).toLocaleString("id-ID", { maximumFractionDigits: 2 })}</strong><span>{employee.wegrowPeriodStart && employee.wegrowPeriodEnd ? `${employee.wegrowPeriodStart} – ${employee.wegrowPeriodEnd} (23:59:59 WIB)` : "Periode aktif berjalan"}</span></article>
                </div>
              </>
            )}
            {section === "account" && (
              <>
                <h1>Account Access</h1>
                {isSelf ? (
                  profileSection("Account Information", {
                    "Employee ID": employee.employeeCode,
                    "Corporate Email": account?.email || employee.email,
                    "Account Status": employee.accountAccess?.status || "Active",
                    "Assigned Roles":
                      (account?.roles ?? employee.accountAccess?.roles ?? [])
                        .map((r) => r.split(/[_\s-]+/).filter(Boolean).map((p) => p[0].toUpperCase() + p.slice(1)).join(" "))
                        .join(", ") || "Employee",
                  })
                ) : employee.accountAccess ? (
                  <>
                    {profileSection("Account Information", { accountId: employee.accountAccess.id, accountStatus: employee.accountAccess.status, activationStatus: employee.accountAccess.activationStatus, companyEmail: employee.email, systemManaged: employee.accountAccess.systemManaged })}
                    <section className="employee-profile-data"><h2>Assigned Roles</h2><div className="employee-profile-role-list">{employee.accountAccess.roles.length ? employee.accountAccess.roles.map(role => <span className="chip" key={role}>{role}</span>) : <p>Belum ada role.</p>}</div></section>
                  </>
                ) : <EmptyState title="Belum ada akun CMS">Akun belum dibuat untuk employee ini.</EmptyState>}
              </>
            )}
            {section === "history" && (
              <>
                <h1>History</h1>
                <section className="employee-profile-data">
                  <h2>Riwayat Perubahan Karyawan</h2>
                  <div className="history-list employee-change-history">
                    {history.length ? history.map((item, index) => (
                      <div key={`${item.createdAt}-${index}`}>
                        <strong>{historyLabels[item.action] ?? pretty(item.action.replace(/^employee\./, ""))}</strong>
                        <span>{historySummary(item.details) || "Tidak ada rincian perubahan."}</span>
                        <small>Diubah oleh <b>{item.actor || "Sistem"}</b> · {item.createdAt ? new Date(item.createdAt).toLocaleString("id-ID") : "—"}</small>
                      </div>
                    )) : <p>Belum ada riwayat aktivitas.</p>}
                  </div>
                </section>
              </>
            )}
          </main>
        </div>
      ) : isMobile ? (
        <section className="panel employee-public-profile">
          <h1>{employee.fullName}</h1>
          <div className="wg64-public-facts">
            <div className="wg64-fact"><small>Divisi</small><b>{display(employee.department)}</b></div>
            <div className="wg64-fact"><small>Email</small><b>{display(employee.email)}</b></div>
          </div>
          <p className="wg64-public-note">Informasi karyawan lainnya hanya tersedia bagi HR / Administrator berwenang.</p>
        </section>
      ) : (
        <section className="panel employee-public-profile">
          <div className="employee-public-heading"><span className="employee-profile-avatar">{initials(employee.fullName) ?? <AdminIcon name="users" />}</span><div><h1>{employee.fullName}</h1><p>{employee.position || "Posisi belum ditentukan"}</p></div></div>
          <div className="employee-profile-fields">
            <div><small>Divisi</small><strong>{display(employee.department)}</strong></div>
            <div><small>Cabang</small><strong>{display(employee.branchName)}</strong></div>
            <div><small>Email Perusahaan</small><strong>{display(employee.email)}</strong></div>
            <div><small>Reporting Line</small><strong>{managerValue}</strong></div>
          </div>
        </section>
      )}
    </div>
  );
}
