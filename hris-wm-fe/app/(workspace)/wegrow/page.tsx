"use client";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import ExcelJS from "exceljs";
import { api, type User } from "@/lib/api";
import { WeGrowStatusBadge } from "@/components/wegrow-status-badge";
import { useIsMobile } from "@/lib/use-is-mobile";

type Activity = {
  id: string;
  name: string;
  category: "Do More" | "Be More" | "Get More" | string;
  unit: string;
  description: string;
  evidenceRequirements: string;
  mode: "Manual" | "Automatic" | string;
  manualFallback?: boolean;
  active?: boolean;
  seedsRate: number;
};

type Evidence = {
  name: string;
  size: number;
  type?: string;
  url?: string;
  objectKey?: string;
};

type Submission = {
  id: string;
  activityId?: string;
  activity: string;
  unit?: string;
  quantity: number;
  rateSnapshot?: number;
  potentialSeeds: number;
  awardedSeeds?: number;
  status: string;
  submittedAt: string;
  activityDetails?: string;
  note?: string;
  evidence?: Evidence[];
};

type Board = {
  rank: number;
  name: string;
  employeeCode?: string;
  approvedSeeds: number;
  userId: string;
};

type PeriodInfo = {
  key: string;
  startDate: string;
  endDate: string;
  durationMonths: number;
  effectiveMonth?: string;
  effectiveDate?: string;
  nextStartDate?: string;
  cutoffDay: number;
  cutoffTime: string;
  cutoffAt: string;
  timezone: string;
  status: "open" | "ended" | "not_started" | string;
  canSubmit: boolean;
  message: string;
};

type WeGrowSummary = {
  activeSeeds: number;
  totalSeeds: number;
  approvedSeeds: number;
  pendingSubmissions: number;
  revisionSubmissions: number;
  pendingSeeds: number;
  period: PeriodInfo;
};

type LeaderboardResponse = {
  period: string;
  periodStart?: string;
  periodEnd?: string;
  items: Board[];
  myRank: number;
  mySeeds: number;
  totalGrowers: number;
};

const LEADERBOARD_PERIODS: [string, string][] = [
  ["active", "Active Period"],
  ["monthly", "Monthly"],
  ["quarterly", "Quarterly"],
  ["half-yearly", "Half-yearly"],
  ["annually", "Annually"],
  ["all", "All time"],
];

const MONTHS_ID = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];

const categoryClass = (c: string) => "wg-cat-pill cat-" + c.toLowerCase().replaceAll(" ", "-");

function fmtSeeds(n?: number) {
  return Number(n || 0).toLocaleString("id-ID", { maximumFractionDigits: 2 });
}

function formatIsoDate(iso?: string) {
  if (!iso) return "—";
  const [y, m, d] = iso.split("-").map(Number);
  if (!y || !m || !d) return iso;
  return `${d} ${MONTHS_ID[m - 1] ?? m} ${y}`;
}

function periodStatusLabel(status?: string) {
  if (status === "ended") return "Periode Berakhir";
  if (status === "not_started") return "Periode Belum Dimulai";
  return "Periode Aktif";
}

function isIntegratedAutomatic(activity: Activity) {
  return activity.mode === "Automatic" && activity.id === "wg-clock-in-streak";
}

function isClaimable(activity: Activity) {
  if (activity.active === false) return false;
  return activity.mode !== "Automatic" || Boolean(activity.manualFallback);
}

function activityIcon(a: Activity) {
  const map: Record<string, string> = {
    "wg-we-strength": "🤝",
    "wg-grow-hour-training": "🎓",
    "wg-strava": "🏃",
    "wg-1000-steps": "👟",
    "wg-episoden": "💬",
    "wg-duolingo": "🦉",
    "wg-weight-management": "⚖️",
    "wg-healthy-lunch": "🥗",
    "wg-clock-in-streak": "⏰",
    "wg-page-turner": "📚",
    "wg-quran-2-pages": "📖",
    "wg-quran-per-juz": "📗",
    "wg-daily-drill-fisio": "🩺",
    "wg-daily-drill-fo": "🧑‍💻",
  };
  if (map[a.id]) return map[a.id];
  if (a.category === "Be More") return "⚖️";
  if (a.category === "Get More") return "🌱";
  return "✦";
}

