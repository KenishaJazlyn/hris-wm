"use client";

import { useEffect, useState } from "react";
import { AdminIcon, ConfirmationModal, EmptyState } from "@/components/admin-ui";
import { api } from "@/lib/api";
import type { Shift, ShiftPeriod } from "./page";

type Branch = { id: string; name: string; scheduleType?: string; status?: string };
type Employee = { id: string; name: string; branchId?: string; joinDate?: string };
type ShiftType = { code: string; name: string; start: string; end: string; off?: boolean };
type Entry = { employeeId: string; workDate: string; start: string; end: string; off: boolean; version: number };
type Props = {
  month: string; setMonth: (month: string) => void; branches: Branch[]; employees: Employee[];
  shifts: Shift[]; periods: ShiftPeriod[]; busy: boolean; actionError: string; canEdit: boolean; today: string;
  act: (operation: () => Promise<unknown>, success: string) => Promise<boolean>;
};
const defaults: ShiftType[] = [
  { code: "M", name: "Morning Shift", start: "08:00", end: "17:00" },
  { code: "A", name: "Afternoon Shift", start: "13:00", end: "21:00" },
  { code: "O", name: "Off", start: "", end: "", off: true },
];
const csvCell = (value: string) => '"' + value.replaceAll('"', '""') + '"';

function parseCSV(raw: string) {
  const input = raw.replace(/^\uFEFF/, "").trim();
  const separator = input.split(/\r?\n/, 1)[0].includes(";") ? ";" : ",";
  const rows: string[][] = [];
  let row: string[] = [], value = "", quoted = false;
  for (let i = 0; i < input.length; i++) {
    const char = input[i];
    if (char === '"') {
      if (quoted && input[i + 1] === '"') { value += '"'; i++; }
      else quoted = !quoted;
    } else if (!quoted && (char === separator || char === "\n")) {
      row.push(value.trim()); value = "";
      if (char === "\n") { rows.push(row); row = []; }
    } else value += char;
  }
  if (quoted) throw Error("Tanda kutip CSV tidak lengkap.");
  rows.push([...row, value.trim()]);
  return rows;
}

