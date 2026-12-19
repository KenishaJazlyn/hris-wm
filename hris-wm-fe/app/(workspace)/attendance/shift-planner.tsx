"use client";

import { useEffect, useMemo, useState } from "react";
import ExcelJS from "exceljs";
import { ConfirmationModal, EmptyState } from "@/components/admin-ui";
import { useToast } from "@/components/toast";
import { api } from "@/lib/api";
import type { Shift, ShiftPeriod } from "./page";

type Branch = { id: string; code?: string; name: string; scheduleType?: string; status?: string };
type TransferWindow = { fromBranchId: string; toBranchId: string; effectiveDate: string; status: string };
type Employee = {
  id: string;
  employeeCode?: string;
  name: string;
  branchId?: string;
  joinDate?: string;
  resignationDate?: string;
  transfers?: TransferWindow[];
};
type ShiftType = { code: string; name: string; start: string; end: string; off?: boolean };
type Entry = { employeeId: string; branchId: string; workDate: string; start: string; end: string; off: boolean; version: number };
type PublishPreview = { id: string; branchName: string; month: string; version: number; publishedVersion: number; employees: number; eligibleDates: number; missing: number; invalid: number; changed: number; attended: number; canPublish: boolean };
type Props = {
  month: string; setMonth: (month: string) => void; branches: Branch[]; employees: Employee[];
  shifts: Shift[]; periods: ShiftPeriod[]; busy: boolean; actionError: string; canEdit: boolean; today: string;
  act: (operation: () => Promise<unknown>, success: string) => Promise<boolean>;
};
const csvCell = (value: string) => '"' + value.replaceAll('"', '""') + '"';
const SHIFT_PALETTE = [
  { bg: "#e4f4eb", fg: "#236a4c", border: "#bfe3cf" },
  { bg: "#e9e5fa", fg: "#5941a0", border: "#d3cbf3" },
  { bg: "#e4effc", fg: "#1f5aa6", border: "#c4d9f5" },
  { bg: "#fff1dc", fg: "#9a5a12", border: "#f5d9ad" },
  { bg: "#fde7ee", fg: "#a23a5c", border: "#f5c6d5" },
  { bg: "#e0f5f5", fg: "#1d6f72", border: "#b8e3e4" },
  { bg: "#f3ecdf", fg: "#7a5a2c", border: "#e3d3b6" },
  { bg: "#eceffe", fg: "#3f4fb0", border: "#cfd5f8" },
];
const OFF_COLOR = { bg: "#e9edf3", fg: "#58677c", border: "#d6dde7" };

const shiftDayHeader = (date: string) =>
  `${date} ${new Intl.DateTimeFormat("en-GB", { weekday: "short", timeZone: "UTC" }).format(new Date(date + "T12:00:00Z"))}`;

function resolveEffectiveBranch(employee: Employee, date: string): string {
  const transfers = (employee.transfers ?? []).filter(t => t.status === "Scheduled" || t.status === "Applied");
  let nextTransfer: TransferWindow | undefined;
  let prevTransfer: TransferWindow | undefined;
  for (const t of transfers) {
    if (t.effectiveDate > date) {
      if (!nextTransfer || t.effectiveDate < nextTransfer.effectiveDate) nextTransfer = t;
    } else {
      if (!prevTransfer || t.effectiveDate > prevTransfer.effectiveDate) prevTransfer = t;
    }
  }
  if (nextTransfer) return nextTransfer.fromBranchId;
  if (prevTransfer) return prevTransfer.toBranchId;
  return employee.branchId ?? "";
}

function parseCSV(raw: string) {
  let src = raw.replace(/^\uFEFF/, "");
  const hint = src.match(/^sep=([;,])(?:\r\n|\n|\r)/i);
  let separator: string;
  if (hint) {
    separator = hint[1];
    src = src.slice(hint[0].length);
  } else {
    separator = src.split(/\r\n|\n|\r/, 1)[0].includes(";") ? ";" : ",";
  }
  const input = src.trim();
  if (!input) return [];
  const rows: string[][] = [];
  let row: string[] = [], value = "", quoted = false;
  for (let i = 0; i < input.length; i++) {
    const char = input[i];
    if (char === '"') {
      if (quoted && input[i + 1] === '"') { value += '"'; i++; }
      else quoted = !quoted;
    } else if (!quoted && (char === separator || char === "\n" || char === "\r")) {
      if (char === "\r" && input[i + 1] === "\n") i++;
      row.push(value.trim()); value = "";
      if (char !== separator) { rows.push(row); row = []; }
    } else value += char;
  }
  if (quoted) throw Error("Tanda kutip CSV tidak lengkap.");
  rows.push([...row, value.trim()]);
  return rows;
}

