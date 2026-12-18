"use client";

import Link from "next/link";
import { FormEvent, useEffect, useMemo, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import { ConfirmationModal, EmptyState, LoadingState, PendingButton } from "@/components/admin-ui";
import {
  EmployeeProfileView,
  recordSchemas,
  type EmployeeProfile,
  type ProfileRecord,
  type RecordKey,
} from "@/components/employee-profile-view";
import { api } from "@/lib/api";
import { useToast } from "@/components/toast";

type Branch = { id: string; name: string; status: string };
type Action = "transfer" | "resign" | null;
type RecordModal = { section: RecordKey; index: number; value: ProfileRecord } | null;
type ConfirmIntent = { type: "remove-record"; section: RecordKey; index: number } | { type: "delete-employee" };
type PendingEmployeeAction = { action: Exclude<Action, null>; payload: { destinationBranchId?: string; status?: string; effectiveDate: string; reason: string }; destination: string };

export default function EmployeeDetailPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const toast = useToast();
  const [employee, setEmployee] = useState<EmployeeProfile | null>(null);
  const [branches, setBranches] = useState<Branch[]>([]);
  const [permissions, setPermissions] = useState<string[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [action, setAction] = useState<Action>(null);
  const [recordModal, setRecordModal] = useState<RecordModal>(null);
  const [confirmIntent, setConfirmIntent] = useState<ConfirmIntent | null>(null);
  const [pendingEmployeeAction, setPendingEmployeeAction] = useState<PendingEmployeeAction | null>(null);

  const allowed = (permission: string) => permissions.includes("user.manage") || permissions.includes(`directory.employees.${permission}`);
  const canEdit = allowed("edit");
  const active = employee?.employmentStatus === "Active" && !employee.deletedAt;
  const pendingTransfer = employee?.branchTransfers?.some(transfer => transfer.status === "Scheduled") ?? false;

  async function refresh() {
    const current = await api<EmployeeProfile>(`directory/employees/${encodeURIComponent(id)}`);
    setEmployee(current);
  }

  useEffect(() => {
    let cancelled = false;
    Promise.all([api<EmployeeProfile>(`directory/employees/${encodeURIComponent(id)}`), api<Branch[]>("branches"), api<{ permissions: string[] }>("auth/session")])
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

  return (
    <>
      <EmployeeProfileView
        employee={employee}
        mode="directory"
        permissions={permissions}
        busy={busy}
        onOpenRecord={openRecord}
        onRemoveRecord={removeRecord}
        topBar={
          <div className="employee-profile-top">
            <Link className="btn" href="/directory">← Kembali ke Directory</Link>
            <div className="employee-detail-actions directory-admin-only">
              {canEdit && <Link className="btn primary" href={`/directory/${employee.id}/edit`}>Edit Employee</Link>}
              {active && !pendingTransfer && allowed("transfer_branch") && <button className="btn" type="button" onClick={() => setAction("transfer")}>Transfer Branch</button>}
              {active && !employee.resignDate && allowed("resign") && <button className="btn danger" type="button" onClick={() => setAction("resign")}>Update Status</button>}
              {employee.employmentStatus === "Resigned" && allowed("delete") && <button className="btn danger" type="button" onClick={() => void softDelete()}>Hapus dari direktori</button>}
            </div>
          </div>
        }
      />

      {action && <div className="admin-modal-backdrop" role="presentation" onClick={() => !busy && setAction(null)}><section className="admin-modal directory-action-modal" role="dialog" aria-modal="true" aria-labelledby="employee-action-title" onClick={event => event.stopPropagation()}><div className="admin-modal-head"><div><h2 id="employee-action-title">{action === "transfer" ? "Transfer Branch" : "Update Status"}</h2><p>{employee.fullName} · {employee.employeeCode}</p></div><button className="admin-icon-button" type="button" aria-label="Tutup form" onClick={() => setAction(null)}>×</button></div><form onSubmit={submitAction} className="directory-action-form">{action === "transfer" && <><label className="employee-form-field"><span>Cabang Tujuan <b className="employee-required">*</b></span><select name="destinationBranchId" required defaultValue=""><option value="">Pilih cabang aktif</option>{branches.filter(branch => branch.status === "Active" && branch.id !== employee.branchId).map(branch => <option key={branch.id} value={branch.id}>{branch.name}</option>)}</select></label></>}{action === "resign" && <label className="employee-form-field"><span>Status <b className="employee-required">*</b></span><select name="status" defaultValue="Resigned"><option value="Inactive">Inactive</option><option value="Resigned">Resigned</option></select></label>}<label className="employee-form-field"><span>Tanggal Efektif <b className="employee-required">*</b></span><input type="date" name="effectiveDate" required min={action === "transfer" ? new Date().toLocaleDateString("en-CA") : employee.joinDate || undefined} /></label><small>Tanggal efektif mengikuti WIB. Status saat ini tetap berlaku sampai tanggal tersebut.</small><label className="employee-form-field"><span>Alasan</span><textarea name="reason" maxLength={1000} rows={3} /></label><div className="admin-modal-actions"><button className="btn" type="button" onClick={() => setAction(null)}>Batal</button><PendingButton className="btn primary" type="submit" busy={busy}>Simpan</PendingButton></div></form></section></div>}

      {recordModal && <div className="admin-modal-backdrop" role="presentation" onClick={() => !busy && setRecordModal(null)}><section className="admin-modal employee-record-modal" role="dialog" aria-modal="true" aria-labelledby="employee-record-title" onClick={event => event.stopPropagation()}><div className="admin-modal-head"><div><h2 id="employee-record-title">{recordModal.index < 0 ? "Add" : "Edit"} {recordSchemas[recordModal.section].label}</h2><p>Perubahan dicatat di History employee.</p></div><button className="admin-icon-button" type="button" disabled={busy} aria-label="Tutup form" onClick={() => setRecordModal(null)}>×</button></div><form className="employee-record-form" onSubmit={submitRecord}>{recordSchemas[recordModal.section].fields.map((field, index) => <label className="employee-form-field" key={field.key}><span>{field.label}{(index === 0 || recordModal.section === "emergency" && field.key === "phone" || recordModal.section === "additional" && field.key === "value") && <b className="employee-required"> *</b>}</span><input name={field.key} type={field.type ?? "text"} defaultValue={recordModal.value[field.key] ?? ""} required={index === 0 || recordModal.section === "emergency" && field.key === "phone" || recordModal.section === "additional" && field.key === "value"} /></label>)}<div className="admin-modal-actions"><button className="btn" type="button" disabled={busy} onClick={() => setRecordModal(null)}>Batal</button><PendingButton className="btn primary" type="submit" busy={busy}>Simpan</PendingButton></div></form></section></div>}
      {confirmIntent && <ConfirmationModal title={confirmIntent.type === "delete-employee" ? "Hapus dari direktori?" : "Hapus data profil?"} description={confirmIntent.type === "delete-employee" ? `Hapus ${employee.fullName} dari direktori? Riwayat tetap disimpan.` : `Hapus ${recordSchemas[confirmIntent.section].label.toLowerCase()} ini dari profil?`} confirmLabel={confirmIntent.type === "delete-employee" ? "Hapus karyawan" : "Hapus data"} busy={busy} onCancel={() => setConfirmIntent(null)} onConfirm={() => void confirmDestructiveAction()} />}
      {pendingEmployeeAction && <ConfirmationModal title={pendingEmployeeAction.action === "transfer" ? "Konfirmasi transfer cabang" : "Konfirmasi perubahan status"} description={`Konfirmasi ${pendingEmployeeAction.action === "transfer" ? "transfer ke" : "perubahan status ke"} ${pendingEmployeeAction.destination} untuk ${employee.fullName}, efektif ${pendingEmployeeAction.payload.effectiveDate} WIB?`} confirmLabel="Konfirmasi" busy={busy} onCancel={() => setPendingEmployeeAction(null)} onConfirm={() => void confirmEmployeeAction()} />}
    </>
  );
}