export default function WeGrowPage() {
  const [user, setUser] = useState<User | null>(null);
  const [summary, setSummary] = useState<WeGrowSummary | null>(null);
  const [activities, setActivities] = useState<Activity[]>([]);
  const [submissions, setSubmissions] = useState<Submission[]>([]);
  const [board, setBoard] = useState<Board[]>([]);
  const [boardStart, setBoardStart] = useState("");
  const [boardEnd, setBoardEnd] = useState("");
  const [boardLoading, setBoardLoading] = useState(false);
  const [myRank, setMyRank] = useState(0);
  const [mySeeds, setMySeeds] = useState(0);
  const [totalGrowers, setTotalGrowers] = useState(0);
  const [period, setPeriod] = useState("active");
  const [fullRankings, setFullRankings] = useState(false);
  const [rankSearch, setRankSearch] = useState("");
  const [exportModalOpen, setExportModalOpen] = useState(false);
  const [exportStatus, setExportStatus] = useState("all");
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState("");
  const [hrReport, setHrReport] = useState<{
    periodWindow: { label: string };
    periodTotals: {
      approvedSeeds: number;
      activeGrowers: number;
      pendingReview: number;
      catalogueCount: number;
    };
    allTimeTotals: {
      approvedSeeds: number;
      activeGrowers: number;
    };
    itemsCount: number;
  } | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState("");
  const [selected, setSelected] = useState<Activity | null>(null);
  const [editingSubmission, setEditingSubmission] = useState<Submission | null>(null);
  const [retainedEvidence, setRetainedEvidence] = useState<Evidence[]>([]);
  const [detail, setDetail] = useState<Submission | null>(null);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [quantity, setQuantity] = useState("1");
  const [details, setDetails] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const [message, setMessage] = useState("");
  const [activityPeriod, setActivityPeriod] = useState("all");
  const [activityStatus, setActivityStatus] = useState("all");
  const [page, setPage] = useState(1);

  const totalPages = Math.max(1, Math.ceil(submissions.length / 10));
  const activePeriod = summary?.period ?? null;
  const canSubmitPeriod = activePeriod ? activePeriod.canSubmit : false;
  const eligibleActivities = activities.filter(isClaimable);
  const isMobile = useIsMobile();
  const canHRWeGrow = Boolean(
    user?.roles?.includes("superadmin") ||
    user?.permissions?.some((p) =>
      ["wegrow.read_verification_queue", "wegrow.verify", "wegrow.configure"].includes(p)
    )
  );
  const canExportSeeds = Boolean(user?.permissions?.includes("wegrow.export"));

  const loadLeaderboard = useCallback(async () => {
    setBoardLoading(true);
    try {
      const b = await api<LeaderboardResponse>(
        `wegrow/leaderboard?period=${encodeURIComponent(period)}${fullRankings ? "&all=true" : ""}`
      );
      setBoard(b.items);
      setBoardStart(b.periodStart || "");
      setBoardEnd(b.periodEnd || "");
      setMyRank(b.myRank);
      setMySeeds(b.mySeeds ?? 0);
      setTotalGrowers(b.totalGrowers ?? b.items.length);
      if (fullRankings && canExportSeeds) {
        const rep = await api<{
          periodWindow: { label: string };
          periodTotals: {
            approvedSeeds: number;
            activeGrowers: number;
            pendingReview: number;
            catalogueCount: number;
          };
          allTimeTotals: {
            approvedSeeds: number;
            activeGrowers: number;
          };
          items: unknown[];
        }>(`wegrow/report?period=${encodeURIComponent(period)}`);
        setHrReport({
          periodWindow: rep.periodWindow,
          periodTotals: rep.periodTotals,
          allTimeTotals: rep.allTimeTotals,
          itemsCount: rep.items.length,
        });
      }
    } catch (e) {
      setMessage(e instanceof Error ? e.message : "Leaderboard belum dapat dimuat.");
    } finally {
      setBoardLoading(false);
    }
  }, [period, fullRankings, canExportSeeds]);

  const handleExport = async (format: "csv" | "xlsx") => {
    setExporting(true);
    setExportError("");
    try {
      const qs = new URLSearchParams({
        period,
        status: exportStatus,
      });
      if (rankSearch.trim()) {
        qs.set("q", rankSearch.trim());
      }
      const res = await fetch(`/api/hris/wegrow/export?${qs.toString()}`, {
        method: "GET",
        credentials: "same-origin",
      });
      if (!res.ok) {
        let errMessage = "Gagal mengekspor Seeds WeGrow.";
        try {
          const payload = (await res.json()) as { error?: { message?: string } };
          if (payload?.error?.message) {
            errMessage = payload.error.message;
          }
        } catch {
          // ignore non-JSON body
        }
        throw new Error(errMessage);
      }
      const rowCount = Number(res.headers.get("X-Export-Rows") || "0");
      const disposition = res.headers.get("Content-Disposition") || "";
      const filenameMatch = disposition.match(/filename="?([^";]+)"?/i);
      const csvFilename = filenameMatch?.[1] || `wegrow_seeds_${period}.csv`;

      let downloadBlob: Blob;
      let downloadName = csvFilename;
      if (format === "xlsx") {
        const csvText = await res.text();
        const rows = csvText
          .replace(/^\uFEFF/, "")
          .split(/\r?\n/)
          .filter(line => line.trim().length > 0)
          .map(line => line.split(",").map(cell => cell.replace(/^"|"$/g, "").replace(/""/g, '"')));
        const workbook = new ExcelJS.Workbook();
        const sheet = workbook.addWorksheet("WeGrow Seeds");
        for (const row of rows) sheet.addRow(row);
        if (rows.length > 0) sheet.getRow(1).font = { bold: true };
        const buffer = await workbook.xlsx.writeBuffer();
        downloadBlob = new Blob([buffer], { type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" });
        downloadName = csvFilename.replace(/\.csv$/i, ".xlsx");
      } else {
        downloadBlob = await res.blob();
      }

      const url = URL.createObjectURL(downloadBlob);
      const link = document.createElement("a");
      link.href = url;
      link.download = downloadName;
      document.body.appendChild(link);
      link.click();
      link.remove();
      URL.revokeObjectURL(url);

      setExportModalOpen(false);
      const label = format === "xlsx" ? "Excel" : "CSV";
      setMessage(
        rowCount === 0
          ? `Ekspor ${label} selesai (0 baris data pada filter saat ini).`
          : `Ekspor ${label} WeGrow berhasil (${rowCount} baris).`
      );
    } catch (e) {
      setExportError(e instanceof Error ? e.message : "Gagal mengekspor Seeds WeGrow.");
    } finally {
      setExporting(false);
    }
  };

  const loadSubmissions = useCallback(async () => {
    const qs = new URLSearchParams({
      scope: "own",
      period: activityPeriod,
      status: activityStatus,
    });
    const s = await api<{ items: Submission[] }>(`wegrow/submissions?${qs.toString()}`);
    setSubmissions(s.items);
    setPage(1);
    return s.items;
  }, [activityPeriod, activityStatus]);

  const loadBase = useCallback(async () => {
    setLoading(true);
    setLoadError("");
    try {
      const [me, sum, a, ownItems] = await Promise.all([
        api<User>("auth/session"),
        api<WeGrowSummary>("wegrow/summary"),
        api<Activity[]>("wegrow/activities?activeOnly=true"),
        loadSubmissions(),
      ]);
      setUser(me);
      setSummary(sum);
      setActivities(a.filter((item) => item.active !== false));
      if (typeof window !== "undefined") {
        const subId = new URLSearchParams(window.location.search).get("submission");
        if (subId) {
          const found = ownItems.find((item) => item.id === subId);
          if (found) setDetail(found);
        }
      }
    } catch (e) {
      setLoadError(e instanceof Error ? e.message : "WeGrow belum dapat dimuat.");
    } finally {
      setLoading(false);
    }
  }, [loadSubmissions]);

  const load = useCallback(async () => {
    await Promise.all([loadBase(), loadLeaderboard()]);
  }, [loadBase, loadLeaderboard]);

  useEffect(() => {
    void loadBase();
  }, [loadBase]);

  useEffect(() => {
    void loadLeaderboard();
  }, [loadLeaderboard]);

  useEffect(() => {
    if (!message) return;
    const t = setTimeout(() => setMessage(""), 4500);
    return () => clearTimeout(t);
  }, [message]);

  const closeSubmissionModal = () => {
    setSelected(null);
    setEditingSubmission(null);
    setRetainedEvidence([]);
    setConfirmOpen(false);
    setQuantity("1");
    setDetails("");
    setFiles([]);
  };

  const openActivityForm = (activity: Activity) => {
    if (!isClaimable(activity)) {
      setMessage(
        isIntegratedAutomatic(activity)
          ? "Clock In Streak dikreditkan otomatis setelah enam hari kerja terjadwal dengan Clock In valid; hari OFF tidak memutus streak."
          : "Aktivitas automatic ini belum terintegrasi dan belum menyediakan klaim manual."
      );
      return;
    }
    if (!canSubmitPeriod) {
      setMessage(
        activePeriod?.message ||
          "Pengajuan aktivitas sedang ditutup karena di luar periode aktif."
      );
      return;
    }
    setEditingSubmission(null);
    setRetainedEvidence([]);
    setQuantity("1");
    setDetails("");
    setFiles([]);
    setSelected(activity);
  };

  const openRevisionEdit = (sub: Submission) => {
    if (!canSubmitPeriod) {
      setMessage(
        activePeriod?.message ||
          "Revisi tidak dapat dikirim karena periode aktif telah berakhir atau belum dimulai."
      );
      return;
    }
    const matched =
      activities.find((a) => (sub.activityId ? a.id === sub.activityId : a.name === sub.activity)) ?? {
        id: sub.activityId || sub.id,
        name: sub.activity,
        category: "Do More",
        unit: sub.unit || "activity",
        description: "",
        evidenceRequirements: "",
        mode: "Manual",
        seedsRate: sub.rateSnapshot ?? 0,
      };
    setDetail(null);
    setEditingSubmission(sub);
    setRetainedEvidence(Array.isArray(sub.evidence) ? sub.evidence : []);
    setQuantity(String(sub.quantity || 1));
    setDetails(sub.activityDetails || "");
    setFiles([]);
    setSelected(matched);
  };

  const openSubmit = () => {
    if (!canSubmitPeriod) {
      setMessage(
        activePeriod?.message ||
          "Pengajuan aktivitas sedang ditutup karena di luar periode aktif."
      );
      return;
    }
    const first = eligibleActivities[0];
    if (first) {
      setEditingSubmission(null);
      setRetainedEvidence([]);
      setQuantity("1");
      setDetails("");
      setFiles([]);
      setSelected(first);
    } else {
      setMessage("Belum ada aktivitas eligible yang tersedia.");
    }
  };

  const validate = () => {
    if (!canSubmitPeriod) {
      return (
        activePeriod?.message ||
        "Pengajuan tidak dapat dikirim karena periode aktif belum mulai atau sudah berakhir."
      );
    }
    const total = files.reduce((n, f) => n + f.size, 0);
    if (!Number(quantity) || Number(quantity) <= 0 || !Number.isInteger(Number(quantity))) {
      return "Quantity harus berupa angka bulat lebih besar dari 0.";
    }
    if (details.trim().length < 6) {
      return "Activity details / evidence description minimal 6 karakter.";
    }
    const evidenceCount = (editingSubmission ? retainedEvidence.length : 0) + files.length;
    if (evidenceCount === 0) return "Evidence wajib dilampirkan.";
    if (evidenceCount > 5 || files.some((f) => f.size > 10 * 1024 * 1024) || total > 25 * 1024 * 1024) {
      return "Maksimal 5 file, 10 MB per file, total 25 MB.";
    }
    return "";
  };

  const openConfirmation = () => {
    const error = validate();
    if (error) return setMessage(error);
    setConfirmOpen(true);
  };

  const confirmSubmit = async () => {
    if (!selected || submitting) return;
    if (!canSubmitPeriod) {
      setConfirmOpen(false);
      setMessage(activePeriod?.message || "Periode pengajuan tidak aktif.");
      return;
    }
    setSubmitting(true);
    try {
      const uploaded = await Promise.all(
        files.map(async (file) => {
          const form = new FormData();
          form.append("file", file);
          return api<{ name: string; size: number; type: string; objectKey: string; url: string }>(
            "wegrow/evidence",
            "POST",
            form
          );
        })
      );
      if (editingSubmission) {
        await api(`wegrow/submissions/${editingSubmission.id}/resubmit`, "POST", {
          quantity: Number(quantity),
          activityDetails: details.trim(),
          evidence: [...retainedEvidence, ...uploaded],
        });
        setMessage("Revisi aktivitas berhasil dikirim ulang untuk verifikasi HR.");
      } else {
        await api("wegrow/submissions", "POST", {
          activityId: selected.id,
          quantity: Number(quantity),
          activityDetails: details.trim(),
          idempotencyKey: crypto.randomUUID(),
          evidence: uploaded,
        });
        setMessage("Aktivitas berhasil dikirim untuk verifikasi HR.");
      }
      closeSubmissionModal();
      await load();
    } catch (e) {
      setConfirmOpen(false);
      setMessage(e instanceof Error ? e.message : "Submission gagal dikirim.");
    } finally {
      setSubmitting(false);
    }
  };

  const periodRangeShort = activePeriod
    ? `${formatIsoDate(activePeriod.startDate)} – ${formatIsoDate(activePeriod.endDate)}`
    : "—";

  const pendingFootText = summary
    ? summary.revisionSubmissions > 0
      ? `${fmtSeeds(summary.pendingSeeds)} potensi Seeds · ${summary.revisionSubmissions} perlu revisi`
      : `${fmtSeeds(summary.pendingSeeds)} potensi Seeds menunggu review`
    : "Menunggu verifikasi HR";

  const filteredBoard = fullRankings
    ? board.filter((r) => {
        const q = rankSearch.trim().toLowerCase();
        if (!q) return true;
        return `${r.name} ${r.employeeCode || ""}`.toLowerCase().includes(q);
      })
    : board;

  const podiumSlots: [number, string, number][] = [
    [1, "🥈", 104],
    [0, "🥇", 142],
    [2, "🥉", 84],
  ];

  const boardRangeLabel =
    period === "all"
      ? "Semua waktu (All time)"
      : boardStart && boardEnd
      ? `${formatIsoDate(boardStart)} – ${formatIsoDate(boardEnd)}`
      : activePeriod && period === "active"
      ? periodRangeShort
      : "";

  const renderLeaderboard = () => (
    <section className={`panel wg-leaderboard-panel${boardLoading ? " is-updating" : ""}`}>
      <div className="home-section-heading">
        <div>
          <p className="eyebrow">YOUR COMMUNITY</p>
          <h2>{fullRankings ? "All Rankings" : "Top Growers"}</h2>
          {boardRangeLabel && (
            <p className="muted wg-board-window">
              Rentang: {boardRangeLabel}
              {boardLoading ? " · Memuat…" : ""}
            </p>
          )}
        </div>
        {fullRankings && (
          <div style={{ display: "flex", gap: "8px", alignItems: "center", flexWrap: "wrap" }}>
            {canExportSeeds && (
              <button
                type="button"
                className="btn sm primary"
                onClick={() => {
                  setExportError("");
                  setExportModalOpen(true);
                }}
              >
                Export Seeds
              </button>
            )}
            <button
              type="button"
              className="btn sm"
              onClick={() => {
                setFullRankings(false);
                setRankSearch("");
              }}
            >
              ← Back
            </button>
          </div>
        )}
      </div>

      <div className="wg-period-tabs" role="tablist" aria-label="Filter periode leaderboard">
        {LEADERBOARD_PERIODS.map(([key, label]) => (
          <button
            key={key}
            type="button"
            role="tab"
            aria-selected={period === key}
            className={period === key ? "chosen" : ""}
            onClick={() => setPeriod(key)}
          >
            {label}
          </button>
        ))}
      </div>

      {myRank > 0 && (
        <div className="wg-my-rank-card">
          <div>
            <small>Your Rank</small>
            <strong>#{myRank}</strong>
          </div>
          <div className="wg-my-rank-seeds">
            <small>Seeds in this period</small>
            <b>{fmtSeeds(mySeeds)} Seeds</b>
          </div>
        </div>
      )}

      {fullRankings ? (
        <>
          <input
            type="search"
            className="field wg-rank-search"
            placeholder="Search employee"
            aria-label="Search employee"
            value={rankSearch}
            onChange={(e) => setRankSearch(e.target.value)}
          />
          <div className="wg-rank-list" role="list">
            <div className="wg-rank-list-head">
              <span>Rank</span>
              <span>Grower</span>
              <span>Seeds</span>
            </div>
            {filteredBoard.map((r) => {
              const isMe = user?.id === r.userId;
              return (
                <div
                  key={r.userId}
                  className={`wg-rank-row${isMe ? " is-me" : ""}`}
                  role="listitem"
                >
                  <span className="wg-rank-num">#{r.rank}</span>
                  <div className="wg-rank-name">
                    {r.name}
                    {isMe && <small> (You)</small>}
                  </div>
                  <strong className="wg-rank-pts">{fmtSeeds(r.approvedSeeds)}</strong>
                </div>
              );
            })}
            {!filteredBoard.length && (
              <p className="muted wg-rank-empty">Tidak ada karyawan yang sesuai pencarian.</p>
            )}
          </div>
        </>
      ) : (
        <>
          <div className="wg-podium">
            {podiumSlots.map(([idx, medal, height]) => {
              const entry = board[idx];
              return (
                <div className={`wg-podium-slot${idx === 0 ? " winner" : ""}`} key={idx}>
                  <div className="wg-podium-medal" aria-hidden="true">
                    {medal}
                  </div>
                  <strong>
                    {entry ? entry.name : "Belum ada"}
                    {entry && user?.id === entry.userId ? " (You)" : ""}
                  </strong>
                  <span>{entry ? `${fmtSeeds(entry.approvedSeeds)} Seeds` : "0 Seeds"}</span>
                  <div className="wg-podium-column" style={{ height: `${height}px` }}>
                    #{idx + 1}
                  </div>
                </div>
              );
            })}
          </div>

          <div className="wg-rank-list" role="list">
            <div className="wg-rank-list-head">
              <span>Rank</span>
              <span>Grower</span>
              <span>Seeds</span>
            </div>
            {board.slice(3, 10).map((r) => {
              const isMe = user?.id === r.userId;
              return (
                <div
                  key={r.userId}
                  className={`wg-rank-row${isMe ? " is-me" : ""}`}
                  role="listitem"
                >
                  <span className="wg-rank-num">#{r.rank}</span>
                  <div className="wg-rank-name">
                    {r.name}
                    {isMe && <small> (You)</small>}
                  </div>
                  <strong className="wg-rank-pts">{fmtSeeds(r.approvedSeeds)}</strong>
                </div>
              );
            })}
            {board.length <= 3 && (
              <p className="muted wg-rank-empty">
                {board.length === 0
                  ? "Belum ada grower aktif pada periode ini."
                  : "Belum ada peringkat tambahan di bawah Top 3."}
              </p>
            )}
          </div>

          {totalGrowers > 0 && (
            <button
              type="button"
              className="btn wg-view-all-btn"
              onClick={() => {
                setFullRankings(true);
                window.scrollTo({ top: 0, behavior: "smooth" });
              }}
            >
              View All Rankings ({totalGrowers}) →
            </button>
          )}
        </>
      )}
    </section>
  );

  return (
    <div className="wg-workspace">
      {message && (
        <div
          className={"wegrow-toast " + (message.includes("berhasil") ? "wegrow-toast-success" : "")}
          role="status"
        >
          <span className="wegrow-toast-icon">{message.includes("berhasil") ? "✓" : "⊘"}</span>
          <span className="wegrow-toast-message">{message}</span>
          <button type="button" onClick={() => setMessage("")} aria-label="Tutup pesan">
            ×
          </button>
        </div>
      )}

      {canHRWeGrow && !isMobile && (
        <div className="wg-workspace-tabs" role="tablist" aria-label="WeGrow workspace">
          <Link href="/wegrow" role="tab" aria-selected="true" className="active">
            My WeGrow
          </Link>
          <Link href="/wegrow/review" role="tab" aria-selected="false">
            HR Verification &amp; Rules
          </Link>
        </div>
      )}

      {loadError && (
        <div className="panel wg-error-state" role="alert">
          <div>
            <strong>Data WeGrow belum dapat dimuat</strong>
            <p className="muted">{loadError}</p>
          </div>
          <button className="btn primary" type="button" onClick={() => void load()}>
            Coba lagi
          </button>
        </div>
      )}

      {loading && !summary ? (
        <section className="panel" aria-busy="true" aria-live="polite">
          <div className="admin-loading-state">
            <span>Memuat dashboard WeGrow &amp; katalog aktivitas…</span>
            <div className="admin-skeleton" />
            <div className="admin-skeleton" />
            <div className="admin-skeleton" />
          </div>
        </section>
      ) : fullRankings ? (
        <>
          <div className="wg-compact-head">
            <h1>WeGrow</h1>
          </div>
          {canExportSeeds && hrReport && (
            <div className="stats wg-stats-4" aria-label="Ringkasan HR WeGrow">
              <div className="stat">
                <small>Approved Seeds ({period === "all" ? "All-Time" : "Periode"})</small>
                <strong className="num">{fmtSeeds(hrReport.periodTotals.approvedSeeds)}</strong>
                <span className="foot">
                  All-time: {fmtSeeds(hrReport.allTimeTotals.approvedSeeds)}
                </span>
              </div>
              <div className="stat">
                <small>Active Growers</small>
                <strong className="num">{hrReport.periodTotals.activeGrowers}</strong>
                <span className="foot">All-time: {hrReport.allTimeTotals.activeGrowers}</span>
              </div>
              <div className="stat">
                <small>Pending Review</small>
                <strong className="num">{hrReport.periodTotals.pendingReview}</strong>
                <span className="foot">Menunggu verifikasi HR</span>
              </div>
              <div className="stat">
                <small>Activity Catalogue</small>
                <strong className="num">{hrReport.periodTotals.catalogueCount}</strong>
                <span className="foot">Aktivitas aktif</span>
              </div>
            </div>
          )}
          {renderLeaderboard()}
        </>
      ) : (
        <>
          {/* Mobile unified summary card (V95 prototype) */}
          <div className="wg95-mobile-summary">
            <h1>WeGrow</h1>
            <section className="wg95-seeds" aria-label="My WeGrow progress">
              <div className="wg95-main">
                <div>
                  <span className="wg95-caption">Active Seeds</span>
                  <div className="wg95-value">
                    {fmtSeeds(summary?.activeSeeds)} <span>Seeds</span>
                  </div>
                </div>
                <span className="wg95-leaf" aria-hidden="true">
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.65" strokeLinecap="round" strokeLinejoin="round">
                    <path d="M12 21v-9M12 15C5 15 3 11 3 5c6 0 9 3 9 8M12 12c0-6 3-9 9-9 0 6-3 10-9 10" />
                  </svg>
                </span>
              </div>
              <div className="wg95-period">
                <span>Active period</span>
                <b>
                  {periodRangeShort} ({activePeriod?.cutoffTime || "23:59:59"} WIB)
                </b>
              </div>
              <div className="wg95-stats">
                <div>
                  <span>Total Seeds</span>
                  <b>{fmtSeeds(summary?.totalSeeds)}</b>
                </div>
                <div>
                  <span>Pending activities</span>
                  <b>{summary?.pendingSubmissions ?? 0}</b>
                </div>
              </div>
              <button
                type="button"
                className="btn primary wg95-submit"
                disabled={!canSubmitPeriod || !eligibleActivities.length}
                onClick={openSubmit}
              >
                {canSubmitPeriod ? "+ Plant a new activity" : periodStatusLabel(activePeriod?.status)}
              </button>
            </section>
          </div>

          {/* Desktop header + 4 KPIs (V72 + V64 prototype) */}
          <div className="wg-desktop-head">
            <div>
              <h1>WeGrow</h1>
              <p className="muted">
                Lakukan aktivitas, laporkan buktinya, dan kumpulkan Seeds setelah disetujui HR.
              </p>
            </div>
            <button
              type="button"
              className="btn primary"
              onClick={openSubmit}
              disabled={!canSubmitPeriod || !eligibleActivities.length}
              title={!canSubmitPeriod && activePeriod ? activePeriod.message : undefined}
            >
              {canSubmitPeriod ? "+ Plant a new activity" : periodStatusLabel(activePeriod?.status)}
            </button>
          </div>

          {activePeriod && !activePeriod.canSubmit && (
            <section
              className={`panel wg-period-banner status-${activePeriod.status}`}
              role="alert"
            >
              <div className="wg-period-meta">
                <span className={`wg-period-pill status-${activePeriod.status}`}>
                  {periodStatusLabel(activePeriod.status)}
                </span>
                <strong>
                  Periode Aktif: {periodRangeShort} · {activePeriod.durationMonths} bulan (cutoff{" "}
                  {activePeriod.cutoffTime} WIB)
                </strong>
                <p className="muted">{activePeriod.message}</p>
              </div>
              <span className="wg-period-tz">{activePeriod.timezone}</span>
            </section>
          )}

          <div className="stats wg-stats-4 wg-desktop-kpis">
            <div className="stat">
              <small>Active Seeds</small>
              <strong className="num">{fmtSeeds(summary?.activeSeeds)}</strong>
              <span className="foot">{periodRangeShort}</span>
            </div>
            <div className="stat">
              <small>Total Seeds (All-Time)</small>
              <strong className="num">{fmtSeeds(summary?.totalSeeds)}</strong>
              <span className="foot">Tidak di-reset saat periode berganti</span>
            </div>
            <div className="stat">
              <small>Pending Submissions</small>
              <strong className="num">{summary?.pendingSubmissions ?? 0}</strong>
              <span className="foot">{pendingFootText}</span>
            </div>
            <div className="stat">
              <small>Periode Aktif</small>
              <strong className="num wg-kpi-period">{periodRangeShort}</strong>
              <span className="foot">
                Cutoff otomatis {activePeriod?.cutoffTime || "23:59:59"} WIB
              </span>
            </div>
          </div>

          {/* 1. Leaderboard (V38 hierarchy) */}
          {renderLeaderboard()}

          {/* 2. My Activities */}
          <section className="panel">
            <div className="home-section-heading">
              <div>
                <p className="eyebrow">YOUR PROGRESS</p>
                <h2>My Activities</h2>
                <p className="muted">
                  Pantau aktivitas yang sudah dikirim, menunggu review, atau telah disetujui.
                </p>
              </div>
              <div className="wg-history-head-actions">
                <span className="wg-auto-date-tag">Submission date is automatic</span>
                <button
                  className="btn sm"
                  onClick={openSubmit}
                  disabled={!canSubmitPeriod || !eligibleActivities.length}
                >
                  + New activity
                </button>
              </div>
            </div>
            <div
              className="desktop-filters"
              style={{ marginBottom: "14px", width: "100%", minWidth: 0, gap: "10px" }}
            >
              <select
                value={activityPeriod}
                onChange={(e) => setActivityPeriod(e.target.value)}
                aria-label="Filter periode My Activities"
                style={{ minWidth: "170px", maxWidth: "100%" }}
              >
                <option value="all">All Periods</option>
                <option value="active">Active Period</option>
                <option value="monthly">Monthly</option>
                <option value="quarterly">Quarterly</option>
                <option value="half-yearly">Half-yearly</option>
                <option value="annually">Annually</option>
              </select>
              <select
                value={activityStatus}
                onChange={(e) => setActivityStatus(e.target.value)}
                aria-label="Filter status My Activities"
                style={{ minWidth: "210px", maxWidth: "100%" }}
              >
                <option value="all">All Statuses</option>
                <option value="Pending verification">Pending verification</option>
                <option value="Approved · Points credited">Approved · Points credited</option>
                <option value="Need Revision">Need Revision</option>
                <option value="Rejected">Rejected</option>
              </select>
            </div>
            <div className="table-scroll">
              <table className="wg-responsive-table">
                <thead>
                  <tr>
                    <th>Submission Date</th>
                    <th>Activity</th>
                    <th>Quantity</th>
                    <th>Estimated / Awarded Seeds</th>
                    <th>Status</th>
                    <th>Action</th>
                  </tr>
                </thead>
                <tbody>
                  {submissions.slice((page - 1) * 10, page * 10).map((s) => {
                    const isApproved = s.status === "Approved · Points credited";
                    const shownSeeds = isApproved
                      ? (s.awardedSeeds ?? s.potentialSeeds)
                      : s.potentialSeeds;
                    return (
                    <tr
                      key={s.id}
                      className="clickable-row"
                      tabIndex={0}
                      onClick={() => setDetail(s)}
                      onKeyDown={(e) => {
                        if (e.key === "Enter" || e.key === " ") {
                          e.preventDefault();
                          setDetail(s);
                        }
                      }}
                    >
                      <td data-label="Submission Date">
                        {new Date(s.submittedAt).toLocaleDateString("id-ID")}
                      </td>
                      <td data-label="Activity">{s.activity}</td>
                      <td data-label="Quantity">
                        {fmtSeeds(s.quantity)} {s.unit || ""}
                      </td>
                      <td data-label="Estimated / Awarded Seeds">
                        <strong>{fmtSeeds(shownSeeds)}</strong>
                      </td>
                      <td data-label="Status">
                        <WeGrowStatusBadge status={s.status} />
                      </td>
                      <td data-label="Action">
                        <div className="row-actions">
                          <button
                            className="btn sm"
                            onClick={(e) => {
                              e.stopPropagation();
                              setDetail(s);
                            }}
                          >
                            View
                          </button>
                          {s.status === "Need Revision" && (
                            <button
                              className="btn sm primary"
                              disabled={!canSubmitPeriod}
                              onClick={(e) => {
                                e.stopPropagation();
                                openRevisionEdit(s);
                              }}
                            >
                              Edit
                            </button>
                          )}
                        </div>
                      </td>
                    </tr>
                    );
                  })}
                </tbody>
              </table>
              {!submissions.length && <p className="muted">Belum ada submission.</p>}
            </div>
            {submissions.length > 0 && (
              <div className="admin-pagination">
                <button className="btn" disabled={page <= 1} onClick={() => setPage(page - 1)}>
                  Sebelumnya
                </button>
                <span>
                  Halaman {page} dari {totalPages}
                </span>
                <button
                  className="btn"
                  disabled={page >= totalPages}
                  onClick={() => setPage(page + 1)}
                >
                  Berikutnya
                </button>
              </div>
            )}
          </section>

          {/* 3. Explore Activities */}
          <section className="panel">
            <div className="home-section-heading">
              <div>
                <p className="eyebrow">TAKE ACTION</p>
                <h2>Explore Activities</h2>
                <p className="muted">Do More · Be More · Get More — pilih aktivitas dan unggah buktinya.</p>
              </div>
              <span className="muted">
                {activePeriod
                  ? `Cutoff ${formatIsoDate(activePeriod.endDate)} ${activePeriod.cutoffTime} WIB`
                  : "Asia/Jakarta"}
              </span>
            </div>
            {activities.length === 0 ? (
              <p className="muted">Belum ada aktivitas WeGrow yang aktif pada katalog saat ini.</p>
            ) : (
              <div className="wg-activity-grid">
                {activities.map((a) => {
                  const isAuto = a.mode === "Automatic";
                  const isIntegrated = isIntegratedAutomatic(a);
                  const hasFallback = isAuto && Boolean(a.manualFallback);
                  const claimable = isClaimable(a);
                  const blockedByPeriod = claimable && !canSubmitPeriod;
                  return (
                    <button
                      type="button"
                      className={`wg-activity-tile${!claimable ? " is-automatic" : ""}${blockedByPeriod ? " is-blocked" : ""}`}
                      key={a.id}
                      onClick={() => openActivityForm(a)}
                      aria-disabled={!claimable || blockedByPeriod}
                    >
                      <div className="wg-activity-tile-top">
                        <span className="wg-tile-icon" aria-hidden="true">
                          {activityIcon(a)}
                        </span>
                        <span className="wg-activity-tags">
                          <span className={categoryClass(a.category)}>{a.category}</span>
                          <span
                            className={`wg-mode-pill ${
                              isIntegrated
                                ? "mode-auto-ready"
                                : hasFallback
                                ? "mode-auto-fallback"
                                : isAuto
                                ? "mode-auto-pending"
                                : "mode-manual"
                            }`}
                          >
                            {isIntegrated
                              ? "Automatic · Terintegrasi"
                              : hasFallback
                              ? "Manual evidence required"
                              : isAuto
                              ? "Automatic · Belum Terintegrasi"
                              : "Manual"}
                          </span>
                        </span>
                      </div>
                      <strong className="wg-tile-name">{a.name}</strong>
                      <small className="wg-activity-desc">{a.description || "Aktivitas WeGrow."}</small>
                      <small className="wg-activity-evidence">
                        <b>Syarat bukti:</b> {a.evidenceRequirements || "Lampirkan bukti aktivitas."}
                      </small>
                      <div className="wg-activity-footer">
                        <span className="seed-badge">
                          +{fmtSeeds(a.seedsRate)} Seeds / {a.unit}
                        </span>
                        {blockedByPeriod && (
                          <span className="wg-blocked-note">
                            {periodStatusLabel(activePeriod?.status)}
                          </span>
                        )}
                        {isAuto && !isIntegrated && !hasFallback && (
                          <span className="wg-blocked-note">Belum memberi poin otomatis</span>
                        )}
                      </div>
                    </button>
                  );
                })}
              </div>
            )}
          </section>

          {/* 4. Collapsible Guide Accordion (V37/V38 prototype) */}
          <details className="wg-help-accordion">
            <summary>🌱 Panduan WeGrow · Grow in four steps</summary>
            <div className="wg-help-body">
              <div className="step-grid">
                {[
                  ["plant", "Plant", "Lakukan aktivitas"],
                  ["cultivate", "Cultivate", "Laporkan dan unggah bukti"],
                  ["grow", "Grow", "Seeds bertambah setelah approved"],
                  ["bloom", "Bloom", "Lihat progres dan leaderboard"],
                ].map(([n, t, d]) => (
                  <div className="step-card" key={n}>
                    <b>
                      <StepIcon kind={n} />
                    </b>
                    <strong>{t}</strong>
                    <p>{d}</p>
                  </div>
                ))}
              </div>
              <p className="notice wg-help-notice">
                Total Seeds tidak pernah di-reset. Active Seeds dihitung ulang otomatis pada setiap
                awal periode WeGrow berdasarkan submission approved dalam periode berjalan sebelum
                cutoff 23:59:59 WIB.
              </p>
            </div>
          </details>
        </>
      )}

      {/* Form HR049 Submission Modal */}
      {selected && (
        <div className="modal-bg">
          <div className="modal" role="dialog" aria-modal="true">
            <div className="modal-head">
              <div>
                <p className="eyebrow">WEGROW SUBMISSION</p>
                <h2>{editingSubmission ? "✏️ Revise & resubmit" : "🌱 Plant an activity"}</h2>
                <p>
                  {editingSubmission
                    ? "Perbaiki detail atau bukti sesuai catatan HR, lalu kirim ulang."
                    : "Lengkapi detail aktivitas dan bukti Anda untuk verifikasi HR."}
                </p>
              </div>
              <button className="close" onClick={closeSubmissionModal} aria-label="Tutup">
                ×
              </button>
            </div>
            <div className="modal-body">
              {editingSubmission?.note && (
                <p className="notice" role="status">
                  <strong>Catatan revisi HR:</strong> {editingSubmission.note}
                </p>
              )}
              {activePeriod && (
                <p className="notice" role={canSubmitPeriod ? "status" : "alert"}>
                  <strong>Periode WeGrow:</strong> {formatIsoDate(activePeriod.startDate)} sampai{" "}
                  {formatIsoDate(activePeriod.endDate)} · {activePeriod.durationMonths} bulan.
                  <br />
                  Cutoff submission otomatis pada{" "}
                  <strong>
                    {formatIsoDate(activePeriod.endDate)} pukul {activePeriod.cutoffTime} WIB
                  </strong>
                  .{!canSubmitPeriod ? ` ${activePeriod.message}` : ""}
                </p>
              )}
              <div className="form-field">
                <label>
                  Activity <span className="required">*</span>
                </label>
                <select
                  className="field"
                  value={selected.id}
                  disabled={!!editingSubmission}
                  onChange={(e) => {
                    const next = eligibleActivities.find((a) => a.id === e.target.value);
                    if (next) setSelected(next);
                  }}
                >
                  {editingSubmission ? (
                    <option value={selected.id}>
                      {selected.name} ·{" "}
                      {fmtSeeds(editingSubmission.rateSnapshot ?? selected.seedsRate)} Seeds/
                      {selected.unit}
                    </option>
                  ) : (
                    eligibleActivities.map((a) => (
                      <option key={a.id} value={a.id}>
                        {a.name} ({a.category}) · {fmtSeeds(a.seedsRate)} Seeds/{a.unit}
                      </option>
                    ))
                  )}
                </select>
              </div>
              <div className="form-grid">
                <div className="form-field">
                  <label>Submission date</label>
                  <input className="field" value="Otomatis saat dikirim" disabled />
                  <small className="muted">Tanggal tidak bisa dipilih atau diubah</small>
                </div>
                <div className="form-field">
                  <label>
                    Quantity / achievement <span className="required">*</span>
                  </label>
                  <input
                    className="field"
                    type="number"
                    min="1"
                    step="1"
                    value={quantity}
                    onChange={(e) => setQuantity(e.target.value)}
                  />
                  <small className="muted">Satuan: {selected.unit}</small>
                </div>
              </div>
              <div className="wg-modal-requirements">
                <strong>
                  Syarat bukti ({selected.category}
                  {selected.mode === "Automatic" && selected.manualFallback
                    ? " · Manual fallback"
                    : ""}
                  )
                </strong>
                <p>
                  {selected.evidenceRequirements ||
                    selected.description ||
                    "Lampirkan bukti aktivitas."}
                </p>
              </div>
              <div className="form-field">
                <label>
                  Activity details / evidence description <span className="required">*</span>
                </label>
                <textarea
                  className="field"
                  rows={4}
                  minLength={6}
                  value={details}
                  onChange={(e) => setDetails(e.target.value)}
                  placeholder="Jelaskan aktivitas, pencapaian, dan bukti yang dilampirkan (min. 6 karakter)..."
                />
              </div>
              <div className="form-field">
                <label>
                  Upload proof <span className="required">*</span>
                </label>
                {editingSubmission && retainedEvidence.length > 0 && (
                  <div className="wg-retained-evidence">
                    {retainedEvidence.map((ev, idx) => (
                      <span className="wg-retained-chip" key={`${ev.name}-${idx}`}>
                        <span>📎 {ev.name}</span>
                        <button
                          type="button"
                          aria-label={`Hapus ${ev.name}`}
                          onClick={() =>
                            setRetainedEvidence((prev) => prev.filter((_, i) => i !== idx))
                          }
                        >
                          ×
                        </button>
                      </span>
                    ))}
                  </div>
                )}
                <label className="wg-file-picker">
                  <input
                    type="file"
                    accept="image/*,.pdf"
                    multiple
                    onChange={(e) => setFiles(Array.from(e.target.files || []))}
                  />
                  <span className="wg-file-picker-btn">Choose Files</span>
                  <span className="wg-file-picker-text">
                    {files.length > 0
                      ? files.map((f) => f.name).join(", ")
                      : "No file chosen"}
                  </span>
                </label>
                <small className="muted">
                  Format gambar atau PDF · Maksimal 5 file, 10 MB per file, total 25 MB.
                </small>
              </div>
              <div className="wg-estimate-box">
                <span>Estimated Seeds after HR approval</span>
                <strong>
                  {fmtSeeds(
                    Number(quantity || 0) *
                      (editingSubmission?.rateSnapshot ?? selected.seedsRate)
                  )}{" "}
                  Seeds
                </strong>
              </div>
            </div>
            <div className="modal-foot">
              <button className="btn" onClick={closeSubmissionModal}>
                Cancel
              </button>
              <button
                className="btn primary"
                disabled={!canSubmitPeriod}
                onClick={openConfirmation}
              >
                {editingSubmission ? "Resubmit activity" : "Submit activity"}
              </button>
            </div>
          </div>
        </div>
      )}

      {confirmOpen && selected && (
        <div className="modal-bg">
          <div className="modal confirmation-modal" role="dialog" aria-modal="true">
            <div className="modal-head">
              <div>
                <p className="eyebrow">KONFIRMASI SUBMISSION</p>
                <h2>Confirm submission</h2>
                <p>Tanggal pengajuan ditetapkan otomatis oleh server saat Anda mengirim.</p>
              </div>
              <button className="close" onClick={() => setConfirmOpen(false)} aria-label="Tutup">
                ×
              </button>
            </div>
            <div className="modal-body">
              <dl className="wegrow-detail">
                <dt>Activity</dt>
                <dd>{selected.name}</dd>
                <dt>Submission date</dt>
                <dd>
                  {new Date().toLocaleDateString("id-ID", {
                    day: "numeric",
                    month: "long",
                    year: "numeric",
                  })}{" "}
                  (otomatis oleh server)
                </dd>
                <dt>Category</dt>
                <dd>{selected.category}</dd>
                <dt>Quantity</dt>
                <dd>
                  {quantity} {selected.unit}
                </dd>
                <dt>Estimated Seeds</dt>
                <dd>
                  {fmtSeeds(
                    Number(quantity || 0) *
                      (editingSubmission?.rateSnapshot ?? selected.seedsRate)
                  )}{" "}
                  Seeds
                </dd>
                <dt>Initial status</dt>
                <dd>Pending verification</dd>
              </dl>
              <p className="muted">Seeds akan masuk saldo &amp; leaderboard setelah HR menyetujui bukti.</p>
            </div>
            <div className="modal-foot">
              <button className="btn" disabled={submitting} onClick={() => setConfirmOpen(false)}>
                Kembali ke form
              </button>
              <button
                className="btn primary"
                disabled={submitting || !canSubmitPeriod}
                onClick={() => void confirmSubmit()}
              >
                {submitting ? "Mengirim…" : "Confirm submit"}
              </button>
            </div>
          </div>
        </div>
      )}

      {detail && (
        <div className="modal-bg">
          <div className="modal" role="dialog" aria-modal="true">
            <div className="modal-head">
              <div>
                <p className="eyebrow">MY ACTIVITY DETAIL</p>
                <h2>{detail.activity}</h2>
              </div>
              <button className="close" onClick={() => setDetail(null)} aria-label="Tutup">
                ×
              </button>
            </div>
            <div className="modal-body">
              <dl className="wegrow-detail">
                <dt>Tanggal</dt>
                <dd>{new Date(detail.submittedAt).toLocaleDateString("id-ID")}</dd>
                <dt>Jumlah</dt>
                <dd>
                  {fmtSeeds(detail.quantity)} {detail.unit || "activity"}
                </dd>
                <dt>Potensi Seeds</dt>
                <dd>{fmtSeeds(detail.potentialSeeds)}</dd>
                <dt>Description</dt>
                <dd>{detail.activityDetails || "—"}</dd>
                <dt>Bukti</dt>
                <dd>
                  {detail.evidence?.map((e) =>
                    e.url ? (
                      <a
                        className="evidence-item"
                        href={e.url}
                        target="_blank"
                        rel="noreferrer"
                        key={e.name}
                      >
                        📎 {e.name}
                      </a>
                    ) : (
                      <span className="evidence-item" key={e.name}>
                        📎 {e.name}
                      </span>
                    )
                  ) || "—"}
                </dd>
                <dt>Status</dt>
                <dd>
                  <WeGrowStatusBadge status={detail.status} />
                </dd>
                {detail.note && (
                  <>
                    <dt>{detail.status === "Need Revision" ? "Revision note" : "HR note"}</dt>
                    <dd className="revision-note">{detail.note}</dd>
                  </>
                )}
              </dl>
            </div>
            <div className="modal-foot">
              <button className="btn" onClick={() => setDetail(null)}>
                Tutup
              </button>
              {detail.status === "Need Revision" && (
                <button
                  className="btn primary"
                  disabled={!canSubmitPeriod}
                  onClick={() => openRevisionEdit(detail)}
                >
                  Revise &amp; resubmit
                </button>
              )}
            </div>
          </div>
        </div>
      )}

      {exportModalOpen && canExportSeeds && (
        <div className="modal-bg">
          <div className="modal" role="dialog" aria-modal="true" aria-labelledby="wg-hr-export-title">
            <div className="modal-head">
              <div>
                <h3 id="wg-hr-export-title">Export Seeds</h3>
                <p>Rekap program WeGrow (Approved Seeds only, tanpa nilai rupiah/payroll).</p>
              </div>
              <button
                type="button"
                className="close"
                onClick={() => setExportModalOpen(false)}
                aria-label="Tutup modal ekspor"
                disabled={exporting}
              >
                ×
              </button>
            </div>
            <div className="modal-body" style={{ display: "grid", gap: "12px" }}>
              <dl className="wegrow-detail">
                <dt>Periode</dt>
                <dd>{hrReport?.periodWindow.label || boardRangeLabel || period}</dd>
                <dt>Pencarian</dt>
                <dd>{rankSearch.trim() ? rankSearch.trim() : "Semua karyawan"}</dd>
              </dl>
              <label style={{ display: "grid", gap: "6px", fontSize: "13px", fontWeight: 600 }}>
                Filter Status Karyawan
                <select
                  className="field"
                  value={exportStatus}
                  onChange={(e) => setExportStatus(e.target.value)}
                  disabled={exporting}
                >
                  <option value="all">Semua Status (termasuk Inactive/Resigned historis)</option>
                  <option value="Active">Active</option>
                  <option value="Inactive">Inactive</option>
                  <option value="Resigned">Resigned</option>
                </select>
              </label>
              <p className="muted" style={{ margin: 0, fontSize: "13px" }}>
                File CSV hanya memuat data agregat karyawan dan Approved Seeds sesuai periode/filter.
                Bukti aktivitas privat serta komponen gaji/payroll tidak disertakan.
              </p>
              {exportError && (
                <div className="wg-error-state" role="alert" style={{ padding: "10px 12px" }}>
                  <p style={{ margin: 0, fontSize: "13px" }}>{exportError}</p>
                </div>
              )}
            </div>
            <div className="modal-foot">
              <button
                type="button"
                className="btn"
                onClick={() => setExportModalOpen(false)}
                disabled={exporting}
              >
                Batal
              </button>
              <button
                type="button"
                className="btn"
                onClick={() => void handleExport("csv")}
                disabled={exporting}
              >
                {exporting ? "Mengekspor..." : "Unduh CSV"}
              </button>
              <button
                type="button"
                className="btn primary"
                onClick={() => void handleExport("xlsx")}
                disabled={exporting}
              >
                {exporting ? "Mengekspor..." : "Unduh Excel"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function StepIcon({ kind }: { kind: string }) {
  const paths = {
    plant: (
      <>
        <path d="M12 20V11" />
        <path d="M12 14C8 14 6 12 5 8c4 0 7 1 7 6Z" />
        <path d="M12 12c1-4 4-6 8-6-1 4-3 6-8 6Z" />
      </>
    ),
    cultivate: (
      <>
        <path d="M12 21V8" />
        <path d="M12 8 8 4M12 8l4-4" />
        <path d="M5 18h14" />
        <path d="M7 18 5 12h4l-2 6ZM17 18l-2-6h4l-2 6Z" />
      </>
    ),
    grow: (
      <>
        <path d="M12 21V9" />
        <path d="M12 15c-4 0-6-2-7-6 4 0 7 1 7 6ZM12 11c0-4 3-7 7-7-1 4-3 6-7 7Z" />
        <path d="M8 21h8" />
      </>
    ),
    bloom: (
      <>
        <path d="M12 21V13" />
        <path d="M12 13c-3-2-3-5 0-7 3 2 3 5 0 7Z" />
        <path d="M12 13c-3 1-6-1-6-4 3-1 6 1 6 4ZM12 13c3 1 6-1 6-4-3-1-6 1-6 4Z" />
        <path d="M8 21h8" />
      </>
    ),
  };
  return (
    <svg
      className="step-svg"
      width="22"
      height="22"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {paths[kind as keyof typeof paths]}
    </svg>
  );
}