export function ShiftPlanner({ month, setMonth, branches, employees, shifts, periods, busy, actionError, canEdit, today, act }: Props) {
  const toast = useToast();
  const [branch, setBranch] = useState("");
  const [employeeId, setEmployeeId] = useState("");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [types, setTypes] = useState<ShiftType[]>([]);
  const [edit, setEdit] = useState<{ employee: Employee; date: string; branchId: string; code: string } | null>(null);
  const [upload, setUpload] = useState(false);
  const [preview, setPreview] = useState<Entry[]>([]);
  const [previewIssues, setPreviewIssues] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [reading, setReading] = useState(false);
  const [confirmPublish, setConfirmPublish] = useState(false);
  const [publishPreview, setPublishPreview] = useState<PublishPreview[]>([]);
  const [previewBusy, setPreviewBusy] = useState(false);
  const [batchMode, setBatchMode] = useState(false);
  const [selectedCells, setSelectedCells] = useState<Record<string, { employeeId: string; branchId: string; workDate: string; version: number }>>({});
  const [batchCode, setBatchCode] = useState("");
  const [pendingDrafts, setPendingDrafts] = useState<Record<string, { employeeId: string; branchId: string; workDate: string; code: string; version: number }>>({});
  const [pendingNav, setPendingNav] = useState<{ type: "month" | "branch"; value: string } | null>(null);

  useEffect(() => {
    if (canEdit) api<{ items: ShiftType[] }>("attendance/shift-types")
      .then(result => setTypes(result.items ?? []))
      .catch(cause => { setError(cause.message); toast(cause.message, "error"); });
  }, [canEdit, toast]);

  const monthly = useMemo(
    () => branches.filter(item => item.scheduleType === "monthly" && (!item.status || item.status === "Active")),
    [branches],
  );
  const branchNameById = useMemo(() => new Map(branches.map(b => [b.id, b.name])), [branches]);
  const monthlyIds = useMemo(() => new Set(monthly.map(b => b.id)), [monthly]);

  useEffect(() => {
    if (!branch && monthly.length === 1) setBranch(monthly[0].id);
  }, [branch, monthly.length, monthly[0]?.id]);

  const dates = useMemo(
    () => Array.from({ length: new Date(+month.slice(0, 4), +month.slice(5), 0).getDate() }, (_, index) => month + "-" + String(index + 1).padStart(2, "0")),
    [month],
  );
  const offset = (new Date(dates[0] + "T12:00:00Z").getUTCDay() + 6) % 7;
  const weekdays = ["Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"];

  const eligibilityReason = (employee: Employee, date: string): string | null => {
    if (employee.joinDate && date < employee.joinDate) return "Belum bergabung";
    if (employee.resignationDate && date >= employee.resignationDate) return "Sudah resign";
    const effBranch = resolveEffectiveBranch(employee, date);
    if (!effBranch) return "Cabang belum ditetapkan";
    if (!monthlyIds.has(effBranch)) return "Bukan cabang Monthly Schedule";
    if (branch && effBranch !== branch) return `Transfer / di ${branchNameById.get(effBranch) ?? effBranch}`;
    if (date < today) return "Sudah lewat";
    return null;
  };

  const employeeInScope = (employee: Employee) => {
    if (employee.joinDate && employee.joinDate > dates[dates.length - 1]) return false;
    return dates.some(date => {
      if (employee.joinDate && date < employee.joinDate) return false;
      if (employee.resignationDate && date >= employee.resignationDate) return false;
      const effBranch = resolveEffectiveBranch(employee, date);
      return branch ? effBranch === branch : monthlyIds.has(effBranch);
    });
  };

  const scoped = useMemo(
    () => (employees ?? []).filter(employeeInScope),
    [employees, dates, branch, monthlyIds],
  );
  const visible = scoped.filter(item => ((item.name + " " + (item.employeeCode ?? "") + " " + item.id).toLowerCase().includes(query.trim().toLowerCase())));
  const pageSize = 10;
  const pageCount = Math.max(1, Math.ceil(visible.length / pageSize));
  const currentPage = Math.min(page, pageCount);
  const visiblePage = visible.slice((currentPage - 1) * pageSize, currentPage * pageSize);
  const selected = visible.find(item => item.id === employeeId) ?? visible[0];
  const assigned = shifts.filter(item => item.workDate.startsWith(month) && monthlyIds.has(item.branchId) && (!branch || item.branchId === branch));
  const byDate = useMemo(() => new Map(assigned.map(item => [item.employeeId + "|" + item.workDate, item])), [assigned]);
  const draftPeriods = periods.filter(item => item.month.startsWith(month) && (item.status === "Draft" || item.version > item.publishedVersion) && (!branch || item.branchId === branch));
  const header = ["employee_id", "full_name", ...dates.map(shiftDayHeader)];
  const lookup = (employee: Employee, date: string) => byDate.get(employee.id + "|" + date);
  const shiftType = (shift?: Shift) => shift && types.find(type => shift.off ? type.off : !type.off && type.start === shift.start && type.end === shift.end);
  const editable = (employee: Employee, date: string) => canEdit && !busy && eligibilityReason(employee, date) === null;

  const colorFor = (type?: ShiftType) => {
    if (!type) return undefined;
    if (type.off) return OFF_COLOR;
    const index = types.filter(item => !item.off).findIndex(item => item.code === type.code);
    return SHIFT_PALETTE[(index < 0 ? 0 : index) % SHIFT_PALETTE.length];
  };
  const colorStyle = (type?: ShiftType): React.CSSProperties | undefined => {
    const color = colorFor(type);
    return color ? { background: color.bg, color: color.fg, borderColor: color.border } : undefined;
  };

  function download() {
    const lines = [
      header,
      ...scoped.map(employee => [
        employee.employeeCode ?? employee.id,
        /^[=+\-@]/.test(employee.name) ? "'" + employee.name : employee.name,
        ...dates.map(() => ""),
      ]),
    ];
    const csv = "sep=;\r\n" + lines.map(line => line.map(csvCell).join(";")).join("\r\n") + "\r\n";
    const url = URL.createObjectURL(new Blob(["\uFEFF", csv], { type: "text/csv;charset=utf-8" }));
    const link = document.createElement("a");
    link.href = url; link.download = "People_Space_Shift_Template_" + month + ".csv"; document.body.appendChild(link); link.click(); link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  async function downloadExcel() {
    const workbook = new ExcelJS.Workbook();
    const sheet = workbook.addWorksheet("Shifts");
    sheet.addRow(header);
    for (const employee of scoped) {
      sheet.addRow([
        employee.employeeCode ?? employee.id,
        employee.name,
        ...dates.map(() => ""),
      ]);
    }
    sheet.getRow(1).font = { bold: true };
    const buffer = await workbook.xlsx.writeBuffer();
    const url = URL.createObjectURL(new Blob([buffer], { type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" }));
    const link = document.createElement("a");
    link.href = url; link.download = "People_Space_Shift_Template_" + month + ".xlsx"; document.body.appendChild(link); link.click(); link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  async function read(file?: File) {
    setError(""); setPreview([]); setPreviewIssues([]);
    if (!file) return;
    setReading(true);
    try {
      if (file.size > 5 * 1024 * 1024) throw Error("Ukuran file maksimal 5 MB.");
      const lowerName = file.name.toLowerCase();
      let allRows: string[][] = [];
      if (lowerName.endsWith(".xlsx")) {
        const workbook = new ExcelJS.Workbook();
        await workbook.xlsx.load(await file.arrayBuffer());
        const sheet = workbook.worksheets[0];
        if (!sheet) throw Error("Sheet Excel tidak ditemukan.");
        sheet.eachRow({ includeEmpty: false }, row => {
          const vals = Array.isArray(row.values) ? row.values.slice(1) : [];
          allRows.push(vals.map(v => (v === null || v === undefined ? "" : String(v).trim())));
        });
      } else if (lowerName.endsWith(".csv")) {
        allRows = parseCSV(await file.text());
      } else {
        throw Error("Format file tidak didukung. Gunakan file .xlsx atau .csv.");
      }
      if (!allRows.length) throw Error("File kosong.");
      const [columns, ...rows] = allRows;
      const expected = header.map(h => h.toLowerCase());
      const normalized = columns.map(h => h.trim().toLowerCase());
      if (normalized.length !== expected.length || expected.some((name, i) => normalized[i] !== name)) {
        throw Error("Kolom CSV tidak sesuai dengan template bulan ini. Unduh template untuk bulan yang dipilih dan jangan ubah header tanggal.");
      }
      const seen = new Set<string>();
      const issues: string[] = [];
      const entries: Entry[] = [];
      for (const [index, row] of rows.entries()) {
        const rawId = (row[0] ?? "").trim();
        const employee = scoped.find(item => item.id === rawId || item.employeeCode === rawId);
        if (!employee || seen.has(employee.id) || row.length !== expected.length) {
          issues.push(`Baris ${index + 2}: ${!employee ? "Employee ID tidak ada dalam scope branch/bulan." : seen.has(employee.id) ? "Employee ID duplikat." : "Jumlah kolom tidak sesuai."}`);
          continue;
        }
        seen.add(employee.id);
        for (const [i, date] of dates.entries()) {
          const rawCode = (row[i + 2] ?? "").trim();
          const existing = lookup(employee, date);
          if (!rawCode) {
            if (editable(employee, date)) issues.push(`Baris ${index + 2} · ${date}: kode wajib diisi; gunakan O untuk Off.`);
            continue;
          }
          if (!editable(employee, date)) {
            issues.push(`Baris ${index + 2} · ${date}: tanggal tidak eligible atau sudah terkunci.`);
            continue;
          }
          const lower = rawCode.toLowerCase();
          const type = types.find(item => item.code.toLowerCase() === lower || item.name.toLowerCase() === lower);
          if (!type) { issues.push(`Baris ${index + 2} · ${date}: kode ${rawCode} tidak dikenal.`); continue; }
          entries.push({ employeeId: employee.id, branchId: resolveEffectiveBranch(employee, date), workDate: date, start: type.start, end: type.end, off: !!type.off, version: existing?.version ?? 0 });
        }
      }
      for (const employee of scoped) if (!seen.has(employee.id)) issues.push(`Employee ID ${employee.employeeCode ?? employee.id} (${employee.name}) tidak ada di CSV.`);
      setPreviewIssues(issues);
      if (!entries.length && !issues.length) throw Error("Tidak ada shift untuk disimpan.");
      setPreview(entries);
    } catch (cause) { const msg = (cause as Error).message; setError(msg); toast(msg, "error"); }
    finally { setReading(false); }
  }

  async function openPublishPreview() {
    setError(""); setPreviewBusy(true);
    try {
      const summaries = await Promise.all(draftPeriods.map(period => api<PublishPreview>(`attendance/periods/${period.id}/publish-preview`)));
      setPublishPreview(summaries); setConfirmPublish(true);
    } catch (cause) { const msg = (cause as Error).message; setError(msg); toast(msg, "error"); }
    finally { setPreviewBusy(false); }
  }

  const pendingEntries = Object.values(pendingDrafts);
  const selectedEntries = Object.values(selectedCells);

  useEffect(() => {
    if (!pendingEntries.length) return;
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [pendingEntries.length]);

  useEffect(() => {
    if (!batchCode && types.length > 0) setBatchCode(types[0].code);
  }, [batchCode, types]);

  function toggleBatchCell(employee: Employee, date: string) {
    if (!editable(employee, date)) return;
    const key = `${employee.id}|${date}`;
    const existing = lookup(employee, date);
    setSelectedCells(prev => {
      if (prev[key]) {
        const next = { ...prev };
        delete next[key];
        return next;
      }
      return {
        ...prev,
        [key]: {
          employeeId: employee.id,
          branchId: resolveEffectiveBranch(employee, date),
          workDate: date,
          version: existing?.version ?? 0,
        },
      };
    });
  }

  function toggleEmployeeRow(employee: Employee) {
    if (!batchMode) return;
    const eligibleDates = dates.filter(date => editable(employee, date));
    if (!eligibleDates.length) return;
    const allSelected = eligibleDates.every(date => Boolean(selectedCells[`${employee.id}|${date}`]));
    setSelectedCells(prev => {
      const next = { ...prev };
      for (const date of eligibleDates) {
        const key = `${employee.id}|${date}`;
        if (allSelected) {
          delete next[key];
        } else {
          const existing = lookup(employee, date);
          next[key] = {
            employeeId: employee.id,
            branchId: resolveEffectiveBranch(employee, date),
            workDate: date,
            version: existing?.version ?? 0,
          };
        }
      }
      return next;
    });
  }

  function applyBatchToSelection() {
    if (!batchCode || !selectedEntries.length) return;
    setPendingDrafts(prev => {
      const next = { ...prev };
      for (const entry of selectedEntries) {
        const key = `${entry.employeeId}|${entry.workDate}`;
        next[key] = { ...entry, code: batchCode };
      }
      return next;
    });
    setSelectedCells({});
  }

  function saveBatchDrafts() {
    if (!pendingEntries.length) return;
    void act(
      () => api("attendance/shifts/draft", "POST", { month, branchId: branch, entries: pendingEntries }),
      `${pendingEntries.length} sel shift tersimpan sebagai draft.`,
    ).then(ok => {
      if (ok) {
        setPendingDrafts({});
        setSelectedCells({});
        setBatchMode(false);
      }
    });
  }

  function requestScopeChange(type: "month" | "branch", value: string) {
    if (pendingEntries.length > 0) {
      setPendingNav({ type, value });
      return;
    }
    setSelectedCells({});
    if (type === "month") {
      setMonth(value);
      setPage(1);
    } else {
      setBranch(value);
      setEmployeeId("");
      setPage(1);
    }
  }

  function cell(employee: Employee, date: string, showDay = false) {
    const reason = eligibilityReason(employee, date);
    const existing = lookup(employee, date);
    const key = `${employee.id}|${date}`;
    const staged = pendingDrafts[key];
    const type = staged ? types.find(item => item.code === staged.code) : shiftType(existing);
    const isEditable = canEdit && !busy && reason === null;
    const isSelected = batchMode && Boolean(selectedCells[key]);
    const label = type?.code ?? (existing ? existing.start + "–" + existing.end : "–");
    const title = `${employee.name} (${employee.employeeCode ?? employee.id}) · ${date} · ${reason ?? (type?.name ?? (existing ? label : "Not assigned"))}${staged ? " (Draft belum disimpan)" : ""}`;
    const content = <>{showDay && <b>{Number(date.slice(-2))}</b>}<span>{label}</span></>;
    const style = reason && !existing ? undefined : colorStyle(type);
    const cls = [
      "attendance-shift-cell",
      type ? "has-shift" : "is-unscheduled",
      type?.off ? "is-off" : "",
      reason !== null ? "is-ineligible" : "",
      staged ? "is-draft" : "",
      isSelected ? "is-batch-selected" : "",
    ].filter(Boolean).join(" ");

    return isEditable
      ? <button
          type="button"
          className={cls}
          style={style}
          aria-label={title}
          aria-pressed={batchMode ? isSelected : undefined}
          title={title}
          onClick={() => {
            if (batchMode) {
              toggleBatchCell(employee, date);
              return;
            }
            setEdit({
              employee,
              date,
              branchId: resolveEffectiveBranch(employee, date),
              code: type?.code ?? "",
            });
          }}
        >{content}</button>
      : <div className={`${cls} is-readonly`} style={style} title={title}>{content}</div>;
  }

  return <section className="panel attendance-planner">
    <div className="list-toolbar">
      <div>
        <h2>Monthly Shift Planner</h2>
        <p>{assigned.length} shift terisi · {draftPeriods.reduce((total, item) => total + item.shiftCount, 0)} shift draft/revisi</p>
      </div>
    </div>
    <div className="attendance-actions attendance-filters">
      <label>Period<input type="month" value={month} onChange={event => { if (event.target.value) requestScopeChange("month", event.target.value); }} /></label>
      <label>Branch<select value={branch} onChange={event => requestScopeChange("branch", event.target.value)}><option value="">All branches</option>{monthly.map(item => <option key={item.id} value={item.id}>{item.code ? `${item.code} · ${item.name}` : item.name}</option>)}</select></label>
      <label className="ga-search">Search<input placeholder="Cari nama atau Employee ID..." aria-label="Cari karyawan" value={query} onChange={event => { setQuery(event.target.value); setPage(1); }} /></label>
    </div>
    {canEdit && <div className="attendance-actions">
      <button type="button" className={`btn${batchMode ? " primary" : ""}`} disabled={!scoped.length || !types.length || busy} onClick={() => { setBatchMode(prev => !prev); setSelectedCells({}); }}>
        {batchMode ? "Selesai Mode Batch" : "Pilih Banyak (Batch)"}
      </button>
      <button type="button" className="btn" disabled={!scoped.length || !types.length || busy} onClick={() => void downloadExcel()}>Download Excel</button>
      <button type="button" className="btn" disabled={!scoped.length || !types.length || busy} onClick={download}>Download CSV</button>
      <button type="button" className="btn" disabled={!types.length || !scoped.length || busy} onClick={() => { setPreview([]); setPreviewIssues([]); setError(""); setUpload(true); }}>Upload CSV</button>
      <button type="button" className="btn primary" disabled={busy || previewBusy || !draftPeriods.length || pendingEntries.length > 0} onClick={() => void openPublishPreview()}>{previewBusy ? "Memeriksa…" : "Publish Schedule"}</button>
    </div>}
    {canEdit && (batchMode || pendingEntries.length > 0) && (
      <div className="attendance-batch-bar" role="region" aria-label="Batch assignment">
        <div className="attendance-batch-summary">
          <strong>Mode Batch</strong>
          <span>{selectedEntries.length} sel dipilih · {pendingEntries.length} perubahan draft belum disimpan</span>
        </div>
        <div className="attendance-batch-controls">
          <label aria-label="Pilih tipe shift batch">
            <select value={batchCode} onChange={event => setBatchCode(event.target.value)} disabled={busy || !types.length}>
              {types.map(type => <option key={type.code} value={type.code}>{type.code} · {type.name}{type.off ? " (Off)" : ` (${type.start}–${type.end})`}</option>)}
            </select>
          </label>
          <button type="button" className="btn" disabled={busy || !selectedEntries.length || !batchCode} onClick={applyBatchToSelection}>Terapkan ke Pilihan</button>
          {selectedEntries.length > 0 && <button type="button" className="btn" disabled={busy} onClick={() => setSelectedCells({})}>Reset Pilihan</button>}
          {pendingEntries.length > 0 && <>
            <button type="button" className="btn" disabled={busy} onClick={() => setPendingDrafts({})}>Batal Perubahan</button>
            <button type="button" className="btn primary" disabled={busy} onClick={saveBatchDrafts}>{busy ? "Menyimpan…" : `Save Draft (${pendingEntries.length})`}</button>
          </>}
        </div>
      </div>
    )}
    {canEdit && !scoped.length && <p className="muted" role="status">{!monthly.length ? "Belum ada cabang aktif dengan Monthly Schedule." : "Belum ada employee aktif pada periode tersebut."}</p>}
    {periods.some(item => item.month.startsWith(month) && item.status === "Published" && item.version > item.publishedVersion && (!branch || item.branchId === branch)) && <p className="attendance-alert" role="status">Ada revisi draft. My Shift dan attendance tetap memakai versi published sebelumnya sampai re-publish.</p>}
    <p className="muted">Perubahan disimpan sebagai draft. Hanya cabang aktif dengan Monthly Schedule yang ditampilkan. Klik tanggal untuk menetapkan atau mengosongkan shift.</p>
    <div className="attendance-legend">
      {types.map(type => <span key={type.code}><b className="attendance-legend-code" style={colorStyle(type)}>{type.code}</b> {type.name}{type.off ? "" : " " + type.start + "–" + type.end}</span>)}
      <span><b className="attendance-legend-code is-unscheduled">–</b> Not assigned</span>
      <span><b className="attendance-legend-code is-ineligible">×</b> Tidak eligible</span>
    </div>
    {(error || actionError) && !upload && !edit && <p className="form-error" role="alert">{error || actionError}</p>}
    {visible.length ? <>
      <div className="table-scroll attendance-matrix"><table><thead><tr><th>Employee</th>{dates.map(date => <th key={date}>{Number(date.slice(-2))}<small>{new Intl.DateTimeFormat("id-ID", { weekday: "short", timeZone: "UTC" }).format(new Date(date))}</small></th>)}</tr></thead>
        <tbody>{visiblePage.map(employee => <tr key={employee.id}>
          <th scope="row">
            {batchMode ? (
              <button type="button" className="attendance-row-select" onClick={() => toggleEmployeeRow(employee)} title="Pilih/batal semua tanggal eligible karyawan ini">
                <span>{employee.name}</span>
                <small>{employee.employeeCode ?? employee.id} · {monthly.find(item => item.id === resolveEffectiveBranch(employee, dates[0]))?.name ?? branchNameById.get(employee.branchId ?? "") ?? ""}</small>
              </button>
            ) : (
              <>
                <span>{employee.name}</span>
                <small>{employee.employeeCode ?? employee.id} · {monthly.find(item => item.id === resolveEffectiveBranch(employee, dates[0]))?.name ?? branchNameById.get(employee.branchId ?? "") ?? ""}</small>
              </>
            )}
          </th>
          {dates.map(date => <td key={date}>{cell(employee, date)}</td>)}
        </tr>)}</tbody></table></div>
      <div className="admin-pagination table-pagination attendance-matrix-pagination"><span>{(currentPage - 1) * pageSize + 1}–{Math.min(currentPage * pageSize, visible.length)} dari {visible.length}</span><button className="btn" disabled={currentPage === 1} onClick={() => setPage(currentPage - 1)}>Sebelumnya</button><button className="btn" disabled={currentPage === pageCount} onClick={() => setPage(currentPage + 1)}>Berikutnya</button></div>
      <div className="attendance-planner-mobile"><label>Employee<select value={selected?.id} onChange={event => setEmployeeId(event.target.value)}>{visible.map(employee => <option key={employee.id} value={employee.id}>{employee.name} ({employee.employeeCode ?? employee.id})</option>)}</select></label>
        {selected && <div className="attendance-calendar-grid">{weekdays.map(day => <strong key={day}>{day}</strong>)}{Array.from({ length: offset }, (_, i) => <div key={"blank-" + i} />)}{dates.map(date => <div key={date}>{cell(selected, date, true)}</div>)}</div>}
      </div>
    </> : <EmptyState title="Tidak ada karyawan">Coba ubah filter cabang atau pencarian.</EmptyState>}
    {edit && <div className="admin-modal-backdrop"><section className="admin-modal" role="dialog" aria-modal="true" aria-labelledby="assign-shift-title">
      <div className="admin-modal-head"><div><h2 id="assign-shift-title">Assign Shift</h2><p>{edit.employee.name} ({edit.employee.employeeCode ?? edit.employee.id}) · {edit.date}</p></div></div>
      <form onSubmit={event => {
        event.preventDefault();
        const existing = lookup(edit.employee, edit.date);
        if (!edit.code) {
          if (!existing) { setEdit(null); return; }
          void act(
            () => api("attendance/shifts", "PUT", { employeeId: edit.employee.id, branchId: edit.branchId, workDate: edit.date, clear: true, version: existing.version }),
            "Shift dikosongkan ke Not assigned.",
          ).then(ok => { if (ok) setEdit(null); });
          return;
        }
        const type = types.find(item => item.code === edit.code);
        if (!type) return;
        void act(
          () => api("attendance/shifts", "PUT", { employeeId: edit.employee.id, branchId: edit.branchId, workDate: edit.date, start: type.start, end: type.end, off: !!type.off, version: existing?.version ?? 0 }),
          "Shift tersimpan sebagai draft.",
        ).then(ok => { if (ok) setEdit(null); });
      }}><label>Shift Type<select value={edit.code} onChange={event => setEdit({ ...edit, code: event.target.value })}><option value="">Not assigned</option>{types.map(type => <option key={type.code} value={type.code}>{type.code} · {type.name}{type.off ? " (Off)" : " (" + type.start + "–" + type.end + ")"}</option>)}</select></label>
      <p className="muted">Menyimpan akan langsung memperbarui draft untuk karyawan dan tanggal ini.</p>
      {actionError && <p className="form-error" role="alert">{actionError}</p>}
      <div className="admin-modal-actions"><button className="btn" type="button" disabled={busy} onClick={() => setEdit(null)}>Cancel</button><button className="btn primary" disabled={busy}>Save Shift</button></div></form>
    </section></div>}
    {upload && <div className="admin-modal-backdrop"><section className="admin-modal" role="dialog" aria-modal="true" aria-labelledby="upload-shift-title">
      <div className="admin-modal-head"><div><h2 id="upload-shift-title">Upload Monthly Shifts</h2><p>Gunakan template hasil unduhan bulan ini (delimiter titik koma atau koma). Isi setiap tanggal eligible dengan kode shift 1 huruf (gunakan O untuk Off).</p></div></div>
      <div className="attendance-alert"><strong>Template columns</strong><br />employee_id · full_name · {shiftDayHeader(dates[0])} · … · {shiftDayHeader(dates[dates.length - 1])} ({dates.length} kolom tanggal)</div>
      <label>Excel / CSV file<input type="file" accept=".xlsx,.csv,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" disabled={busy || reading} onChange={event => void read(event.target.files?.[0])} /></label>
      {(error || actionError) && <p className="form-error" role="alert">{error || actionError}</p>}
      {(preview.length > 0 || previewIssues.length > 0) && <p role="status">Preview: {preview.length} shift valid · {previewIssues.length} error. {preview.filter(entry => entry.version > 0).length} shift terisi akan diperbarui.</p>}
      {previewIssues.length > 0 && <div className="form-error" role="alert">{previewIssues.map((issue, index) => <p key={index}>{issue}</p>)}</div>}
      {!!preview.length && <div className="table-scroll"><table><thead><tr><th>Employee</th><th>Tanggal</th><th>Shift</th><th>Status</th></tr></thead><tbody>{preview.slice(0, 100).map(entry => <tr key={entry.employeeId + entry.workDate}><td>{scoped.find(employee => employee.id === entry.employeeId)?.name}</td><td>{entry.workDate}</td><td>{entry.off ? "O · Off" : `${entry.start}–${entry.end}`}</td><td>{entry.version ? "Update" : "New"}</td></tr>)}</tbody></table>{preview.length > 100 && <p>Menampilkan 100 dari {preview.length} shift.</p>}</div>}
      <div className="admin-modal-actions"><button className="btn" disabled={busy || reading} onClick={() => { setUpload(false); setError(""); }}>Cancel</button><button className="btn primary" disabled={busy || reading || !preview.length || !!previewIssues.length} onClick={() => void act(() => api("attendance/shifts/import", "POST", { branchId: branch, month, entries: preview }), "Shift diimpor sebagai draft.").then(ok => { if (ok) setUpload(false); })}>Save Draft</button></div>
    </section></div>}
    {confirmPublish && <ConfirmationModal title="Publikasikan jadwal?" description="Periksa kelengkapan dan dampak perubahan sebelum menerbitkan roster resmi." confirmLabel="Publikasikan" busy={busy} confirmDisabled={publishPreview.some(item => !item.canPublish)} onCancel={() => setConfirmPublish(false)} onConfirm={() => {
      void act(async () => {
        let skippedAttendedShifts = 0;
        for (const item of publishPreview) {
          const result = await api<{ skippedAttendedShifts: number }>("attendance/periods/" + item.id + "/publish", "POST", { version: item.version });
          skippedAttendedShifts += result.skippedAttendedShifts ?? 0;
        }
        return { skippedAttendedShifts };
      }, "Jadwal dipublikasikan.").then(ok => { if (ok) setConfirmPublish(false); });
    }}><div>{publishPreview.map(item => <div key={item.id}><strong>{item.branchName} · {item.month}</strong><p>{item.employees} employee · {item.eligibleDates} tanggal eligible · {item.missing} sel kosong · {item.invalid} sel invalid · {item.changed} shift berubah</p><p>Versi draft {item.version} → published {item.publishedVersion || "belum ada"}. {item.publishedVersion ? "Ini akan mengganti roster resmi untuk tanggal terkait." : "Ini publikasi pertama."}</p>{item.attended > 0 && <p className="attendance-alert">{item.attended} perubahan pada tanggal dengan presensi akan dilewati. Shift resmi dan riwayat pada tanggal itu tetap seperti sebelumnya; tanggal lain tetap diterbitkan.</p>}{!item.canPublish && <p className="form-error">Publish diblokir. Lengkapi tanggal eligible dan perbaiki sel invalid.</p>}</div>)}{publishPreview.length > 1 && <p className="attendance-alert">Cabang dipublikasikan satu per satu; jika salah satu gagal, cabang yang sudah berhasil tetap terbit.</p>}</div></ConfirmationModal>}
    {pendingNav && (
      <ConfirmationModal
        title="Buang perubahan draft?"
        description={`Ada ${pendingEntries.length} perubahan draft yang belum disimpan. Pindah filter akan membuang perubahan tersebut.`}
        confirmLabel="Buang & Pindah"
        onCancel={() => setPendingNav(null)}
        onConfirm={() => {
          const next = pendingNav;
          setPendingDrafts({});
          setSelectedCells({});
          setPendingNav(null);
          if (next.type === "month") {
            setMonth(next.value);
            setPage(1);
          } else {
            setBranch(next.value);
            setEmployeeId("");
            setPage(1);
          }
        }}
      />
    )}
  </section>;
}
