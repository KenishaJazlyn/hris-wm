"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { useCallback, useEffect, useRef, useState } from "react";
import jsQR from "jsqr";
import { api, downloadAttendanceReportExport, type User } from "@/lib/api";
import { QRGraphic } from "@/components/attendance-qr";
import { useIsMobile } from "@/lib/use-is-mobile";
import { AdminIcon, EmptyState, LoadingState } from "@/components/admin-ui";
import { useToast } from "@/components/toast";
import { PageHeading } from "@/components/workspace";
import { ShiftPlanner } from "./shift-planner";
import "./attendance.css";

export type Shift = { id: string; employeeId?: string; employeeName?: string; workDate: string; branchId: string; branchName?: string; start: string; end: string; off: boolean; version: number; radiusM?: number };
type ClockEvent = { id: string; workDate: string; type: "IN" | "OUT"; at: string; distanceM: number; late?: boolean; earlyOut?: boolean };
type ClockPreview = { type: "IN" | "OUT"; qrValue: string; latitude: number; longitude: number; accuracyM: number; branchId: string; branchName: string; workDate: string; shiftStart: string; shiftEnd: string; distanceM: number; radiusM: number; locationValid: boolean; eligible: boolean; clockInAt?: string | null; message: string };
type Correction = { id: string; employeeId: string; employeeName: string; branchName?: string; workDate: string; type: "IN" | "OUT"; requestedTime: string; reason: string; status: string; reviewNote: string; reviewerName?: string; reviewedAt?: string | null; createdAt?: string; version: number };
type Location = { branchId: string; branchName: string; latitude: number; longitude: number; radiusM: number };
type ReportRow = { employeeId: string; employeeName: string; workDate: string; branchId: string; branchName: string; shiftStart: string; shiftEnd: string; off: boolean; scheduled?: boolean; unscheduled?: boolean; clockIn: string; clockOut: string; status: string };
type MonthlyEmployee = { employeeId: string; employeeName: string; branchId: string; branchName: string; workdays: number; present: number; late: number; earlyOut: number; absent: number; off: number; incomplete: number; unscheduled: number };
type Report = { items: ReportRow[]; summary: Record<string, number>; monthlyEmployees: MonthlyEmployee[]; metricsAvailable: { late: boolean; earlyOut: boolean; unscheduled: boolean }; truncated: boolean };
type AttendanceLog = { id: string; employeeId: string; employeeName: string; workDate: string; branchId: string; branchName: string; type: "IN" | "OUT"; at: string; distanceM: number; accuracyM: number };
export type ShiftPeriod = { id: string; branchId: string; branchName: string; month: string; status: "Draft" | "Published"; version: number; publishedVersion: number; shiftCount: number };
type CorrectionEvent = { id: string; action: string; toStatus: string; note: string; actor: string; createdAt: string };
type Me = { month: string; shifts: Shift[]; events: ClockEvent[]; corrections: Correction[] };
const managementTabs = [["requests", "Attendance Request"], ["logs", "Attendance Logs"], ["report", "Attendance Report"], ["qr", "Branch QR"], ["schedule", "Shift Management"]] as const;
const monthNow = () => new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Jakarta", year: "numeric", month: "2-digit" }).format(new Date()).slice(0, 7);
const dayNow = () => new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Jakarta", year: "numeric", month: "2-digit", day: "2-digit" }).format(new Date());
const dayYesterday = () => new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Jakarta", year: "numeric", month: "2-digit", day: "2-digit" }).format(new Date(Date.now() - 86400000));
const timeNowWIB = () => new Intl.DateTimeFormat("en-GB", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).format(new Date());
const formatTime = (value: string) => new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
const formatDateTimeWIB = (value: string) => new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value)) + " WIB";
const formatAttendanceDate = (value: string) => new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", weekday: "long", day: "numeric", month: "long", year: "numeric" }).format(new Date(`${value}T12:00:00+07:00`));

function AttendanceTable<T>({ rows, searchText, head, renderRow, empty, className, query = "", onQueryChange }: { rows: T[]; searchText: (row: T) => string; head: ReactNode; renderRow: (row: T) => ReactNode; empty: string; className?: string; query?: string; onQueryChange?: (query: string) => void }) {
  const [page, setPage] = useState(1);
  const size = 10;
  const filtered = rows.filter(row => searchText(row).toLowerCase().includes(query.trim().toLowerCase()));
  const last = Math.max(1, Math.ceil(filtered.length / size));
  const current = Math.min(page, last);
  return <div className={className}>{onQueryChange && <div className="attendance-filters"><div className="attendance-search-field"><AdminIcon name="search" /><input aria-label="Cari data" placeholder="Cari data..." value={query} onChange={event => { onQueryChange(event.target.value); setPage(1); }} /></div></div>}{filtered.length ? <><div className="table-scroll"><table>{head}<tbody>{filtered.slice((current - 1) * size, current * size).map(renderRow)}</tbody></table></div><div className="admin-pagination table-pagination"><button className="btn" disabled={current === 1} onClick={() => setPage(current - 1)}>Sebelumnya</button><span>Halaman {current} dari {last}</span><button className="btn" disabled={current === last} onClick={() => setPage(current + 1)}>Berikutnya</button></div></> : <EmptyState title={query ? "Data tidak ditemukan" : empty}>{query ? "Coba kata kunci lain." : "Data akan tampil di sini saat tersedia."}</EmptyState>}</div>;
}

const MY_SHIFT_PALETTE = [
  { bg: "#e4f4eb", fg: "#18452a", border: "#bfe3cf", dot: "#236a4c" },
  { bg: "#e4effc", fg: "#1f5aa6", border: "#c4d9f5", dot: "#2a69c7" },
  { bg: "#e9e5fa", fg: "#5941a0", border: "#d3cbf3", dot: "#6b50be" },
  { bg: "#fff1dc", fg: "#9a5a12", border: "#f5d9ad", dot: "#c26a19" },
  { bg: "#fde7ee", fg: "#a23a5c", border: "#f5c6d5", dot: "#c2456e" },
  { bg: "#e0f5f5", fg: "#1d6f72", border: "#b8e3e4", dot: "#1f8488" },
  { bg: "#f3ecdf", fg: "#7a5a2c", border: "#e3d3b6", dot: "#946d36" },
  { bg: "#eceffe", fg: "#3f4fb0", border: "#cfd5f8", dot: "#4c5ec9" },
];
const MY_SHIFT_OFF_COLOR = { bg: "#f2f3f5", fg: "#58677c", border: "#d6dde7", dot: "#8d99aa" };

function ShiftCalendar({ month, shifts }: { month: string; shifts: Shift[] }) {
  const [selected, setSelected] = useState("");
  const first = new Date(`${month}-01T12:00:00+07:00`);
  const count = new Date(Number(month.slice(0, 4)), Number(month.slice(5, 7)), 0).getDate();
  const offset = (first.getUTCDay() + 6) % 7;
  const byDate = new Map(shifts.map(item => [item.workDate, item]));
  const shiftSlots = Array.from(
    new Set(shifts.filter(item => !item.off).map(item => `${item.start}–${item.end}`))
  ).sort();
  const slotColorMap = new Map(
    shiftSlots.map((slot, index) => [slot, MY_SHIFT_PALETTE[index % MY_SHIFT_PALETTE.length]])
  );
  const hasOff = shifts.some(item => item.off);
  return (
    <div className="attendance-calendar-panel attendance-shift-calendar">
      <h3>Calendar</h3>
      <div className="a87-legend attendance-shift-legend" aria-label="Legenda shift">
        {shiftSlots.map(slot => {
          const color = slotColorMap.get(slot)!;
          return (
            <span key={slot}>
              <i className="attendance-shift-swatch" style={{ background: color.bg, borderColor: color.dot }} />
              Shift {slot}
            </span>
          );
        })}
        {hasOff && (
          <span>
            <i className="attendance-shift-swatch" style={{ background: MY_SHIFT_OFF_COLOR.bg, borderColor: MY_SHIFT_OFF_COLOR.dot }} />
            Off
          </span>
        )}
        <span>
          <i className="attendance-shift-swatch is-unscheduled" />
          Belum dijadwalkan
        </span>
      </div>
      <div className="attendance-calendar-weekdays">{["MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN"].map(day => <span key={day}>{day}</span>)}</div>
      <div className="attendance-history-grid">
        {Array.from({ length: offset }, (_, index) => <span key={`blank-${index}`} />)}
        {Array.from({ length: count }, (_, index) => {
          const date = `${month}-${String(index + 1).padStart(2, "0")}`;
          const item = byDate.get(date);
          const color = item ? (item.off ? MY_SHIFT_OFF_COLOR : slotColorMap.get(`${item.start}–${item.end}`)) : undefined;
          const isSelected = selected === date;
          const dayStyle = color
            ? {
                background: color.bg,
                color: color.fg,
                borderColor: isSelected ? "var(--primary)" : color.border,
              }
            : undefined;
          return (
            <button
              type="button"
              key={date}
              className={`attendance-history-day ${item?.off ? "is-missing" : item ? "is-recorded" : ""} ${isSelected ? "is-selected" : ""}`}
              style={dayStyle}
              onClick={() => setSelected(isSelected ? "" : date)}
              aria-pressed={isSelected}
              title={item ? `${item.branchName ?? ""} ${item.off ? "OFF" : `${item.start}–${item.end}`}` : "Belum dijadwalkan"}
            >
              <b>{index + 1}</b>
              {item && <small style={color ? { color: color.fg } : undefined}>{item.off ? "OFF" : `${item.start}–${item.end}`}</small>}
            </button>
          );
        })}
      </div>
      {selected && (
        <div className="attendance-selected-day">
          <b>{selected}</b>
          <span>{byDate.get(selected) ? (byDate.get(selected)!.off ? "Off" : `Shift ${byDate.get(selected)!.start}–${byDate.get(selected)!.end}`) : "Belum dijadwalkan"}</span>
          {byDate.get(selected)?.branchName && <span>{byDate.get(selected)?.branchName}</span>}
        </div>
      )}
    </div>
  );
}