export function ShiftPlanner({ month, setMonth, branches, employees, shifts, periods, busy, actionError, canEdit, today, act }: Props) {
  const [branch, setBranch] = useState("");
  const [employeeId, setEmployeeId] = useState("");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [types, setTypes] = useState(defaults);
  const [edit, setEdit] = useState<{ employee: Employee; date: string; code: string } | null>(null);
  const [upload, setUpload] = useState(false);
  const [preview, setPreview] = useState<Entry[]>([]);
  const [error, setError] = useState("");
  const [reading, setReading] = useState(false);
  const [confirmPublish, setConfirmPublish] = useState(false);
  useEffect(() => {
    if (canEdit) api<{ items: ShiftType[] }>("attendance/shift-types")
      .then(result => setTypes([...defaults, ...(result.items ?? []).filter(type => !defaults.some(item => item.code === type.code))]))
      .catch(cause => setError(cause.message));
  }, [canEdit]);

  const monthly = branches.filter(item => item.scheduleType === "monthly" && (!item.status || item.status === "Active"));
  useEffect(() => {
    if (!branch && monthly.length === 1) setBranch(monthly[0].id);
  }, [branch, monthly.length, monthly[0]?.id]);
  const dates = Array.from({ length: new Date(+month.slice(0, 4), +month.slice(5), 0).getDate() }, (_, index) => month + "-" + String(index + 1).padStart(2, "0"));
  const offset = (new Date(dates[0] + "T12:00:00Z").getUTCDay() + 6) % 7;
  const weekdays = ["Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"];
  const scoped = (employees ?? []).filter(item => (!item.joinDate || item.joinDate <= dates[dates.length - 1]) && (branch ? item.branchId === branch : monthly.some(option => option.id === item.branchId)));
  const visible = scoped.filter(item => (item.name + " " + item.id).toLowerCase().includes(query.trim().toLowerCase()));
  const pageSize = 10;
  const pageCount = Math.max(1, Math.ceil(visible.length / pageSize));
  const currentPage = Math.min(page, pageCount);
  const visiblePage = visible.slice((currentPage - 1) * pageSize, currentPage * pageSize);
  const selected = visible.find(item => item.id === employeeId) ?? visible[0];
  const assigned = shifts.filter(item => item.workDate.startsWith(month) && monthly.some(option => option.id === item.branchId) && (!branch || item.branchId === branch));
  const byDate = new Map(assigned.map(item => [item.employeeId + "|" + item.workDate, item]));
  const draftPeriods = periods.filter(item => item.month.startsWith(month) && item.status === "Draft" && (!branch || item.branchId === branch));
  const published = new Set(periods.filter(item => item.month.startsWith(month) && item.status === "Published").map(item => item.branchId));
  const header = ["employee_id", "full_name", ...dates];
  const lookup = (employee: Employee, date: string) => byDate.get(employee.id + "|" + date);
  const shiftType = (shift?: Shift) => shift && types.find(type => shift.off ? type.off : !type.off && type.start === shift.start && type.end === shift.end);
  const editable = (employee: Employee, date: string) => canEdit && !busy && date >= today && (!employee.joinDate || date >= employee.joinDate) && !!employee.branchId && !published.has(employee.branchId);

  function download() {
    const lines = [header, ...scoped.map(employee => [employee.id, /^[=+\-@]/.test(employee.name) ? "'" + employee.name : employee.name, ...dates.map(date => date >= today && !published.has(employee.branchId ?? "") ? shiftType(lookup(employee, date))?.code ?? "" : "")])];
    const url = URL.createObjectURL(new Blob(["\uFEFF", lines.map(line => line.map(csvCell).join(";")).join("\r\n")], { type: "text/csv;charset=utf-8" }));
    const link = document.createElement("a");
    link.href = url; link.download = "monthly-shifts-" + month + ".csv"; document.body.appendChild(link); link.click(); link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  async function read(file?: File) {
    setError(""); setPreview([]);
    if (!file) return;
    setReading(true);
    try {
      if (file.size > 5 * 1024 * 1024) throw Error("Ukuran CSV maksimal 5 MB.");
      const [columns, ...rows] = parseCSV(await file.text());
      if (columns.length !== header.length || header.some((name, i) => columns[i] !== name)) throw Error("Kolom CSV tidak sesuai dengan template bulan ini.");
      const seen = new Set<string>();
      const entries: Entry[] = [];
      for (const [index, row] of rows.entries()) {
        const [id] = row;
        const employee = scoped.find(item => item.id === id);
        if (!employee || seen.has(id) || row.length !== header.length) throw Error("Data karyawan tidak valid atau duplikat di baris " + (index + 2) + ".");
        seen.add(id);
        for (const [i, date] of dates.entries()) {
          const code = row[i + 2].toUpperCase();
          const existing = lookup(employee, date);
          if (!editable(employee, date)) {
            if (code) throw Error(employee.name + " · " + date + ": tanggal terkunci.");
            continue;
          }
          if (!code) continue;
          const type = types.find(item => item.code === code);
          if (!type) throw Error(employee.name + " · " + date + ": isi kode shift yang valid.");
          entries.push({ employeeId: id, workDate: date, start: type.start, end: type.end, off: !!type.off, version: existing?.version ?? 0 });
        }
      }
      if (!entries.length) throw Error("Tidak ada shift baru untuk disimpan.");
      setPreview(entries);
    } catch (cause) { setError((cause as Error).message); }
    finally { setReading(false); }
  }

  function cell(employee: Employee, date: string, showDay = false) {
    const existing = lookup(employee, date);
    const type = shiftType(existing);
    const label = type?.code ?? (existing ? existing.start + "–" + existing.end : "–");
    const title = employee.name + " · " + date + " · " + (type?.name ?? label);
    const content = <>{showDay && <b>{Number(date.slice(-2))}</b>}<span>{label}</span></>;
    return editable(employee, date)
      ? <button type="button" className="attendance-shift-cell" aria-label={title} title={title} onClick={() => setEdit({ employee, date, code: type?.code ?? "" })}>{content}</button>
      : <div className="attendance-shift-cell is-readonly" title={title}>{content}</div>;
  }

  return <section className="panel attendance-planner">
    <div className="list-toolbar"><div><h2>Monthly Shift Planner</h2><p>{assigned.length} shift terisi · {draftPeriods.reduce((total, item) => total + item.shiftCount, 0)} shift draft</p></div></div>
    <div className="attendance-actions attendance-filters">
      <label>Period<input type="month" value={month} onChange={event => event.target.value && setMonth(event.target.value)} /></label>
      <label>Branch<select value={branch} onChange={event => { setBranch(event.target.value); setEmployeeId(""); setPage(1); }}><option value="">All branches</option>{monthly.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>
      <label className="ga-search"><AdminIcon name="search" /><input placeholder="Cari karyawan..." aria-label="Cari karyawan" value={query} onChange={event => { setQuery(event.target.value); setPage(1); }} /></label>
    </div>
    {canEdit && <div className="attendance-actions">
      <button className="btn" disabled={!scoped.length || busy} onClick={download}>Download Template</button>
      <button className="btn" disabled={!scoped.some(employee => employee.branchId && !published.has(employee.branchId)) || busy} onClick={() => { setPreview([]); setError(""); setUpload(true); }}>Upload CSV</button>
      <button className="btn primary" disabled={busy || !draftPeriods.length} onClick={() => { setError(""); setConfirmPublish(true); }}>Publish Schedule</button>
    </div>}
    {canEdit && (!scoped.length || (branch && published.has(branch))) && <p className="muted" role="status">{!monthly.length ? "Belum ada cabang aktif dengan Monthly Schedule." : !scoped.length ? "Belum ada employee aktif pada periode tersebut." : "Jadwal cabang ini sudah dipublikasi; upload CSV tidak tersedia."}</p>}
    <p className="muted">Pilih All branches untuk mengunduh atau mengunggah CSV seluruh cabang Monthly Schedule. Isi kode shift pada tanggal yang ingin disimpan; kosongkan tanggal lainnya. Klik tanggal untuk mengubah draft.</p>
    <div className="attendance-legend">{types.map(type => <span key={type.code}><b>{type.code}</b> {type.name}{type.off ? "" : " " + type.start + "–" + type.end}</span>)}</div>
    {(error || actionError) && !upload && !edit && <p className="form-error" role="alert">{error || actionError}</p>}
    {visible.length ? <>
      <div className="table-scroll attendance-matrix"><table><thead><tr><th>Employee</th>{dates.map(date => <th key={date}>{Number(date.slice(-2))}<small>{new Intl.DateTimeFormat("id-ID", { weekday: "short", timeZone: "UTC" }).format(new Date(date))}</small></th>)}</tr></thead>
        <tbody>{visiblePage.map(employee => <tr key={employee.id}><th scope="row">{employee.name}<small>{monthly.find(item => item.id === employee.branchId)?.name}</small></th>{dates.map(date => <td key={date}>{cell(employee, date)}</td>)}</tr>)}</tbody></table></div>
      <div className="admin-pagination table-pagination attendance-matrix-pagination"><span>{(currentPage - 1) * pageSize + 1}–{Math.min(currentPage * pageSize, visible.length)} dari {visible.length}</span><button className="btn" disabled={currentPage === 1} onClick={() => setPage(currentPage - 1)}>Sebelumnya</button><button className="btn" disabled={currentPage === pageCount} onClick={() => setPage(currentPage + 1)}>Berikutnya</button></div>
      <div className="attendance-planner-mobile"><label>Employee<select value={selected?.id} onChange={event => setEmployeeId(event.target.value)}>{visible.map(employee => <option key={employee.id} value={employee.id}>{employee.name}</option>)}</select></label>
        {selected && <div className="attendance-calendar-grid">{weekdays.map(day => <strong key={day}>{day}</strong>)}{Array.from({ length: offset }, (_, i) => <div key={"blank-" + i} />)}{dates.map(date => <div key={date}>{cell(selected, date, true)}</div>)}</div>}
      </div>
    </> : <EmptyState title="Tidak ada karyawan">Coba ubah filter cabang atau pencarian.</EmptyState>}
    {edit && <div className="admin-modal-backdrop"><section className="admin-modal" role="dialog" aria-modal="true" aria-labelledby="assign-shift-title">
      <div className="admin-modal-head"><div><h2 id="assign-shift-title">Assign Shift</h2><p>{edit.employee.name} · {edit.date}</p></div></div>
      <form onSubmit={event => {
        event.preventDefault();
        const type = types.find(item => item.code === edit.code);
        if (!type) return;
        const existing = lookup(edit.employee, edit.date);
        void act(() => api("attendance/shifts", "PUT", { employeeId: edit.employee.id, branchId: edit.employee.branchId, workDate: edit.date, start: type.start, end: type.end, off: !!type.off, version: existing?.version ?? 0 }), "Shift tersimpan sebagai draft.").then(ok => { if (ok) setEdit(null); });
      }}><label>Shift Type<select required value={edit.code} onChange={event => setEdit({ ...edit, code: event.target.value })}><option value="">Pilih shift</option>{types.map(type => <option key={type.code} value={type.code}>{type.code} · {type.name}{type.off ? "" : " (" + type.start + "–" + type.end + ")"}</option>)}</select></label>
      {actionError && <p className="form-error" role="alert">{actionError}</p>}
      <div className="admin-modal-actions"><button className="btn" type="button" disabled={busy} onClick={() => setEdit(null)}>Cancel</button><button className="btn primary" disabled={busy || !edit.code}>Save Shift</button></div></form>
    </section></div>}
    {upload && <div className="admin-modal-backdrop"><section className="admin-modal" role="dialog" aria-modal="true" aria-labelledby="upload-shift-title">
      <div className="admin-modal-head"><div><h2 id="upload-shift-title">Upload Monthly Shifts</h2><p>Isi kode shift untuk tanggal yang ingin disimpan. Kosongkan tanggal lampau atau yang tidak ingin diubah; kode pada draft yang sudah terisi akan mengganti shift tersebut.</p></div></div>
      <label>CSV file<input type="file" accept=".csv,text/csv" disabled={busy || reading} onChange={event => void read(event.target.files?.[0])} /></label>
      {(error || actionError) && <p className="form-error" role="alert">{error || actionError}</p>}
      {!!preview.length && <p role="status">{preview.length} shift siap disimpan sebagai draft, termasuk {preview.filter(entry => entry.version > 0).length} perubahan shift yang sudah terisi.</p>}
      <div className="admin-modal-actions"><button className="btn" disabled={busy || reading} onClick={() => { setUpload(false); setError(""); }}>Cancel</button><button className="btn primary" disabled={busy || reading || !preview.length} onClick={() => void act(async () => {
        const grouped = new Map<string, Entry[]>();
        for (const entry of preview) {
          const branchId = scoped.find(employee => employee.id === entry.employeeId)?.branchId;
          if (!branchId) throw Error("Cabang karyawan tidak ditemukan. Muat ulang halaman dan coba lagi.");
          grouped.set(branchId, [...(grouped.get(branchId) ?? []), entry]);
        }
        let completed = 0;
        for (const [branchId, entries] of grouped) {
          try { await api("attendance/shifts/import", "POST", { branchId, month, entries }); completed++; }
          catch (cause) { throw Error(`${completed} dari ${grouped.size} cabang berhasil diimpor. Cabang ${monthly.find(item => item.id === branchId)?.name ?? branchId} gagal: ${(cause as Error).message}`); }
        }
      }, "Shift diimpor sebagai draft.").then(ok => { if (ok) setUpload(false); })}>Save Draft</button></div>
    </section></div>}
    {confirmPublish && <ConfirmationModal title="Publikasikan jadwal?" description={`Jadwal untuk ${draftPeriods.map(item => item.branchName).join(", ")} akan dikunci setelah dipublikasikan.`} confirmLabel="Publikasikan" busy={busy} onCancel={() => setConfirmPublish(false)} onConfirm={() => {
      setConfirmPublish(false);
      void act(async () => {
        for (const period of draftPeriods) await api("attendance/periods/" + period.id + "/publish", "POST", { version: period.version });
      }, "Jadwal dipublikasikan.");
    }} />}
  </section>;
}