function AttendanceHistoryCalendar({
  month,
  setMonth,
  shifts,
  events,
  corrections,
  loading,
  error,
  onRetry,
  canRequest,
  onRequestCorrection,
  onViewRequests,
}: {
  month: string;
  setMonth: (month: string) => void;
  shifts: Shift[];
  events: ClockEvent[];
  corrections: Correction[];
  loading: boolean;
  error: string;
  onRetry: () => void;
  canRequest: boolean;
  onRequestCorrection: (workDate: string, type: "IN" | "OUT" | "BOTH") => void;
  onViewRequests: () => void;
}) {
  const [filter, setFilter] = useState<"all" | "complete" | "incomplete" | "none">("all");
  const [selected, setSelected] = useState("");
  const today = dayNow();
  const year = Number(month.slice(0, 4));
  const monthIndex = Number(month.slice(5, 7)) - 1;
  const count = new Date(year, monthIndex + 1, 0).getDate();
  const offset = (new Date(Date.UTC(year, monthIndex, 1)).getUTCDay() + 6) % 7;
  const byDate = new Map(shifts.map(item => [item.workDate, item]));

  const records = Array.from({ length: count }, (_, index) => {
    const day = `${month}-${String(index + 1).padStart(2, "0")}`;
    const isFuture = day > today;
    const shift = byDate.get(day);
    const dayEvents = events.filter(item => item.workDate === day);
    const inEvent = dayEvents.find(item => item.type === "IN");
    const outEvent = dayEvents.find(item => item.type === "OUT");
    const approvedIn = corrections.find(item => item.workDate === day && item.status === "Approved" && item.type === "IN");
    const approvedOut = corrections.find(item => item.workDate === day && item.status === "Approved" && item.type === "OUT");
    const pendingList = corrections.filter(item => item.workDate === day && item.status === "Pending");
    const hasIn = !!inEvent || !!approvedIn;
    const hasOut = !!outEvent || !!approvedOut;
    const inTime = approvedIn ? approvedIn.requestedTime : inEvent ? formatTime(inEvent.at) : "";
    const outTime = approvedOut ? approvedOut.requestedTime : outEvent ? formatTime(outEvent.at) : "";

    let completeness: "complete" | "incomplete" | "none" | "future" = "none";
    let visual: "complete" | "incomplete" | "pending" | "off" | "absent" | "none" | "future" = "none";
    let display = "Unscheduled";

    if (isFuture) {
      completeness = "future";
      visual = "future";
      display = shift ? (shift.off ? "Off" : "Scheduled") : "Upcoming";
    } else if (hasIn && hasOut) {
      completeness = "complete";
      visual = "complete";
      display = "Complete";
    } else if (hasIn && !hasOut) {
      completeness = "incomplete";
      visual = "incomplete";
      display = "Missing Clock Out";
    } else if (!hasIn && hasOut) {
      completeness = "incomplete";
      visual = "incomplete";
      display = "Missing Clock In";
    } else if (pendingList.length > 0) {
      completeness = "incomplete";
      visual = "pending";
      display = "Pending HR";
    } else if (shift?.off) {
      completeness = "none";
      visual = "off";
      display = "Off";
    } else if (shift) {
      completeness = "none";
      if (day === today) {
        visual = "pending";
        display = "Belum Clock";
      } else {
        visual = "absent";
        display = "Absent";
      }
    }

    return {
      day,
      isFuture,
      shift,
      dayEvents,
      inEvent,
      outEvent,
      approvedIn,
      approvedOut,
      pendingList,
      hasIn,
      hasOut,
      inTime,
      outTime,
      completeness,
      visual,
      display,
    };
  });

  const pastOrToday = records.filter(item => !item.isFuture);
  const completeCount = pastOrToday.filter(item => item.completeness === "complete").length;
  const incompleteCount = pastOrToday.filter(item => item.completeness === "incomplete").length;
  const noneCount = pastOrToday.filter(item => item.completeness === "none").length;
  const pendingCount = pastOrToday.filter(item => item.pendingList.length > 0).length;
  const filteredDays = pastOrToday
    .filter(item => filter === "all" || item.completeness === filter)
    .slice()
    .reverse();

  function jumpToDay(day: string) {
    setSelected(day);
    const target = document.getElementById(`a86-day-${day}`);
    target?.scrollIntoView({ behavior: "smooth", block: "nearest" });
  }

  return <section className="panel attendance-history-calendar a86-history">
    <div className="attendance-history-heading">
      <div><h2>Attendance History</h2><p>Lihat riwayat kehadiran dan kelengkapan presensi Anda.</p></div>
      <span className="attendance-timezone">WIB</span>
    </div>
    <div className="a86-filter">
      <label>Period<input type="month" aria-label="Bulan riwayat" value={month} max={monthNow()} onChange={event => event.target.value && setMonth(event.target.value)} /></label>
      <label>Completeness<select aria-label="Filter kelengkapan" value={filter} onChange={event => setFilter(event.target.value as "all" | "complete" | "incomplete" | "none")}>
        <option value="all">All records</option>
        <option value="complete">Complete</option>
        <option value="incomplete">Incomplete</option>
        <option value="none">No Record</option>
      </select></label>
    </div>
    <div className="a86-counts">
      <span><b>{completeCount}</b> Complete</span>
      <span><b>{incompleteCount}</b> Incomplete</span>
      <span><b>{noneCount}</b> No Record</span>
      {pendingCount > 0 && <span><b>{pendingCount}</b> Pending HR</span>}
    </div>
    <div className="attendance-calendar-panel a87-map">
      <div className="a87-map-head"><h3>Calendar</h3></div>
      <div className="a87-legend">
        <span><i className="a87-dot complete" />Complete</span>
        <span><i className="a87-dot incomplete" />Incomplete</span>
        <span><i className="a87-dot pending" />Pending / Today</span>
        <span><i className="a87-dot absent" />Absent</span>
        <span><i className="a87-dot none" />No Record / Off</span>
      </div>
      <div className="attendance-calendar-weekdays">{["MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN"].map(day => <span key={day}>{day}</span>)}</div>
      <div className="attendance-history-grid">
        {Array.from({ length: offset }, (_, index) => <span key={`empty-${index}`} />)}
        {records.map(item => {
          const dimmed = !item.isFuture && filter !== "all" && item.completeness !== filter;
          const title = item.shift ? (item.shift.off ? "Off" : `${item.shift.start}–${item.shift.end}`) : item.display;
          return <button type="button" key={item.day} className={`attendance-history-day is-${item.visual} ${selected === item.day ? "is-selected" : ""} ${dimmed ? "is-dimmed" : ""}`} onClick={() => jumpToDay(item.day)} aria-pressed={selected === item.day} title={`${item.day} · ${item.display} (${title})`}>
            <b>{Number(item.day.slice(-2))}</b>
            {item.shift && <small>{item.shift.off ? "OFF" : `${item.shift.start}–${item.shift.end}`}</small>}
          </button>;
        })}
      </div>
    </div>
    {loading ? (
      <div className="a86-state" role="status"><p>Memuat riwayat presensi...</p></div>
    ) : error ? (
      <div className="attendance-alert a86-state" role="alert">
        <p>{error}</p>
        <button type="button" className="btn" onClick={onRetry}>Coba Lagi</button>
      </div>
    ) : filteredDays.length === 0 ? (
      <EmptyState title="Tidak ada data presensi">Belum ada tanggal presensi yang sesuai dengan filter ini.</EmptyState>
    ) : (
      <div className="a86-days">
        {filteredDays.map(item => {
          const when = new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", weekday: "short", day: "numeric", month: "short", year: "numeric" }).format(new Date(`${item.day}T12:00:00+07:00`));
          const requestKind: "IN" | "OUT" | "BOTH" = item.hasIn && !item.hasOut ? "OUT" : !item.hasIn && item.hasOut ? "IN" : "BOTH";
          const requestable = canRequest && !item.shift?.off && (!item.hasIn || !item.hasOut) && item.pendingList.length === 0;
          return <article key={item.day} id={`a86-day-${item.day}`} className={`a86-day ${selected === item.day ? "is-highlight" : ""}`}>
            <div className="a86-dayhead">
              <div>
                <strong>{when}{item.day === today ? " · Today" : ""}</strong>
                <small className="a86-branch-line">{item.shift ? `${item.shift.branchName ?? "Branch"} · ${item.shift.off ? "OFF" : `${item.shift.start}–${item.shift.end} WIB`}` : "Unscheduled"}</small>
              </div>
              <span className={`a86-badge is-${item.visual}`}>{item.pendingList.length > 0 ? "Pending HR approval" : item.display}</span>
            </div>
            <div className="a86-pair">
              <div>
                <small>Clock In</small>
                <b>{item.inTime || "--:--"}</b>
                <small>{item.approvedIn ? "HR Approved" : item.inEvent?.late ? "Late" : item.inEvent ? "On Time" : !item.hasIn && item.hasOut ? "Missing Clock In" : "—"}</small>
              </div>
              <div>
                <small>Clock Out</small>
                <b>{item.outTime || "--:--"}</b>
                <small>{item.approvedOut ? "HR Approved" : item.outEvent?.earlyOut ? "Early Out" : item.outEvent ? "Complete" : item.hasIn && !item.hasOut ? "Missing Clock Out" : "—"}</small>
              </div>
            </div>
            {(item.pendingList.length > 0 || requestable) && <div className="a86-foot">
              {item.pendingList.length > 0 ? (
                <button type="button" className="a86-link" onClick={onViewRequests}>View request</button>
              ) : (
                <button type="button" className="a86-link" onClick={() => onRequestCorrection(item.day, requestKind)}>Request Attendance</button>
              )}
            </div>}
            {(item.dayEvents.length > 0 || item.approvedIn || item.approvedOut) && <details className="a86-records">
              <summary>View details</summary>
              {item.dayEvents.map(ev => <div key={ev.id}><b>{ev.type === "IN" ? "Clock In" : "Clock Out"} · {formatTime(ev.at)} WIB</b><small>{item.shift?.branchName ?? "Branch"} · QR &amp; GPS ({ev.distanceM} m)</small></div>)}
              {item.approvedIn && <div><b>Clock In · {item.approvedIn.requestedTime} WIB</b><small>HR Approved Request</small></div>}
              {item.approvedOut && <div><b>Clock Out · {item.approvedOut.requestedTime} WIB</b><small>HR Approved Request</small></div>}
            </details>}
          </article>;
        })}
      </div>
    )}
    <p className="a86-note">Complete = Clock In &amp; Clock Out tercatat. Incomplete = baru salah satu tercatat (Missing Clock Out / Missing Clock In) atau menunggu persetujuan HR. Tanggal mendatang tidak dihitung sebagai Absent. Request belum dihitung sebelum disetujui HR.</p>
  </section>;
}


export default function AttendancePage() {
  const toast = useToast();
  const [user, setUser] = useState<User | null>(null);
  const [month, setMonth] = useState(monthNow);
  const [shiftMonth, setShiftMonth] = useState(monthNow);
  const [ownShifts, setOwnShifts] = useState<Shift[]>([]);
  const [currentAttendance, setCurrentAttendance] = useState<Me | null>(null);
  const [me, setMe] = useState<Me | null>(null);
  const [queue, setQueue] = useState<Correction[]>([]);
  const [shifts, setShifts] = useState<Shift[]>([]);
  const [locations, setLocations] = useState<Location[]>([]);
  const [report, setReport] = useState<Report | null>(null);
  const [logs, setLogs] = useState<AttendanceLog[]>([]);
  const [logsTruncated, setLogsTruncated] = useState(false);
  const [periods, setPeriods] = useState<ShiftPeriod[]>([]);
  const [reportBranch, setReportBranch] = useState("");
  const [reportEmployee, setReportEmployee] = useState("");
  const [employees, setEmployees] = useState<{ id: string; employeeCode?: string; name: string; branchId?: string; joinDate?: string; resignationDate?: string; transfers?: { fromBranchId: string; toBranchId: string; effectiveDate: string; status: string }[] }[]>([]);
  const [branches, setBranches] = useState<{ id: string; code?: string; name: string; scheduleType?: string; status?: string }[]>([]);
  const [tab, setTab] = useState<"mine" | "myRequests" | "requests" | "logs" | "report" | "qr" | "myshift" | "schedule">("mine");
  const [group, setGroup] = useState<"personal" | "management">("personal");
  const [qrBranch, setQrBranch] = useState("");
  const [logDate, setLogDate] = useState(dayNow);
  const [logQuery, setLogQuery] = useState("");
  const [reportQuery, setReportQuery] = useState("");
  const reportMonth = tab === "logs" ? logDate.slice(0, 7) : month;
  const [requestStatus, setRequestStatus] = useState("all");
  const [requestDraftStatus, setRequestDraftStatus] = useState("all");
  const [requestQuery, setRequestQuery] = useState("");
  const [requestFilterOpen, setRequestFilterOpen] = useState(false);
  const [requestOpen, setRequestOpen] = useState(false);
  const [reviewItem, setReviewItem] = useState<Correction | null>(null);
  const [reviewNote, setReviewNote] = useState("");
  const [cancelItem, setCancelItem] = useState<Correction | null>(null);
  const [historyModal, setHistoryModal] = useState<{ item: Correction; events: CorrectionEvent[]; loading: boolean; error: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [meLoading, setMeLoading] = useState(false);
  const [meError, setMeError] = useState("");
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [qr, setQr] = useState("");
  const [qrIssued, setQrIssued] = useState("");
  const [qrBranchName, setQrBranchName] = useState("");
  const [qrLoading, setQrLoading] = useState(false);
  const [scanning, setScanning] = useState(false);
  const [clockFlow, setClockFlow] = useState<null | "scan" | "verify" | "success">(null);
  const [clockActionType, setClockActionType] = useState<"IN" | "OUT">("IN");
  const [scanMessage, setScanMessage] = useState("");
  const [successRecord, setSuccessRecord] = useState<{ type: "IN" | "OUT"; timeWIB: string; workDate: string; branchName: string; distanceM: number; radiusM: number } | null>(null);
  const [clockPreview, setClockPreview] = useState<ClockPreview | null>(null);
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const clockKeys = useRef<Record<string, string>>({});
  const [correction, setCorrection] = useState({ workDate: dayNow(), type: "IN" as "IN" | "OUT" | "BOTH", requestedTime: "09:00", requestedOutTime: "17:00", reason: "" });
  const isMobile = useIsMobile();
  const can = (permission: string) => !!user?.permissions.includes(permission);
  const isAdmin = !!user?.roles.some(role => ["admin", "superadmin"].includes(role.toLowerCase()));
  const isHR = !!user?.roles.some(role => ["hr", "hr_staff"].includes(role.toLowerCase()));
  const personalAccess = !!user && (!isAdmin || isHR);
  const managementAccess = !isMobile && (isAdmin || isHR);

  const load = useCallback(async () => {
    setMeError("");
    if (personalAccess) setMeLoading(true);
    try {
      if (personalAccess) {
        const current = await api<Me>(`attendance/me?month=${month}`); setMe(current);
        setCurrentAttendance(month === monthNow() ? current : await api<Me>("attendance/me?month=" + monthNow()));
      }
      if (managementAccess && user?.permissions.includes("attendance.review")) {
        const [requests, planned, configured, periodList] = await Promise.all([
          api<{ items: Correction[] }>("attendance/corrections"),
          api<{ items: Shift[] }>(`attendance/shifts?month=${month}`),
          api<{ items: Location[] }>("attendance/locations"),
          api<{ items: ShiftPeriod[] }>(`attendance/periods?month=${month}`),
        ]);
        setQueue(requests.items); setShifts(planned.items); setLocations(configured.items); setPeriods(periodList.items);
      }
    } catch (cause) {
      const msg = (cause as Error).message;
      toast(msg, "error");
      if (personalAccess) setMeError(msg);
    } finally {
      setMeLoading(false);
    }
  }, [month, user, personalAccess, managementAccess, toast]);
  useEffect(() => { api<User>("auth/session").then(setUser).catch(cause => toast((cause as Error).message, "error")); }, [toast]);
  useEffect(() => { if (user) void load(); }, [user, load]);
  useEffect(() => {
    if (!managementAccess || !user?.permissions.includes("attendance.review") || (tab !== "logs" && tab !== "report")) return;
    let active = true;
    setReport(null);
    const params = new URLSearchParams({ month: reportMonth });
    if (reportBranch) params.set("branch", reportBranch);
    if (tab === "report" && reportEmployee) params.set("employee", reportEmployee);
    api<Report>("attendance/report?" + params.toString())
      .then(result => { if (active) setReport(result); })
      .catch(cause => { if (active) toast(cause.message, "error"); });
    return () => { active = false; };
  }, [managementAccess, user, tab, reportMonth, reportBranch, reportEmployee, toast]);
  useEffect(() => {
    if (!managementAccess || !user?.permissions.includes("attendance.review") || tab !== "logs") return;
    let active = true;
    setLogs([]);
    api<{ items: AttendanceLog[]; truncated: boolean }>("attendance/logs?date=" + encodeURIComponent(logDate) + "&branch=" + encodeURIComponent(reportBranch))
      .then(result => { if (active) { setLogs(result.items); setLogsTruncated(result.truncated); } })
      .catch(cause => { if (active) toast((cause as Error).message, "error"); });
    return () => { active = false; };
  }, [managementAccess, user, tab, logDate, reportBranch, toast]);
  useEffect(() => { if (!managementAccess || !can("attendance.review")) return;
    let active = true;
    api<{ id: string; code?: string; name: string; scheduleType?: string; status?: string }[]>("branches").then(result => { if (active) setBranches(result); }).catch(cause => { if (active) toast(cause.message, "error"); });
    api<{ id: string; employeeCode?: string; name: string; branchId?: string; joinDate?: string; resignationDate?: string; transfers?: { fromBranchId: string; toBranchId: string; effectiveDate: string; status: string }[] }[]>("attendance/employees").then(result => setEmployees(Array.isArray(result) ? result : [])).catch(cause => toast(cause.message, "error"));
    return () => { active = false; };
  }, [user, managementAccess, toast]);
  useEffect(() => {
    if (isMobile && personalAccess && group === "management") {
      setGroup("personal");
      setTab("mine");
    } else if (!isMobile && isAdmin && !isHR) {
      setGroup("management");
      setTab("requests");
    }
  }, [isMobile, isAdmin, isHR, personalAccess, group]);
  useEffect(() => {
    if (!qrBranch || !locations.some(item => item.branchId === qrBranch) || !can("attendance.qr.view")) { setQrLoading(false); return; }
    setQrLoading(true);
    let active = true;
        api<{ qrValue: string }>("attendance/locations/" + encodeURIComponent(qrBranch) + "/qr")
      .then(result => {
        if (!active) return;
        setQrIssued(result.qrValue);
        setQrBranchName(branches.find(item => item.id === qrBranch)?.name ?? qrBranch);
      })
      .catch(cause => { if (active) toast(cause.message, "error"); })
      .finally(() => { if (active) setQrLoading(false); });
    return () => { active = false; };
  }, [qrBranch, locations, branches, user, toast]);
  useEffect(() => {
    if (tab !== "myshift" || !personalAccess) return;
    let active = true;
    setOwnShifts([]);
    api<Me>("attendance/me?month=" + shiftMonth).then(result => { if (active) setOwnShifts(result.shifts ?? []); }).catch(cause => { if (active) toast(cause.message, "error"); });
    return () => { active = false; };
  }, [tab, personalAccess, shiftMonth, toast]);
  async function act(operation: () => Promise<unknown>, success: string): Promise<boolean> {
    setBusy(true); setError(""); setMessage("");
    let result: unknown;
    try {
      result = await operation();
    } catch (cause) {
      const msg = (cause as Error).message;
      setError(msg);
      toast(msg, "error");
      await load();
      setBusy(false);
      return false;
    }
    const skipped = result && typeof result === "object" && "skippedAttendedShifts" in result ? Number(result.skippedAttendedShifts) : 0;
    const msg = skipped > 0 ? `${success} ${skipped} perubahan pada tanggal dengan presensi dilewati.` : success;
    toast(msg, "success");
    await load();
    setBusy(false);
    return true;
  }
  async function exportReport() {
    if (!report) return;
    setBusy(true);
    try {
      const count = await downloadAttendanceReportExport(month, reportBranch, reportEmployee);
      if (!count) {
        toast("Tidak ada data untuk diunduh pada filter ini.", "error");
        return;
      }
      toast("Rekap presensi berhasil diunduh.", "success");
    } catch (cause) {
      const msg = (cause as Error).message || "Gagal mengunduh CSV.";
      setError(msg);
      toast(msg, "error");
    } finally {
      setBusy(false);
    }
  }
  async function downloadBranchQr() {
    const svg = document.querySelector<SVGSVGElement>("svg.attendance-qr");
    if (!svg || !qrIssued) return;
    const source = new XMLSerializer().serializeToString(svg);
    const sourceUrl = URL.createObjectURL(new Blob([source], { type: "image/svg+xml;charset=utf-8" }));
    try {
      const image = new Image(); image.src = sourceUrl; await image.decode();
      const canvas = document.createElement("canvas");
      const modules = svg.viewBox.baseVal.width;
      canvas.width = canvas.height = modules * Math.max(1, Math.floor(1200 / modules));
      const context = canvas.getContext("2d"); if (!context) throw Error("QR image could not be prepared.");
      context.fillStyle = "#fff"; context.fillRect(0, 0, canvas.width, canvas.height); context.imageSmoothingEnabled = false; context.drawImage(image, 0, 0, canvas.width, canvas.height);
      const png = await new Promise<Blob>((resolve, reject) => canvas.toBlob(blob => blob ? resolve(blob) : reject(Error("QR PNG export failed.")), "image/png"));
      const url = URL.createObjectURL(png); const link = document.createElement("a"); link.href = url; link.download = `attendance-qr-${qrBranchName.replace(/[^a-z0-9-]/gi, "-").toLowerCase()}.png`; link.click(); URL.revokeObjectURL(url);
      toast("QR cabang berhasil diunduh.", "success");
    } catch (cause) { const msg = (cause as Error).message; setError(msg); toast(msg, "error"); }
    finally { URL.revokeObjectURL(sourceUrl); }
  }
  function getBarcodeDetector() {
    return (window as unknown as { BarcodeDetector?: new (options: { formats: string[] }) => { detect: (source: ImageBitmapSource) => Promise<{ rawValue: string }[]> } }).BarcodeDetector;
  }
  async function previewScannedQr(scannedQr: string, actionType: "IN" | "OUT") {
    const trimmed = scannedQr.trim();
    if (!trimmed) { const msg = "Scan QR cabang terlebih dahulu."; setError(msg); toast(msg, "error"); return; }
    if (!trimmed.startsWith("WMATT:")) {
      const msg = "QR tidak dikenali. Pastikan memindai QR presensi cabang yang valid.";
      setError(msg);
      setClockPreview(null);
      setClockFlow("verify");
      return;
    }
    if (!navigator.geolocation) {
      const msg = "GPS tidak tersedia di perangkat ini.";
      setError(msg);
      setClockPreview(null);
      setClockFlow("verify");
      return;
    }
    setClockActionType(actionType);
    setClockPreview(null);
    setClockFlow("verify");
    setBusy(true); setError(""); setMessage("Mengambil lokasi dan memvalidasi cabang...");
    navigator.geolocation.getCurrentPosition(async position => {
      try {
        const preview = await api<Omit<ClockPreview, "type" | "qrValue" | "latitude" | "longitude" | "accuracyM">>("attendance/clock/preview", "POST", {
          type: actionType,
          qrValue: trimmed,
          latitude: position.coords.latitude,
          longitude: position.coords.longitude,
          accuracyM: position.coords.accuracy,
        });
        setClockPreview({ ...preview, type: actionType, qrValue: trimmed, latitude: position.coords.latitude, longitude: position.coords.longitude, accuracyM: position.coords.accuracy });
        setMessage("");
      } catch (cause) {
        setClockPreview(null);
        const msg = (cause as Error).message;
        setError(msg);
        setMessage("");
      } finally {
        setBusy(false);
      }
    }, cause => { const msg = `Gagal mengambil lokasi: ${cause.message}`; setError(msg); setMessage(""); setBusy(false); }, { enableHighAccuracy: true, timeout: 15000, maximumAge: 0 });
  }
  async function confirmClock() {
    if (!clockPreview) return;
    setBusy(true); setError(""); setMessage("");
    try {
      const key = `${clockPreview.workDate}-${clockPreview.type}`;
      clockKeys.current[key] ??= crypto.randomUUID();
      const result = await api<{ late?: boolean; earlyOut?: boolean }>("attendance/clock", "POST", {
        type: clockPreview.type,
        qrValue: clockPreview.qrValue,
        latitude: clockPreview.latitude,
        longitude: clockPreview.longitude,
        accuracyM: clockPreview.accuracyM,
        requestKey: clockKeys.current[key],
      });
      delete clockKeys.current[key];
      const suffix = clockPreview.type === "IN" && result?.late ? " (Terlambat)" : clockPreview.type === "OUT" && result?.earlyOut ? " (Pulang awal)" : "";
      const successMsg = `Clock ${clockPreview.type === "IN" ? "In" : "Out"} berhasil${suffix}.`;
      toast(successMsg, "success");
      const nowWIB = new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23" }).format(new Date());
      setSuccessRecord({
        type: clockPreview.type,
        timeWIB: nowWIB,
        workDate: clockPreview.workDate,
        branchName: clockPreview.branchName,
        distanceM: clockPreview.distanceM,
        radiusM: clockPreview.radiusM,
      });
      setClockFlow("success");
      setQr("");
      setClockPreview(null);
      await load();
    } catch (cause) {
      const msg = (cause as Error).message;
      setError(msg);
      toast(msg, "error");
    } finally {
      setBusy(false);
    }
  }
  async function decodeQrSource(
    source: HTMLVideoElement | ImageBitmap,
    width: number,
    height: number,
    canvas: HTMLCanvasElement,
    detector?: { detect: (target: ImageBitmapSource) => Promise<{ rawValue: string }[]> },
    inversionAttempts: "dontInvert" | "attemptBoth" = "dontInvert",
  ): Promise<string> {
    if (detector) {
      try {
        const found = await detector.detect(source);
        if (found[0]?.rawValue) return found[0].rawValue;
      } catch {
        // Fall back to jsQR when native BarcodeDetector rejects or is unsupported.
      }
    }
    if (!width || !height) return "";
    const scale = Math.min(1, 1280 / Math.max(width, height));
    canvas.width = Math.max(1, Math.round(width * scale));
    canvas.height = Math.max(1, Math.round(height * scale));
    const context = canvas.getContext("2d", { willReadFrequently: true });
    if (!context) return "";
    context.drawImage(source, 0, 0, canvas.width, canvas.height);
    const frame = context.getImageData(0, 0, canvas.width, canvas.height);
    return jsQR(frame.data, frame.width, frame.height, { inversionAttempts })?.data ?? "";
  }
  function stopScan() { streamRef.current?.getTracks().forEach(track => track.stop()); streamRef.current = null; setScanning(false); }
  async function startScan(actionType: "IN" | "OUT") {
    setClockActionType(actionType);
    setClockFlow("scan");
    setError("");
    setMessage("");
    setClockPreview(null);
    setScanMessage("Memulai kamera…");
    if (!navigator.mediaDevices?.getUserMedia) {
      const msg = "Kamera tidak tersedia di browser ini. Gunakan perangkat dengan kamera dan akses HTTPS/localhost.";
      setScanMessage(msg);
      return;
    }
    setScanning(true);
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: "environment" }, audio: false });
      streamRef.current = stream;
      await new Promise(resolve => setTimeout(resolve, 50));
      const video = videoRef.current;
      if (!video) { stopScan(); return; }
      video.srcObject = stream; await video.play();
      setScanMessage("Arahkan kamera ke QR branch.");
      const Detector = getBarcodeDetector();
      const detector = Detector ? new Detector({ formats: ["qr_code"] }) : undefined;
      const canvas = document.createElement("canvas");
      while (streamRef.current === stream) {
        const raw = await decodeQrSource(video, video.videoWidth, video.videoHeight, canvas, detector, "dontInvert");
        if (raw) {
          stopScan();
          await previewScannedQr(raw, actionType);
          break;
        }
        await new Promise(resolve => setTimeout(resolve, 350));
      }
    } catch (cause) { stopScan(); const msg = (cause as Error).message || "Kamera tidak tersedia."; setScanMessage(msg); }
  }
  useEffect(() => () => streamRef.current?.getTracks().forEach(track => track.stop()), []);
  useEffect(() => {
    if (!requestOpen && !reviewItem && !historyModal && !cancelItem) return;
    const closeOnEscape = (event: KeyboardEvent) => { if (event.key === "Escape" && !busy) { setRequestOpen(false); setReviewItem(null); setHistoryModal(null); setCancelItem(null); } };
    window.addEventListener("keydown", closeOnEscape);
    return () => window.removeEventListener("keydown", closeOnEscape);
  }, [requestOpen, reviewItem, historyModal, cancelItem, busy]);
  async function openHistoryModal(item: Correction) {
    setHistoryModal({ item, events: [], loading: true, error: "" });
    try {
      const result = await api<{ items: CorrectionEvent[] }>(`attendance/corrections/${item.id}/events`);
      setHistoryModal({ item, events: result.items, loading: false, error: "" });
    } catch (cause) {
      setHistoryModal({ item, events: [], loading: false, error: (cause as Error).message });
    }
  }
  const today = dayNow(); const yesterday = dayYesterday();
  const todayShift = currentAttendance?.shifts.find(item => item.workDate === today);
  const yesterdayShift = currentAttendance?.shifts.find(item => item.workDate === yesterday);
  const requestShift = me?.shifts.find(item => item.workDate === correction.workDate);
  const requestDayEvents = me?.events.filter(item => item.workDate === correction.workDate) ?? [];
  const requestInEvent = requestDayEvents.find(item => item.type === "IN");
  const requestOutEvent = requestDayEvents.find(item => item.type === "OUT");
  const requestApprovedIn = me?.corrections.find(item => item.workDate === correction.workDate && item.status === "Approved" && item.type === "IN");
  const requestApprovedOut = me?.corrections.find(item => item.workDate === correction.workDate && item.status === "Approved" && item.type === "OUT");
  const formatHHMM = (iso: string) => new Intl.DateTimeFormat("en-GB", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).format(new Date(iso));
  const requestInActual = requestInEvent ? formatHHMM(requestInEvent.at) : requestApprovedIn?.requestedTime ?? "";
  const requestOutActual = requestOutEvent ? formatHHMM(requestOutEvent.at) : requestApprovedOut?.requestedTime ?? "";
  const todayEvents = currentAttendance?.events.filter(item => item.workDate === today) ?? [];
  const yesterdayEvents = currentAttendance?.events.filter(item => item.workDate === yesterday) ?? [];
  const hasIn = todayEvents.some(item => item.type === "IN"); const hasOut = todayEvents.some(item => item.type === "OUT");
  const todayInEvent = todayEvents.find(item => item.type === "IN");
  const todayOutEvent = todayEvents.find(item => item.type === "OUT");
  const isOvernightOpen = !!yesterdayShift && !yesterdayShift.off && yesterdayShift.end < yesterdayShift.start && yesterdayEvents.some(item => item.type === "IN") && !yesterdayEvents.some(item => item.type === "OUT") && (!todayShift || todayShift.off || timeNowWIB() < todayShift.start);
  const actionType: "IN" | "OUT" = isOvernightOpen ? "OUT" : hasIn ? "OUT" : "IN";
  const canClock = !busy && (isOvernightOpen || (!hasOut && !!todayShift && !todayShift.off));
  if (!user) {
    return (
      <main className="attendance-page">
        <PageHeading eyebrow="PRESENSI" title="Attendance" description="Jadwal, presensi, dan koreksi kehadiran." />
        <LoadingState label="Memuat presensi…" />
      </main>
    );
  }
  if (isMobile && !personalAccess) {
    return (
      <main className="attendance-page">
        <PageHeading eyebrow="PRESENSI" title="Attendance" description="Jadwal, presensi, dan koreksi kehadiran." />
        <section className="desktop-only-notice" role="status">
          <h2>Tersedia di Desktop</h2>
          <p>Manajemen presensi hanya tersedia di tampilan desktop. Akun ini tidak memiliki akses presensi personal.</p>
          <Link className="btn primary" href="/home">Kembali ke Home</Link>
        </section>
      </main>
    );
  }
  return <main className="attendance-page">
    <PageHeading eyebrow="PRESENSI" title="Attendance" description="Jadwal, presensi, dan koreksi kehadiran." />
    {user && personalAccess && managementAccess && <nav className="master-tabs attendance-groups" aria-label="Attendance sections">
      <button className={group === "personal" ? "active" : ""} aria-pressed={group === "personal"} onClick={() => { if (group !== "personal") { setGroup("personal"); setTab("mine"); } }}>Personal</button>
      <button className={group === "management" ? "active" : ""} aria-pressed={group === "management"} onClick={() => { if (group !== "management") { setGroup("management"); setTab("requests"); } }}>Management</button>
    </nav>}
    <nav className="master-tabs attendance-tabs" aria-label={group === "personal" ? "Personal attendance" : "Attendance management"}>
      {group === "personal" && personalAccess && <><button className={tab === "mine" ? "active" : ""} aria-pressed={tab === "mine"} onClick={() => setTab("mine")}>My Attendance</button><button className={tab === "myRequests" ? "active" : ""} aria-pressed={tab === "myRequests"} onClick={() => setTab("myRequests")}>My Request</button><button className={tab === "myshift" ? "active" : ""} aria-pressed={tab === "myshift"} onClick={() => setTab("myshift")}>My Shift</button></>}
      {group === "management" && managementAccess && <>{managementTabs.map(([value, label]) => <button key={value} className={tab === value ? "active" : ""} aria-pressed={tab === value} onClick={() => { setError(""); setMessage(""); setTab(value); }}>{label}</button>)}</>}
    </nav>
    {message && <p className="attendance-success" role="status">{message}</p>}
    {personalAccess && tab === "mine" && <div className="attendance-stack attendance-personal-layout"><section className="panel attendance-clock-card">
        <div className="attendance-mobile-heading"><div><h2>Today's Attendance</h2><p>{formatAttendanceDate(today)} · WIB</p></div><span className="attendance-shift-badge">{isOvernightOpen ? "Pending Clock Out (Shift Lintas Hari)" : hasOut ? "Presensi Selesai" : hasIn ? "Pending Clock Out" : "Pending Clock In"}</span></div>
        <div className="attendance-clock-times">
          <div><span>Clock In</span><b>{todayInEvent ? formatTime(todayInEvent.at) : "--:--"}</b><small>{hasIn ? (todayInEvent?.late ? "Recorded · Late" : "Recorded · On Time") : "Not recorded"}</small></div>
          <div><span>Clock Out</span><b>{todayOutEvent ? formatTime(todayOutEvent.at) : "--:--"}</b><small>{hasOut ? (todayOutEvent?.earlyOut ? "Recorded · Early Out" : "Recorded · Complete") : "Not recorded"}</small></div>
        </div>
        <div className="attendance-assigned-branch"><span className="attendance-location-mark" aria-hidden="true">⌖</span><div><small>Assigned Branch &amp; Shift</small><b>{todayShift?.branchName ?? "Belum ada jadwal cabang"}</b><small>Shift: {todayShift ? (todayShift.off ? "OFF" : `${todayShift.start}–${todayShift.end} WIB`) : "Belum dijadwalkan"} · Radius: {todayShift?.radiusM ? `${todayShift.radiusM} m` : "Belum dikonfigurasi"}</small></div></div>
        <div className="attendance-clock-actions">
          <button type="button" className="btn primary" disabled={!canClock} onClick={() => void startScan(actionType)}>
            <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              {!isOvernightOpen && hasOut ? <path d="m5 12 4 4L19 6" /> : <path d="M8 3H3v5m13-5h5v5M3 16v5h5m13-5v5h-5M3 12h18" />}
            </svg>
            <span>{busy ? "Memproses…" : !isOvernightOpen && hasOut ? "Attendance Completed" : actionType === "OUT" ? "Clock Out" : "Clock In"}</span>
          </button>
        </div>
        <small className="attendance-clock-hint">Scan QR branch dengan kamera untuk validasi lokasi sebelum konfirmasi clock.</small>
      </section><section className="attendance-request-banner"><div className="attendance-request-copy"><div><h2>Attendance Request</h2><p>Ajukan permintaan kehadiran seperti cuti, izin, atau penyesuaian.</p></div></div>{can("attendance.correct") && <button type="button" className="btn" onClick={() => { setError(""); setRequestOpen(true); }}>+ <span>Request Attendance</span></button>}</section><AttendanceHistoryCalendar month={month} setMonth={setMonth} shifts={me?.shifts ?? []} events={me?.events ?? []} corrections={me?.corrections ?? []} loading={meLoading} error={meError} onRetry={() => void load()} canRequest={can("attendance.correct")} onRequestCorrection={(workDate, type) => { setError(""); setCorrection(prev => ({ ...prev, workDate, type })); setRequestOpen(true); }} onViewRequests={() => setTab("myRequests")} /></div>}
    {personalAccess && tab === "myshift" && <section className="panel attendance-history-calendar"><div className="attendance-history-heading"><div><h2>My Shift</h2><p>Lihat jadwal shift Anda di kalender.</p></div><div className="attendance-history-controls"><label aria-label="Bulan"><input type="month" value={shiftMonth} onChange={event => event.target.value && setShiftMonth(event.target.value)} /></label><span className="attendance-timezone">WIB</span></div></div><ShiftCalendar month={shiftMonth} shifts={ownShifts} /></section>}
    {personalAccess && tab === "myRequests" && (() => {
      const allMine = me?.corrections ?? [];
      const filteredMine = allMine.filter(item => requestStatus === "all" || item.status === requestStatus);
      const pendingMine = allMine.filter(item => item.status === "Pending").length;
      return (
        <section className="panel a79-list" key="myRequests">
          <div className="a79-head">
            <div>
              <h2>My Requests</h2>
              <small className="muted">Pantau status pengajuan presensi ke HR. · {pendingMine} Pending</small>
            </div>
            {can("attendance.correct") && (
              <button type="button" className="btn primary" onClick={() => { setError(""); setRequestOpen(true); }}>
                + Request Attendance
              </button>
            )}
          </div>
          <div className="a79-filter">
            <select aria-label="Request status" value={requestStatus} onChange={event => setRequestStatus(event.target.value)}>
              <option value="all">All statuses</option>
              <option value="Pending">Pending</option>
              <option value="Approved">Approved</option>
              <option value="Rejected">Rejected</option>
              <option value="Cancelled">Cancelled</option>
            </select>
          </div>
          <div className="a79-table-desktop">
            <AttendanceTable
              rows={filteredMine}
              query=""
              searchText={item => [item.id, item.workDate, item.branchName ?? "", item.reason, item.status].join(" ")}
              empty="Belum ada pengajuan."
              head={<thead><tr><th>Request ID</th><th>Attendance Date</th><th>Requested Time (WIB)</th><th>Branch</th><th>Status</th><th>Action</th></tr></thead>}
              renderRow={item => (
                <tr key={item.id}>
                  <td>{item.id}</td>
                  <td>{item.workDate}</td>
                  <td>{item.type === "IN" ? "Clock In" : "Clock Out"} {item.requestedTime}</td>
                  <td>{item.branchName || "—"}</td>
                  <td><span className={`a86-status ${item.status === "Approved" ? "a94-complete" : item.status === "Rejected" ? "a94-rejected" : item.status === "Cancelled" ? "a94-none" : "a94-pending"}`}>{item.status}</span></td>
                  <td><div className="attendance-row-actions"><button type="button" className="btn sm" onClick={() => void openHistoryModal(item)}>View</button>{item.status === "Pending" && can("attendance.correct") && <button type="button" className="btn sm" disabled={busy} onClick={() => { setError(""); setCancelItem(item); }}>Cancel</button>}</div></td>
                </tr>
              )}
            />
          </div>
          <div className="a79-request-mobile">
            {filteredMine.length === 0 ? (
              <p className="muted">Belum ada pengajuan.</p>
            ) : (
              filteredMine.map(item => (
                <article className="a79-entry" key={item.id}>
                  <div className="a79-entry-body">
                    <b>{item.workDate}</b>
                    <small>{item.type === "IN" ? "Clock In" : "Clock Out"} {item.requestedTime} WIB</small>
                    <small>{item.branchName || "—"} · {item.id}</small>
                    <span className={`a86-status ${item.status === "Approved" ? "a94-complete" : item.status === "Rejected" ? "a94-rejected" : item.status === "Cancelled" ? "a94-none" : "a94-pending"}`}>
                      {item.status}
                    </span>
                  </div>
                  <button type="button" className="btn sm" onClick={() => void openHistoryModal(item)}>View</button>
                </article>
              ))
            )}
          </div>
        </section>
      );
    })()}
    {managementAccess && tab === "requests" && <>
      <div className="panel ps-filter-card">
        <input className="ps-search-input" aria-label="Cari request attendance" placeholder="Cari karyawan, tanggal, alasan..." value={requestQuery} onChange={event => setRequestQuery(event.target.value)} />
        <select aria-label="Filter status attendance request" value={requestStatus} onChange={event => setRequestStatus(event.target.value)}>
          <option value="all">Semua Status</option>
          <option value="Pending">Pending</option>
          <option value="Approved">Approved</option>
          <option value="Rejected">Rejected</option>
          <option value="Cancelled">Cancelled</option>
        </select>
        <button type="button" className="btn sm" onClick={() => { setRequestStatus("all"); setRequestDraftStatus("all"); setRequestQuery(""); }}>Reset</button>
      </div>
      <section className="panel ps-table-card attendance-request-list" key={tab}>
        <AttendanceTable rows={(tab === "requests" ? queue : me?.corrections ?? []).filter(item => requestStatus === "all" || item.status === requestStatus)} query={requestQuery} searchText={item => [item.employeeName, item.employeeId, item.workDate, item.reason, item.status].join(" ")} empty="Belum ada attendance request." head={<thead><tr>{tab === "requests" && <th>Employee</th>}<th>Attendance Date</th><th>Request</th><th>Reason</th><th>Status</th><th>Action</th></tr></thead>} renderRow={item => <tr key={item.id}>{tab === "requests" && <td>{item.employeeName}</td>}<td>{item.workDate}</td><td>{item.type} · {item.requestedTime}</td><td>{item.reason}</td><td>{item.status}</td><td><div className="attendance-row-actions">{tab === "requests" && isHR && !isAdmin && item.status === "Pending" && item.employeeId !== user?.id ? <button type="button" className="btn sm primary" onClick={() => { setError(""); setReviewNote(""); setReviewItem(item); }}>Review</button> : null}<button type="button" className="btn sm" onClick={() => void openHistoryModal(item)}>Lihat riwayat</button></div></td></tr>} />
      </section>
    </>}
    {managementAccess && tab === "schedule" && <ShiftPlanner month={month} setMonth={setMonth} branches={branches} employees={employees} shifts={shifts} periods={periods} busy={busy} actionError={error} canEdit={can("attendance.manage")} act={act} today={today} />}
    {managementAccess && tab === "report" && <>
      <div className="panel ps-filter-card">
        <input className="ps-search-input" aria-label="Cari attendance report" placeholder="Cari karyawan atau cabang..." value={reportQuery} onChange={event => setReportQuery(event.target.value)} />
        <input aria-label="Filter bulan report" title="Bulan" type="month" value={month} max={monthNow()} onChange={event => event.target.value && setMonth(event.target.value)} />
        <select aria-label="Filter cabang report" title="Cabang" value={reportBranch} onChange={event => { setReportBranch(event.target.value); setReportEmployee(""); }}><option value="">Semua cabang</option>{branches.map(branch => <option key={branch.id} value={branch.id}>{branch.name}</option>)}</select>
        <select aria-label="Filter karyawan report" title="Karyawan" value={reportEmployee} onChange={event => setReportEmployee(event.target.value)}><option value="">Semua karyawan</option>{employees.filter(emp => !reportBranch || emp.branchId === reportBranch).map(emp => <option key={emp.id} value={emp.id}>{emp.name}{emp.employeeCode ? ` (${emp.employeeCode})` : ""}</option>)}</select>
        {can("attendance.export") && <button className="btn sm" type="button" onClick={() => void exportReport()} disabled={busy || (!report?.monthlyEmployees?.length && !report?.items?.length) || report?.truncated}>Unduh CSV</button>}
      </div>
      <section className="manpower-stats attendance-report-stats">{Object.entries(report?.summary ?? {}).map(([status, count]) => <div key={status}><small>{status}</small><strong>{count}</strong></div>)}</section>
      <section className="panel ps-table-card attendance-card attendance-management-card">
        <div className="ps-table-note"><strong>Monthly Employee Summary</strong> — Rekap per karyawan dari jadwal yang dipublikasikan.{(report?.metricsAvailable?.late === false || report?.metricsAvailable?.earlyOut === false || report?.metricsAvailable?.unscheduled === false) && " (Late, Early Out, dan Unscheduled belum dihitung karena aturan ambang belum ditetapkan.)"}</div>
        <AttendanceTable key={"monthly-" + month + reportBranch + reportQuery} query={reportQuery} rows={report?.monthlyEmployees ?? []} searchText={row => [row.employeeId,row.employeeName,row.branchName].join(" ")} empty="Belum ada rekap pada filter ini." head={<thead><tr><th>Employee ID</th><th>Employee</th><th>Branch</th><th>Workdays</th><th>Present</th><th>Late</th><th>Early Out</th><th>Absent</th><th>Off</th><th>Incomplete</th><th>Unscheduled</th></tr></thead>} renderRow={row => <tr key={row.employeeId}><td>{row.employeeId}</td><td>{row.employeeName}</td><td>{row.branchName}</td><td>{row.workdays}</td><td>{row.present}</td><td>{report?.metricsAvailable?.late ? row.late : "—"}</td><td>{report?.metricsAvailable?.earlyOut ? row.earlyOut : "—"}</td><td>{row.absent}</td><td>{row.off}</td><td>{row.incomplete}</td><td>{report?.metricsAvailable?.unscheduled ? row.unscheduled : "—"}</td></tr>} />
      </section>
      <section className="panel ps-table-card attendance-card attendance-management-card" style={{ marginTop: 14 }}>
        <div className="ps-table-note"><strong>Attendance Report</strong> — Detail jadwal &amp; presensi harian.</div>
        {report?.truncated && <p className="attendance-alert" style={{ margin: "12px 16px 0" }}>Hasil mencapai batas 10.000 baris; ringkasan dan ekspor dapat belum mencakup semua data. Saring berdasarkan cabang.</p>}
        <AttendanceTable key={reportMonth + reportBranch + reportEmployee + reportQuery} query={reportQuery} rows={report?.items ?? []} searchText={row => [row.employeeId,row.employeeName,row.branchName,row.workDate,row.status].join(" ")} empty="Belum ada jadwal pada filter ini." head={<thead><tr><th>Tanggal</th><th>Karyawan</th><th>Cabang</th><th>Shift</th><th>IN</th><th>OUT</th><th>Status</th></tr></thead>} renderRow={row => <tr key={`${row.employeeId}-${row.workDate}`}><td>{row.workDate}</td><td>{row.employeeName}</td><td>{row.branchName}</td><td>{row.off ? "OFF" : row.shiftStart && row.shiftEnd ? `${row.shiftStart}-${row.shiftEnd}` : "Unscheduled"}</td><td>{row.clockIn || "-"}</td><td>{row.clockOut || "-"}</td><td>{row.status}</td></tr>} />
      </section>
    </>}
    {managementAccess && tab === "qr" && <section className="panel attendance-branch-qr"><div className="list-toolbar"><h2>Branch QR</h2></div>{!can("attendance.qr.view") ? <EmptyState title="Akses QR tidak tersedia">Anda tidak memiliki izin untuk menampilkan QR cabang.</EmptyState> : <><label>Branch<select value={qrBranch} onChange={event => { setError(""); setQrIssued(""); setQrBranch(event.target.value); }}><option value="">Pilih cabang</option>{branches.map(branch => <option key={branch.id} value={branch.id}>{branch.name}</option>)}</select></label>{qrLoading && <p className="muted" role="status">Memuat QR...</p>}{qrBranch && !locations.some(location => location.branchId === qrBranch) && <EmptyState title="Lokasi/QR belum dikonfigurasi">Atur lokasi cabang melalui Master Data oleh admin.</EmptyState>}{qrIssued && <div className="attendance-qr-panel"><h3>{qrBranchName}</h3><QRGraphic value={qrIssued} /><button className="btn primary" type="button" onClick={() => void downloadBranchQr()}>Download QR (PNG)</button></div>}</>}</section>}
    {managementAccess && tab === "logs" && <>
      <div className="panel ps-filter-card">
        <input className="ps-search-input" aria-label="Cari attendance logs" placeholder="Cari karyawan atau cabang..." value={logQuery} onChange={event => setLogQuery(event.target.value)} />
        <input aria-label="Filter tanggal logs" title="Tanggal" type="date" value={logDate} onChange={event => { if (event.target.value) setLogDate(event.target.value); }} />
        <select aria-label="Filter cabang logs" title="Cabang" value={reportBranch} onChange={event => setReportBranch(event.target.value)}><option value="">Semua cabang</option>{branches.map(branch => <option key={branch.id} value={branch.id}>{branch.name}</option>)}</select>
      </div>
      <section className="panel ps-table-card attendance-card attendance-management-card">
        {logsTruncated && <p className="attendance-alert" style={{ margin: "12px 16px 0" }}>Hasil mencapai batas 10.000 event. Saring berdasarkan cabang atau tanggal.</p>}
        <AttendanceTable key={logDate + reportBranch + logQuery} query={logQuery} rows={logs} searchText={row => [row.employeeId,row.employeeName,row.branchName,row.type,row.workDate].join(" ")} empty="Tidak ada event presensi untuk filter ini." head={<thead><tr><th>Employee ID</th><th>Employee Name</th><th>Date</th><th>Branch</th><th>Event</th><th>Time (WIB)</th><th>Distance</th><th>GPS Accuracy</th></tr></thead>} renderRow={row => <tr key={row.id}><td>{row.employeeId}</td><td>{row.employeeName}</td><td>{row.workDate}</td><td>{row.branchName}</td><td>{row.type === "IN" ? "Clock In" : "Clock Out"}</td><td>{formatTime(row.at)}</td><td>{row.distanceM} m</td><td>{Math.round(row.accuracyM)} m</td></tr>} />
      </section>
    </>}
    {requestOpen && personalAccess && can("attendance.correct") && <div className="admin-modal-backdrop attendance-request-backdrop" role="presentation" onMouseDown={event => { if (event.target === event.currentTarget && !busy) setRequestOpen(false); }}><section className="admin-modal attendance-request-modal" role="dialog" aria-modal="true" aria-labelledby="attendance-request-title" onMouseDown={event => event.stopPropagation()}><div className="admin-modal-head"><div><h2 id="attendance-request-title">Request Attendance</h2><p>Pengajuan akan masuk ke HR untuk ditinjau.</p></div><button type="button" className="admin-icon-button" aria-label="Tutup form" disabled={busy} onClick={() => setRequestOpen(false)}>×</button></div><form className="attendance-request-form" onSubmit={event => { event.preventDefault(); const entries = correction.type === "BOTH" ? [{ type: "IN", requestedTime: correction.requestedTime }, { type: "OUT", requestedTime: correction.requestedOutTime }] : [{ type: correction.type, requestedTime: correction.type === "OUT" ? correction.requestedOutTime : correction.requestedTime }]; const currentTime = new Intl.DateTimeFormat("en-GB", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).format(new Date()); if (correction.workDate === today && entries.some(entry => entry.requestedTime > currentTime)) { toast("Jam presensi tidak boleh melewati waktu sekarang.", "error"); return; } if (correction.type === "BOTH" && correction.requestedOutTime <= correction.requestedTime) { toast("Jam Clock Out harus setelah Clock In.", "error"); return; } if (correction.type === "OUT" && requestInActual && correction.requestedOutTime <= requestInActual) { toast("Jam Clock Out harus setelah Clock In aktual.", "error"); return; } if (correction.type === "IN" && requestOutActual && correction.requestedTime >= requestOutActual) { toast("Jam Clock In harus sebelum Clock Out aktual.", "error"); return; } setError(""); void act(async () => { if (correction.type === "BOTH") { await api("attendance/corrections/batch", "POST", { workDate: correction.workDate, reason: correction.reason, entries }); return; } await api("attendance/corrections", "POST", { workDate: correction.workDate, ...entries[0], reason: correction.reason }); }, correction.type === "BOTH" ? "Pengajuan Clock In dan Clock Out dikirim ke HR." : "Koreksi dikirim ke HR.").then(ok => { if (ok) { setRequestOpen(false); setCorrection({ workDate: today, type: "IN", requestedTime: "09:00", requestedOutTime: "17:00", reason: "" }); } }); }}><div className="attendance-request-grid"><label className="attendance-full-field">Assigned Branch<input value={requestShift?.branchName ?? "Mengikuti cabang pada tanggal pengajuan"} readOnly /></label><label>Attendance Date<input type="date" max={today} value={correction.workDate} onChange={event => setCorrection({ ...correction, workDate: event.target.value })} required /></label><label>Request Type<select value={correction.type} onChange={event => setCorrection({ ...correction, type: event.target.value as "IN" | "OUT" | "BOTH" })}><option value="IN">Clock In</option><option value="OUT">Clock Out</option><option value="BOTH">Clock In &amp; Clock Out</option></select></label>{correction.type !== "OUT" && <label className={correction.type === "IN" ? "attendance-full-field" : ""}>Clock In Time (WIB)<input type="time" value={correction.requestedTime} onChange={event => setCorrection({ ...correction, requestedTime: event.target.value })} required /></label>}{correction.type !== "IN" && <label className={correction.type === "OUT" ? "attendance-full-field" : ""}>Clock Out Time (WIB)<input type="time" value={correction.requestedOutTime} onChange={event => setCorrection({ ...correction, requestedOutTime: event.target.value })} required /></label>}<label className="attendance-full-field">Reason<textarea value={correction.reason} onChange={event => setCorrection({ ...correction, reason: event.target.value })} minLength={10} maxLength={1000} placeholder="Jelaskan kenapa presensi normal tidak dapat dilakukan..." required /></label></div><div className="attendance-request-preview"><strong>Ringkasan Perubahan ({correction.workDate})</strong><div><span>Record Aktual</span><span>In: {requestInActual || "Belum ada"} · Out: {requestOutActual || "Belum ada"}</span></div><div><span>Usulan Baru</span><span>{correction.type === "IN" ? `Clock In → ${correction.requestedTime} WIB` : correction.type === "OUT" ? `Clock Out → ${correction.requestedOutTime} WIB` : `In → ${correction.requestedTime} WIB · Out → ${correction.requestedOutTime} WIB`}</span></div></div><p className="attendance-request-note">Pengajuan tidak langsung mencatat presensi. HR akan memeriksa alasan dan waktu yang diajukan.</p><div className="admin-modal-actions"><button className="btn" type="button" disabled={busy} onClick={() => setRequestOpen(false)}>Batal</button><button className="btn primary" type="submit" disabled={busy}>{busy ? "Mengirim…" : "Kirim Request"}</button></div></form></section></div>}
    {reviewItem && managementAccess && <div className="admin-modal-backdrop attendance-request-backdrop" role="presentation" onMouseDown={event => { if (event.target === event.currentTarget && !busy) setReviewItem(null); }}><section className="admin-modal attendance-request-modal" role="dialog" aria-modal="true" aria-labelledby="attendance-review-title" onMouseDown={event => event.stopPropagation()}><div className="admin-modal-head"><div><h2 id="attendance-review-title">Review Attendance Request</h2><p>{reviewItem.employeeName} · {reviewItem.workDate}</p></div><button type="button" className="admin-icon-button" aria-label="Tutup modal review" disabled={busy} onClick={() => setReviewItem(null)}>×</button></div><form className="attendance-request-form" onSubmit={event => { event.preventDefault(); const decision = (event.nativeEvent as SubmitEvent).submitter?.getAttribute("value"); if (!decision) return; void act(() => api("attendance/corrections/" + reviewItem.id + "/decision", "POST", { decision, note: reviewNote.trim(), version: reviewItem.version }), "Keputusan tersimpan.").then(ok => { if (ok) { setReviewItem(null); setReviewNote(""); } }); }}><div className="attendance-request-preview"><div><span>Request</span><strong>{reviewItem.type} · {reviewItem.requestedTime} WIB</strong></div><div><span>Alasan Karyawan</span><span>{reviewItem.reason}</span></div></div><label className="attendance-full-field">Catatan HR<textarea value={reviewNote} onChange={event => setReviewNote(event.target.value)} minLength={5} maxLength={1000} placeholder="Tulis catatan keputusan HR (minimal 5 karakter)..." required /></label><div className="admin-modal-actions"><button className="btn" type="button" disabled={busy} onClick={() => setReviewItem(null)}>Batal</button><button className="btn" type="submit" name="decision" value="Rejected" disabled={busy}>Tolak</button><button className="btn primary" type="submit" name="decision" value="Approved" disabled={busy}>{busy ? "Menyimpan…" : "Setujui"}</button></div></form></section></div>}
    {historyModal && <div className="admin-modal-backdrop attendance-request-backdrop" role="presentation" onMouseDown={event => { if (event.target === event.currentTarget) setHistoryModal(null); }}><section className="admin-modal attendance-request-modal" role="dialog" aria-modal="true" aria-labelledby="attendance-history-modal-title" onMouseDown={event => event.stopPropagation()}><div className="admin-modal-head"><div><h2 id="attendance-history-modal-title">Attendance Request</h2><p>{historyModal.item.id}</p></div><button type="button" className="admin-icon-button" aria-label="Tutup detail" onClick={() => setHistoryModal(null)}>×</button></div><div className="attendance-request-preview"><div><span>Branch</span><strong>{historyModal.item.branchName || "—"}</strong></div><div><span>Attendance Date</span><strong>{historyModal.item.workDate}</strong></div><div><span>{historyModal.item.type === "IN" ? "Clock In" : "Clock Out"} (WIB)</span><strong>{historyModal.item.requestedTime}</strong></div><div><span>Status</span><strong>{historyModal.item.status}</strong></div><div><span>Reason</span><span>{historyModal.item.reason}</span></div>{historyModal.item.reviewedAt && <><div><span>Reviewed by</span><strong>{historyModal.item.reviewerName || "—"}</strong></div><div><span>Reviewed at (WIB)</span><strong>{formatDateTimeWIB(historyModal.item.reviewedAt)}</strong></div><div><span>HR note</span><span>{historyModal.item.reviewNote || "—"}</span></div></>}</div><h3 style={{ margin: "12px 0 8px", fontSize: 13 }}>Riwayat Perubahan</h3>{historyModal.loading ? <p className="muted" role="status">Memuat riwayat...</p> : historyModal.error ? <p className="attendance-alert" role="alert">{historyModal.error}</p> : historyModal.events.length === 0 ? <p className="muted">Belum ada riwayat perubahan.</p> : <div className="history-list">{historyModal.events.map(event => <div key={event.id}><strong>{event.toStatus}</strong><span>{event.note}</span><small>{event.actor} · {formatTime(event.createdAt)} WIB</small></div>)}</div>}<div className="admin-modal-actions">{historyModal.item.status === "Pending" && historyModal.item.employeeId === user?.id && can("attendance.correct") && <button className="btn" type="button" disabled={busy} onClick={() => { const target = historyModal.item; setHistoryModal(null); setError(""); setCancelItem(target); }}>Cancel Request</button>}<button className="btn primary" type="button" onClick={() => setHistoryModal(null)}>Tutup</button></div></section></div>}
    {cancelItem && <div className="admin-modal-backdrop attendance-request-backdrop" role="presentation" onMouseDown={event => { if (event.target === event.currentTarget && !busy) setCancelItem(null); }}><section className="admin-modal attendance-request-modal" role="dialog" aria-modal="true" aria-labelledby="attendance-cancel-title" onMouseDown={event => event.stopPropagation()}><div className="admin-modal-head"><div><h2 id="attendance-cancel-title">Batalkan Request?</h2><p>{cancelItem.id} · {cancelItem.workDate}</p></div><button type="button" className="admin-icon-button" aria-label="Tutup konfirmasi" disabled={busy} onClick={() => setCancelItem(null)}>×</button></div><p className="attendance-request-note">Anda akan membatalkan pengajuan koreksi <strong>{cancelItem.id}</strong> ({cancelItem.type === "IN" ? "Clock In" : "Clock Out"} {cancelItem.requestedTime} WIB) untuk tanggal <strong>{cancelItem.workDate}</strong>. Data presensi tidak akan berubah.</p><div className="admin-modal-actions"><button className="btn" type="button" disabled={busy} onClick={() => setCancelItem(null)}>Kembali</button><button className="btn primary" type="button" disabled={busy} onClick={() => { const target = cancelItem; void act(() => api(`attendance/corrections/${target.id}/cancel`, "POST", { version: target.version }), "Pengajuan koreksi berhasil dibatalkan.").then(() => setCancelItem(null)); }}>{busy ? "Membatalkan…" : "Ya, Batalkan"}</button></div></section></div>}
    {clockFlow && (
      <div className={`a77-overlay${clockFlow === "scan" ? " dark" : ""}`}>
        <section
          className="a77-flow"
          role="dialog"
          aria-modal="true"
          aria-label={clockFlow === "scan" ? "Scan QR Code" : clockFlow === "verify" ? "Attendance Verification" : "Attendance Success"}
        >
          <header>
            <button
              type="button"
              className="a77-icon-btn"
              aria-label="Back"
              disabled={busy}
              onClick={() => {
                stopScan();
                if (clockFlow === "verify") {
                  setClockPreview(null);
                  setError("");
                  setClockFlow("scan");
                } else {
                  setClockFlow(null);
                }
              }}
            >
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="m12 19-7-7 7-7m-7 7h15" />
              </svg>
            </button>
            <b>{clockFlow === "scan" ? "Scan QR Code" : clockFlow === "verify" ? "Attendance Verification" : "Attendance Success"}</b>
            <span />
          </header>

          {clockFlow === "scan" && (
            <div className="a77-scanner-body">
              <h2>{clockActionType === "IN" ? "Clock In Verification" : "Clock Out Verification"}</h2>
              <p>Posisikan QR branch di dalam bingkai.</p>
              <div className="a77-camera">
                <video ref={videoRef} playsInline muted hidden={!scanning} aria-label="Kamera pemindai QR" />
                {!scanning && (
                  <div className="a77-camera-placeholder">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <path d="M8 3H3v5m13-5h5v5M3 16v5h5m13-5v5h-5M3 12h18" />
                    </svg>
                    <span>Camera preview</span>
                  </div>
                )}
                <div className="a77-frame"><i /><i /><i /><i /><em /></div>
              </div>
              <p role="status">{scanMessage || "Arahkan kamera ke QR branch."}</p>
              <div className="a77-camera-actions">
                <button type="button" className="a77-camera-retry" onClick={() => void startScan(clockActionType)}>
                  Enable / Retry Camera
                </button>
              </div>
            </div>
          )}

          {clockFlow === "verify" && (() => {
            const passed = !busy && !!clockPreview && clockPreview.locationValid && clockPreview.eligible;
            const errMsg = !busy ? (error || (clockPreview && !passed ? clockPreview.message : "")) : "";
            return (
              <div className="a77-result">
                <div className={`a77-result-icon ${busy ? "waiting" : passed ? "pass" : "fail"}`}>
                  {busy ? (
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <circle cx="12" cy="12" r="9" /><path d="M12 7v5l4 2" />
                    </svg>
                  ) : passed ? (
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <path d="m5 12 4 4L19 6" />
                    </svg>
                  ) : (
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <circle cx="12" cy="12" r="9" /><path d="M12 7v6m0 4h.01" />
                    </svg>
                  )}
                </div>
                <h2>{busy ? "Verifying Location…" : passed ? "Verification Passed" : "Verification Failed"}</h2>
                <p>{busy ? "Sistem mengambil lokasi perangkat secara otomatis." : "QR and location verification"}</p>
                <div className="a77-ver-list">
                  <div className="a77-ver-row">
                    <span className={clockPreview ? "a77-green" : "a77-muted"}>
                      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                        {clockPreview ? <path d="m5 12 4 4L19 6" /> : <><circle cx="12" cy="12" r="9" /><path d="M12 7v6m0 4h.01" /></>}
                      </svg>
                    </span>
                    <div><b>QR Code</b><small>{busy ? "Checking…" : clockPreview ? "Valid QR" : (errMsg || "QR tidak valid")}</small></div>
                  </div>
                  <div className="a77-ver-row">
                    <span className={clockPreview ? "a77-green" : "a77-muted"}>
                      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                        {clockPreview ? <path d="m5 12 4 4L19 6" /> : <><circle cx="12" cy="12" r="9" /><path d="M12 7v6m0 4h.01" /></>}
                      </svg>
                    </span>
                    <div><b>Branch</b><small>{clockPreview?.branchName || "—"}</small></div>
                  </div>
                  <div className="a77-ver-row">
                    <span className={clockPreview ? "a77-green" : "a77-muted"}>
                      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                        {clockPreview ? <path d="m5 12 4 4L19 6" /> : <><circle cx="12" cy="12" r="9" /><path d="M12 7v6m0 4h.01" /></>}
                      </svg>
                    </span>
                    <div><b>Current Location</b><small>{busy ? "Retrieving GPS…" : clockPreview ? `${clockPreview.distanceM} m from branch · GPS ±${Math.round(clockPreview.accuracyM)} m` : "Location not verified"}</small></div>
                  </div>
                  <div className="a77-ver-row">
                    <span className={passed ? "a77-green" : "a77-muted"}>
                      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                        {passed ? <path d="m5 12 4 4L19 6" /> : <><circle cx="12" cy="12" r="9" /><path d="M12 7v6m0 4h.01" /></>}
                      </svg>
                    </span>
                    <div><b>Geofence</b><small>{busy ? "Checking…" : clockPreview ? (clockPreview.locationValid ? `Within ${clockPreview.radiusM} m radius` : `Outside ${clockPreview.radiusM} m radius`) : "Not verified"}</small></div>
                  </div>
                </div>
                {errMsg && <div className="a77-error" role="alert">{errMsg}</div>}
                {busy ? (
                  <button type="button" className="btn a77-main-btn" onClick={() => { setClockPreview(null); setError(""); setClockFlow("scan"); }}>
                    Cancel
                  </button>
                ) : passed ? (
                  <button type="button" className="btn primary a77-main-btn" disabled={busy} onClick={() => void confirmClock()}>
                    Confirm {clockActionType === "IN" ? "Clock In" : "Clock Out"}
                  </button>
                ) : (
                  <button type="button" className="btn primary a77-main-btn" onClick={() => void startScan(clockActionType)}>
                    Try Again
                  </button>
                )}
              </div>
            );
          })()}

          {clockFlow === "success" && successRecord && (
            <div className="a77-result">
              <div className="a77-result-icon pass">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                  <path d="m5 12 4 4L19 6" />
                </svg>
              </div>
              <h2>{successRecord.type === "IN" ? "Clock In Successful!" : "Clock Out Successful!"}</h2>
              <p>Presensi berhasil dicatat.</p>
              <strong className="a77-success-time">{successRecord.timeWIB}</strong>
              <p>{successRecord.workDate} · {successRecord.branchName}</p>
              <div className="a77-ver-list">
                <div className="a77-ver-row">
                  <span className="a77-green">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="m5 12 4 4L19 6" /></svg>
                  </span>
                  <div><b>QR Verification</b><small>Passed</small></div>
                </div>
                <div className="a77-ver-row">
                  <span className="a77-green">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M20 10c0 6-8 11-8 11S4 16 4 10a8 8 0 0 1 16 0Z" /><circle cx="12" cy="10" r="2.5" /></svg>
                  </span>
                  <div><b>Location Verification</b><small>{successRecord.distanceM} m · Radius {successRecord.radiusM} m</small></div>
                </div>
              </div>
              <button type="button" className="btn primary a77-main-btn" onClick={() => setClockFlow(null)}>
                Done
              </button>
            </div>
          )}
        </section>
      </div>
    )}
  </main>;
}
