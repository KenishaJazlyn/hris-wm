"use client";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { api, type User } from "@/lib/api";
import { PageHeading } from "@/components/workspace";
import { WeGrowStatusBadge } from "@/components/wegrow-status-badge";

type Evidence = {
  name: string;
  size: number;
  type?: string;
  url?: string;
  objectKey?: string;
};

type Row = {
  id: string;
  ownerName: string;
  activity: string;
  unit: string;
  quantity: number;
  potentialSeeds: number;
  status: string;
  submittedAt: string;
  activityDetails?: string;
  note?: string;
  evidence?: Evidence[];
};

type ReviewSummary = {
  pending: number;
  approved: number;
  rejected: number;
  needRevision: number;
  approvedSeedsAllTime: number;
  activityCount: number;
};

type Activity = {
  id: string;
  name: string;
  category: string;
  unit: string;
  description: string;
  evidenceRequirements: string;
  mode: string;
  manualFallback?: boolean;
  active: boolean;
  seedsRate: number;
};

type PeriodScheduleEntry = {
  id: string;
  startMonth: string;
  startDate?: string;
  durationMonths: number;
  effectiveDate: string;
  status: "active" | "scheduled" | "not_started" | "past" | string;
};

type PeriodInfo = {
  key: string;
  startDate: string;
  endDate: string;
  durationMonths: number;
  effectiveMonth: string;
  effectiveDate: string;
  nextStartDate: string;
  programStart: string;
  started: boolean;
  cutoffDay: number;
  cutoffTime: string;
  timezone: string;
  status: string;
  canSubmit: boolean;
  message: string;
  pendingChange?: PeriodScheduleEntry | null;
  schedule?: PeriodScheduleEntry[];
};

const DURATION_OPTIONS = [1, 2, 3, 4, 6, 12, 24];
const MONTHS_SHORT = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];
const MONTHS_LONG = [
  "Januari",
  "Februari",
  "Maret",
  "April",
  "Mei",
  "Juni",
  "Juli",
  "Agustus",
  "September",
  "Oktober",
  "November",
  "Desember",
];

function fmtSeeds(n?: number) {
  return Number(n || 0).toLocaleString("id-ID", { maximumFractionDigits: 2 });
}

function fmtShortDate(iso?: string) {
  if (!iso) return "—";
  const [y, m, d] = iso.split("-").map(Number);
  if (!y || !m || !d) return iso;
  return `${d} ${MONTHS_SHORT[m - 1] ?? m} ${y}`;
}

function fmtLongDate(iso?: string) {
  if (!iso) return "—";
  const [y, m, d] = iso.split("-").map(Number);
  if (!y || !m || !d) return iso;
  return `${d} ${MONTHS_LONG[m - 1] ?? m} ${y}`;
}

function isValidYmd(iso?: string) {
  if (!iso || !/^\d{4}-\d{2}-\d{2}$/.test(iso)) return false;
  const [y, m, d] = iso.split("-").map(Number);
  const dt = new Date(Date.UTC(y, m - 1, d));
  return dt.getUTCFullYear() === y && dt.getUTCMonth() === m - 1 && dt.getUTCDate() === d;
}

function computePreviewRange(period: PeriodInfo, startDate: string, months: number) {
  const baseIso = startDate || (period.started ? period.nextStartDate : period.effectiveDate);
  if (!isValidYmd(baseIso) || !months) return null;
  const [y, m, d] = baseIso.split("-").map(Number);
  const tm = m - 1 + months;
  const ty = y + Math.floor(tm / 12);
  const tmo = ((tm % 12) + 12) % 12;
  const maxD = new Date(Date.UTC(ty, tmo + 1, 0)).getUTCDate();
  const endDate = new Date(Date.UTC(ty, tmo, Math.min(d, maxD)));
  endDate.setUTCDate(endDate.getUTCDate() - 1);
  const endIso = endDate.toISOString().slice(0, 10);
  const overlaps = period.started && baseIso < period.nextStartDate;
  return { startIso: baseIso, endIso, overlaps };
}

function scheduleStatusLabel(status: string) {
  if (status === "scheduled") return "Terjadwal";
  if (status === "active") return "Aktif";
  if (status === "not_started") return "Belum dimulai";
  return "Riwayat";
}

export default function WeGrowReview() {
  const [user, setUser] = useState<User | null>(null);
  const [tab, setTab] = useState<"verification" | "rules">("verification");
  const [statusFilter, setStatusFilter] = useState("all");
  const [rows, setRows] = useState<Row[]>([]);
  const [summary, setSummary] = useState<ReviewSummary | null>(null);
  const [detail, setDetail] = useState<Row | null>(null);
  const [reviewToast, setReviewToast] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [page, setPage] = useState(1);

  const perms = new Set(user?.permissions ?? []);
  const canVerifyQueue = perms.has("wegrow.read_verification_queue") || perms.has("wegrow.verify");
  const canDecide = perms.has("wegrow.verify");
  const canConfigure = perms.has("wegrow.configure");

  const totalPages = Math.max(1, Math.ceil(rows.length / 10));

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const me = await api<User>("auth/session");
      setUser(me);
      const pset = new Set(me.permissions ?? []);
      const allowQueue = pset.has("wegrow.read_verification_queue") || pset.has("wegrow.verify");
      const allowCfg = pset.has("wegrow.configure");
      if (!allowQueue && allowCfg) {
        setTab("rules");
      }
      if (allowQueue) {
        const qs =
          statusFilter === "all"
            ? "wegrow/submissions?scope=review"
            : `wegrow/submissions?scope=review&status=${encodeURIComponent(statusFilter)}`;
        const x = await api<{ items: Row[]; summary?: ReviewSummary }>(qs);
        setRows(x.items);
        setSummary(x.summary ?? null);
        setPage(1);
        if (typeof window !== "undefined") {
          const subId = new URLSearchParams(window.location.search).get("submission");
          if (subId) {
            const found = x.items.find((item) => item.id === subId);
            if (found) setDetail(found);
          }
        }
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "Data verifikasi WeGrow belum dapat dimuat.");
    } finally {
      setLoading(false);
    }
  }, [statusFilter]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (!reviewToast) return;
    const t = setTimeout(() => setReviewToast(""), 4500);
    return () => clearTimeout(t);
  }, [reviewToast]);

  const decide = async (id: string, path: string, note?: string) => {
    await api(`wegrow/submissions/${id}/${path}`, "POST", note ? { note } : {});
    setDetail(null);
    setReviewToast(path === "approve" ? "Seeds credited to grower." : "Review decision saved.");
    await load();
  };

  const effectiveTab = tab === "rules" && canConfigure ? "rules" : "verification";

  return (
    <div className="wg-workspace">
      {reviewToast && (
        <div className="wegrow-toast wegrow-toast-success" role="status">
          <span className="wegrow-toast-icon">✓</span>
          <span className="wegrow-toast-message">{reviewToast}</span>
          <button type="button" onClick={() => setReviewToast("")} aria-label="Tutup pesan">
            ×
          </button>
        </div>
      )}
      <section className="panel wg-mobile-desktop-only">
        <h2>Tampilan Desktop Diperlukan</h2>
        <p className="muted">
          Halaman HR Verification &amp; WeGrow Rules tersedia pada tampilan desktop. Gunakan menu My
          WeGrow untuk melihat saldo dan mengirim aktivitas dari perangkat mobile.
        </p>
        <Link href="/wegrow" className="btn primary">
          ← Kembali ke My WeGrow
        </Link>
      </section>

      <div className="wg-hr-desktop-only">
      <div className="wg-workspace-tabs" role="tablist" aria-label="WeGrow workspace">
        <Link href="/wegrow" role="tab" aria-selected="false">
          My WeGrow
        </Link>
        <Link href="/wegrow/review" role="tab" aria-selected="true" className="active">
          HR Verification &amp; Rules
        </Link>
      </div>

      <PageHeading
        eyebrow="HR MANAGEMENT"
        title="WeGrow Verification"
        description={
          effectiveTab === "rules"
            ? "Kelola durasi periode aktif, cutoff otomatis, dan aturan katalog aktivitas Seeds."
            : "Validasi bukti aktivitas karyawan dan kelola keputusan Seeds."
        }
      />

      {error && (
        <div className="panel wg-error-state" role="alert">
          <div>
            <strong>Gagal memuat halaman verifikasi</strong>
            <p className="muted">{error}</p>
          </div>
          <button className="btn primary" type="button" onClick={() => void load()}>
            Coba lagi
          </button>
        </div>
      )}

      {!loading && user && !canVerifyQueue && !canConfigure ? (
        <div className="panel">
          <p className="muted">Anda tidak memiliki akses untuk halaman WeGrow Management.</p>
        </div>
      ) : (
        <>
          <div className="wg-tabs">
            {canVerifyQueue && (
              <button
                type="button"
                className={effectiveTab === "verification" ? "active" : ""}
                onClick={() => setTab("verification")}
              >
                Verifikasi
              </button>
            )}
            {canConfigure && (
              <button
                type="button"
                className={effectiveTab === "rules" ? "active" : ""}
                onClick={() => setTab("rules")}
              >
                Aturan WeGrow
              </button>
            )}
          </div>

          {effectiveTab === "rules" && canConfigure ? (
            <RulesTab />
          ) : (
            <>
              <div className="stats wg-stats-4">
                <div className="stat">
                  <small>Pending</small>
                  <strong className="num">{summary?.pending ?? 0}</strong>
                  <span className="foot">Perlu verifikasi HR</span>
                </div>
                <div className="stat">
                  <small>Approved</small>
                  <strong className="num">{summary?.approved ?? 0}</strong>
                  <span className="foot">Bukti disetujui</span>
                </div>
                <div className="stat">
                  <small>Approved Seeds</small>
                  <strong className="num">{fmtSeeds(summary?.approvedSeedsAllTime)}</strong>
                  <span className="foot">Akumulasi all-time</span>
                </div>
                <div className="stat">
                  <small>Activity Catalog</small>
                  <strong className="num">{summary?.activityCount ?? 0}</strong>
                  <span className="foot">Aktivitas aktif</span>
                </div>
              </div>

              <section className="panel">
                <div className="home-section-heading">
                  <div>
                    <h2>Submission Inbox</h2>
                    <p className="muted">
                      Menampilkan seluruh submission karyawan. Keputusan hanya tersedia untuk status
                      Pending atau Need Revision.
                    </p>
                  </div>
                  <select
                    className="field"
                    aria-label="Filter status submission"
                    value={statusFilter}
                    onChange={(e) => setStatusFilter(e.target.value)}
                  >
                    <option value="all">Semua status</option>
                    <option value="Pending verification">Pending verification</option>
                    <option value="Approved · Points credited">Approved · Points credited</option>
                    <option value="Need Revision">Need Revision</option>
                    <option value="Rejected">Rejected</option>
                  </select>
                </div>

                {loading ? (
                  <div className="admin-loading-state">
                    <span>Memuat submission inbox…</span>
                    <div className="admin-skeleton" />
                    <div className="admin-skeleton" />
                  </div>
                ) : (
                  <div className="table-scroll">
                    <table className="wg-responsive-table">
                      <thead>
                        <tr>
                          <th>ID</th>
                          <th>Karyawan</th>
                          <th>Aktivitas</th>
                          <th>Potensi Seeds</th>
                          <th>Status</th>
                          <th>Tanggal</th>
                          <th>Action</th>
                        </tr>
                      </thead>
                      <tbody>
                        {rows.slice((page - 1) * 10, page * 10).map((r) => (
                          <tr
                            key={r.id}
                            className="clickable-row"
                            tabIndex={0}
                            onClick={() => setDetail(r)}
                            onKeyDown={(e) => {
                              if (e.key === "Enter" || e.key === " ") {
                                e.preventDefault();
                                setDetail(r);
                              }
                            }}
                          >
                            <td data-label="ID">{r.id.slice(0, 10)}</td>
                            <td data-label="Karyawan">{r.ownerName}</td>
                            <td data-label="Aktivitas">{r.activity}</td>
                            <td data-label="Potensi Seeds">{fmtSeeds(r.potentialSeeds)}</td>
                            <td data-label="Status">
                              <WeGrowStatusBadge status={r.status} />
                            </td>
                            <td data-label="Tanggal">
                              {new Date(r.submittedAt).toLocaleDateString("id-ID")}
                            </td>
                            <td data-label="Action">
                              <button
                                className="btn sm"
                                onClick={(e) => {
                                  e.stopPropagation();
                                  setDetail(r);
                                }}
                              >
                                {r.status === "Pending verification" || r.status === "Need Revision"
                                  ? "Review"
                                  : "Detail"}
                              </button>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                    {!rows.length && (
                      <p className="muted">Belum ada submission yang sesuai filter.</p>
                    )}
                  </div>
                )}

                {rows.length > 0 && (
                  <div className="admin-pagination">
                    <button
                      className="btn"
                      disabled={page <= 1}
                      onClick={() => setPage(page - 1)}
                    >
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
            </>
          )}
        </>
      )}

      {detail && (
        <Detail
          detail={detail}
          canDecide={canDecide}
          close={() => setDetail(null)}
          decide={decide}
        />
      )}
      </div>
    </div>
  );
}

function Detail({
  detail,
  canDecide,
  close,
  decide,
}: {
  detail: Row;
  canDecide: boolean;
  close: () => void;
  decide: (id: string, path: string, note?: string) => Promise<void>;
}) {
  const [confirmAction, setConfirmAction] = useState<
    "approve" | "reject" | "request-revision" | null
  >(null);
  const [note, setNote] = useState("");
  const [noteError, setNoteError] = useState("");
  const [busy, setBusy] = useState(false);

  const actionable =
    canDecide && (detail.status === "Pending verification" || detail.status === "Need Revision");

  const startDecision = (next: "approve" | "reject" | "request-revision") => {
    setNoteError("");
    if (next !== "approve" && !note.trim()) {
      setNoteError("Isi alasan terlebih dahulu sebelum menolak atau meminta revisi.");
      return;
    }
    setConfirmAction(next);
  };

  const targetStatus =
    confirmAction === "approve"
      ? "Approved · Points credited"
      : confirmAction === "reject"
      ? "Rejected"
      : "Need Revision";

  const submitDecision = async () => {
    if (!confirmAction || busy) return;
    if (confirmAction !== "approve" && !note.trim()) return;
    setBusy(true);
    try {
      await decide(detail.id, confirmAction, note.trim() || undefined);
    } catch (e) {
      setConfirmAction(null);
      setNoteError(e instanceof Error ? e.message : "Keputusan gagal disimpan.");
    } finally {
      setBusy(false);
    }
  };

  if (confirmAction) {
    return (
      <div className="modal-bg">
        <div className="modal confirmation-modal" role="dialog" aria-modal="true">
          <div className="modal-head">
            <div>
              <h2>Confirm HR decision</h2>
              <p>This action will update the submission and leaderboard if approved.</p>
            </div>
            <button
              className="close"
              disabled={busy}
              onClick={() => setConfirmAction(null)}
              aria-label="Tutup"
            >
              ×
            </button>
          </div>
          <div className="modal-body">
            <p className="wg-confirm-text">
              Ubah status <strong>{detail.id.slice(0, 12)}</strong> ({detail.ownerName} ·{" "}
              {detail.activity}) menjadi <strong>{targetStatus}</strong>?
            </p>
            <div className="wg-confirm-summary">
              {confirmAction === "approve" ? (
                <p>
                  Credit <strong>+{fmtSeeds(detail.potentialSeeds)} Seeds</strong> to{" "}
                  <strong>{detail.ownerName}</strong>.
                </p>
              ) : (
                <p>
                  <strong>HR note:</strong> {note.trim()}
                </p>
              )}
            </div>
          </div>
          <div className="modal-foot">
            <button className="btn" disabled={busy} onClick={() => setConfirmAction(null)}>
              Back
            </button>
            <button
              className={confirmAction === "reject" ? "btn danger" : "btn primary"}
              disabled={busy}
              onClick={() => void submitDecision()}
            >
              {busy ? "Saving…" : "Confirm"}
            </button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="modal-bg">
      <div className="modal wg-review-modal" role="dialog" aria-modal="true">
        <div className="modal-head">
          <div>
            <h2>WeGrow · {detail.id.slice(0, 12)}</h2>
            <p>Activity details</p>
          </div>
          <button className="close" onClick={close} aria-label="Tutup">
            ×
          </button>
        </div>
        <div className="modal-body">
          <div className="wg-review-splits">
            <div className="split">
              <span>Grower</span>
              <strong>{detail.ownerName}</strong>
            </div>
            <div className="split">
              <span>Activity</span>
              <strong>{detail.activity}</strong>
            </div>
            <div className="split">
              <span>Submission date</span>
              <strong>{new Date(detail.submittedAt).toLocaleDateString("id-ID")}</strong>
            </div>
            <div className="split">
              <span>Quantity</span>
              <strong>
                {fmtSeeds(detail.quantity)} {detail.unit}
              </strong>
            </div>
            <div className="split">
              <span>Potential Seeds</span>
              <strong>{fmtSeeds(detail.potentialSeeds)} Seeds</strong>
            </div>
            <div className="split">
              <span>Evidence file</span>
              <span className="wg-evidence-links">
                {detail.evidence?.length
                  ? detail.evidence.map((e) =>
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
                    )
                  : "—"}
              </span>
            </div>
          </div>

          <div className="wg-review-description">
            <small className="muted">Description</small>
            <p>{detail.activityDetails || "—"}</p>
          </div>

          <div className="wg-review-status-row">
            <WeGrowStatusBadge status={detail.status} />
            {detail.note && (
              <p className="wg-existing-hr-note">
                <strong>HR note:</strong> {detail.note}
              </p>
            )}
          </div>

          {actionable && (
            <div className="form-field wg-review-note-field">
              <label htmlFor="wg-hr-review-note">HR Review note</label>
              <textarea
                id="wg-hr-review-note"
                className="field"
                rows={3}
                placeholder="Alasan jika ditolak atau perlu revisi"
                value={note}
                onChange={(e) => {
                  setNote(e.target.value);
                  if (noteError) setNoteError("");
                }}
              />
              {noteError && (
                <small className="wg-review-error" role="alert">
                  {noteError}
                </small>
              )}
            </div>
          )}
        </div>
        <div className="modal-foot wg-review-foot">
          {actionable ? (
            <>
              <button
                type="button"
                className="btn"
                onClick={() => startDecision("request-revision")}
              >
                Request revision
              </button>
              <button
                type="button"
                className="btn danger"
                onClick={() => startDecision("reject")}
              >
                Reject
              </button>
              <button
                type="button"
                className="btn primary"
                onClick={() => startDecision("approve")}
              >
                Approve Seeds
              </button>
            </>
          ) : (
            <button type="button" className="btn" onClick={close}>
              Close
            </button>
          )}
        </div>
      </div>
    </div>
  );
}

function PeriodRulesPanel() {
  const [period, setPeriod] = useState<PeriodInfo | null>(null);
  const [startDate, setStartDate] = useState<string>("");
  const [months, setMonths] = useState<number>(3);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState("");

  const loadPeriod = useCallback(async () => {
    try {
      const p = await api<PeriodInfo>("wegrow/period");
      setPeriod(p);
      setStartDate(p.pendingChange?.effectiveDate ?? (p.started ? p.nextStartDate : p.effectiveDate));
      setMonths(p.pendingChange?.durationMonths ?? p.durationMonths);
    } catch (e) {
      setMessage(e instanceof Error ? e.message : "Konfigurasi periode belum dapat dimuat.");
    }
  }, []);

  useEffect(() => {
    void loadPeriod();
  }, [loadPeriod]);

  const currentTargetStart =
    period?.pendingChange?.effectiveDate ??
    (period?.started ? period.nextStartDate : period?.effectiveDate) ??
    "";
  const currentTargetDuration = period?.pendingChange?.durationMonths ?? period?.durationMonths ?? 3;
  const preview = period ? computePreviewRange(period, startDate, months) : null;

  const requestSave = () => {
    setMessage("");
    if (!period) return;
    if (!isValidYmd(startDate)) {
      setMessage("Pilih tanggal mulai yang valid.");
      return;
    }
    if (period.started && startDate < period.nextStartDate) {
      setMessage(
        `Tanggal mulai tidak boleh overlap dengan periode aktif (minimal ${fmtShortDate(period.nextStartDate)}).`
      );
      return;
    }
    if (
      period.pendingChange &&
      startDate === currentTargetStart &&
      months === currentTargetDuration
    ) {
      setMessage("Tidak ada perubahan konfigurasi periode.");
      return;
    }
    setConfirmOpen(true);
  };

  const applySave = async () => {
    if (!period || saving) return;
    setSaving(true);
    try {
      const updated = await api<PeriodInfo>("wegrow/period", "PUT", {
        startDate,
        durationMonths: months,
      });
      setPeriod(updated);
      setStartDate(
        updated.pendingChange?.effectiveDate ??
          (updated.started ? updated.nextStartDate : updated.effectiveDate)
      );
      setMonths(updated.pendingChange?.durationMonths ?? updated.durationMonths);
      setConfirmOpen(false);
      setMessage(
        updated.started
          ? "Perubahan periode berhasil dijadwalkan untuk periode berikutnya."
          : "Pengaturan periode awal berhasil disimpan."
      );
    } catch (e) {
      setConfirmOpen(false);
      setMessage(e instanceof Error ? e.message : "Konfigurasi periode gagal disimpan.");
    } finally {
      setSaving(false);
    }
  };

  if (!period) {
    return (
      <section className="panel wg-period-config-panel">
        <div className="admin-loading-state">
          <span>Memuat konfigurasi periode WeGrow…</span>
          <div className="admin-skeleton" />
        </div>
      </section>
    );
  }

  return (
    <>
      <section className="panel wg-period-config-panel">
        <div className="wg-period-config-head">
          <div>
            <h2>Periode &amp; Cutoff WeGrow</h2>
            <p className="muted">
              Durasi WeGrow berlaku per periode. Cutoff ditentukan otomatis pada akhir bulan
              penutup periode pukul 23:59:59 WIB.
            </p>
          </div>
          <span className="wg-auto-date-tag">Konfigurasi tersimpan</span>
        </div>

        <div className="wg71-current-note">
          <div>
            <small>Durasi konfigurasi aktif</small>
            <strong>{period.durationMonths} bulan</strong>
          </div>
          <div>
            <small>Konfigurasi berlaku sejak</small>
            <strong>{fmtShortDate(period.effectiveDate)}</strong>
          </div>
        </div>

        <div className="wg64-period-summary">
          <div>
            <small>Periode saat ini</small>
            <b>
              {fmtShortDate(period.startDate)} – {fmtShortDate(period.endDate)}
            </b>
          </div>
          <div>
            <small>Cutoff otomatis · {period.cutoffTime} WIB</small>
            <b>{fmtShortDate(period.endDate)}</b>
          </div>
          <div>
            <small>Periode berikutnya dimulai</small>
            <b>{fmtShortDate(period.nextStartDate)}</b>
          </div>
        </div>

        {period.pendingChange && (
          <div className="wg71-pending">
            <div>
              <b>Perubahan sudah dijadwalkan</b>
              <span>
                Durasi {period.pendingChange.durationMonths} bulan akan berlaku mulai{" "}
                <strong>{fmtShortDate(period.pendingChange.effectiveDate)}</strong>, setelah
                periode aktif berakhir pada {fmtShortDate(period.endDate)}.
              </span>
            </div>
            <span className="wg71-schedule-badge scheduled">Terjadwal</span>
          </div>
        )}

        <div className="wg71-config-section">
          <div>
            <h3>
              {period.pendingChange
                ? "Ubah konfigurasi terjadwal"
                : "Atur durasi periode berikutnya"}
            </h3>
            <p className="muted">
              {period.started
                ? "Perubahan hanya berlaku setelah periode yang sedang berjalan berakhir. Periode historis tidak berubah."
                : "Perubahan akan berlaku saat program mulai. Periode historis tidak berubah."}
            </p>
          </div>
          <div className="wg71-period-form">
            <label>
              Tanggal mulai
              <input
                type="date"
                className="field"
                value={startDate}
                min={period.started ? period.nextStartDate : undefined}
                onChange={(e) => setStartDate(e.target.value)}
              />
            </label>
            <label>
              Durasi periode (bulan)
              <select
                className="field"
                value={months}
                onChange={(e) => setMonths(Number(e.target.value))}
              >
                {DURATION_OPTIONS.map((n) => (
                  <option key={n} value={n}>
                    {n} bulan
                  </option>
                ))}
              </select>
            </label>
            <button type="button" className="btn primary" onClick={requestSave}>
              {period.pendingChange ? "Perbarui Jadwal" : "Simpan Konfigurasi"}
            </button>
          </div>
        </div>

        {preview && (
          <div className="wg70-period-preview" aria-live="polite">
            {preview.overlaps ? (
              <b style={{ color: "#b42318" }}>
                Tanggal mulai overlap dengan periode aktif. Pilih minimal{" "}
                {fmtLongDate(period.nextStartDate)}.
              </b>
            ) : (
              <>
                <b>
                  Jika disimpan, konfigurasi {months} bulan berlaku mulai{" "}
                  {fmtLongDate(preview.startIso)}.
                </b>
                <div>
                  Periode pertama dengan aturan ini: {fmtLongDate(preview.startIso)} –{" "}
                  {fmtLongDate(preview.endIso)}. Cutoff otomatis{" "}
                  <strong>{fmtLongDate(preview.endIso)} pukul 23:59:59 WIB</strong>.
                </div>
              </>
            )}
          </div>
        )}

        {message && <p className="muted wg-inline-msg">{message}</p>}

        {period.schedule && period.schedule.length > 0 && (
          <div className="wg71-schedule-section">
            <h3>Riwayat &amp; jadwal konfigurasi</h3>
            <p className="muted">
              Tanggal berlaku setiap konfigurasi yang sudah disimpan. Konfigurasi baru tidak
              mengubah periode yang telah berjalan atau selesai.
            </p>
            <div className="table-scroll">
              <table>
                <thead>
                  <tr>
                    <th>Berlaku mulai</th>
                    <th>Durasi</th>
                    <th>Status</th>
                  </tr>
                </thead>
                <tbody>
                  {period.schedule.map((entry) => (
                    <tr key={entry.id}>
                      <td>
                        <strong>{fmtShortDate(entry.effectiveDate)}</strong>
                      </td>
                      <td>{entry.durationMonths} bulan</td>
                      <td>
                        <span className={`wg71-schedule-badge ${entry.status}`}>
                          {scheduleStatusLabel(entry.status)}
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}

        <p className="notice wg-period-footnote">
          <strong>Cutoff otomatis:</strong> hari terakhir bulan penutup periode, pukul 23:59:59
          WIB. Setelah periode berakhir, Active Seeds dihitung untuk periode baru; Total Seeds dan
          riwayat Approved tetap utuh.
        </p>
      </section>

      {confirmOpen && preview && (
        <div className="modal-bg">
          <div className="modal confirmation-modal" role="dialog" aria-modal="true">
            <div className="modal-head">
              <div>
                <p className="eyebrow">KONFIRMASI PERIODE</p>
                <h2>Konfirmasi perubahan WeGrow</h2>
                <p>
                  {period.started
                    ? "Berlaku setelah periode aktif berakhir"
                    : "Mengatur durasi periode awal"}
                </p>
              </div>
              <button
                className="close"
                onClick={() => setConfirmOpen(false)}
                aria-label="Tutup"
              >
                ×
              </button>
            </div>
            <div className="modal-body">
              <p>
                Durasi <strong>{months} bulan</strong> akan berlaku mulai{" "}
                <strong>{fmtLongDate(preview.startIso)}</strong>.
              </p>
              <p>
                Periode aktif tetap berakhir pada <strong>{fmtShortDate(period.endDate)}</strong>{" "}
                pukul 23:59:59 WIB. Cutoff periode berikutnya dihitung otomatis dari durasi baru.
              </p>
              <p className="muted">
                Perubahan ini tidak mengubah periode berjalan maupun histori Seeds.
                {period.pendingChange
                  ? " Jadwal perubahan yang belum berlaku akan diganti."
                  : ""}
              </p>
            </div>
            <div className="modal-foot">
              <button className="btn" disabled={saving} onClick={() => setConfirmOpen(false)}>
                Batal
              </button>
              <button className="btn primary" disabled={saving} onClick={() => void applySave()}>
                {saving
                  ? "Menyimpan…"
                  : period.pendingChange
                  ? "Perbarui Jadwal"
                  : "Simpan Konfigurasi"}
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}

function RulesTab() {
  const [items, setItems] = useState<Activity[]>([]);
  const [rateDrafts, setRateDrafts] = useState<Record<string, string>>({});
  const [inlineConfirmOpen, setInlineConfirmOpen] = useState(false);
  const [savingInline, setSavingInline] = useState(false);
  const [toastMsg, setToastMsg] = useState("");
  const [error, setError] = useState("");
  const [open, setOpen] = useState(false);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [editing, setEditing] = useState<Activity | null>(null);
  const [pendingPayload, setPendingPayload] = useState<Record<string, unknown> | null>(null);
  const [name, setName] = useState("");
  const [category, setCategory] = useState("Do More");
  const [unit, setUnit] = useState("activity");
  const [rate, setRate] = useState("0");
  const [mode, setMode] = useState("Manual");
  const [manualFallback, setManualFallback] = useState(false);
  const [active, setActive] = useState(true);
  const [description, setDescription] = useState("");
  const [evidenceRequirements, setEvidenceRequirements] = useState("");

  const load = useCallback(() => {
    api<Activity[]>("wegrow/activities")
      .then((list) => {
        setItems(list);
        const drafts: Record<string, string> = {};
        for (const a of list) drafts[a.id] = String(a.seedsRate);
        setRateDrafts(drafts);
      })
      .catch(() => {});
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  useEffect(() => {
    if (!error) return;
    const timer = setTimeout(() => setError(""), 4500);
    return () => clearTimeout(timer);
  }, [error]);

  useEffect(() => {
    if (!toastMsg) return;
    const timer = setTimeout(() => setToastMsg(""), 4500);
    return () => clearTimeout(timer);
  }, [toastMsg]);

  const isValidRateValue = (raw: string) => {
    const trimmed = raw.trim();
    if (!trimmed) return false;
    const parsed = Number(trimmed);
    if (!Number.isFinite(parsed) || parsed < 0 || parsed > 100000) return false;
    return Math.abs(parsed * 2 - Math.round(parsed * 2)) < 1e-9;
  };

  const changedRates = items.flatMap((a) => {
    const raw = rateDrafts[a.id];
    if (raw === undefined) return [];
    const parsed = Number(raw);
    if (!raw.trim() || !Number.isFinite(parsed) || parsed === Number(a.seedsRate)) return [];
    return [{ id: a.id, name: a.name, oldRate: Number(a.seedsRate), newRate: parsed }];
  });

  const hasInvalidInlineRate = items.some((a) => {
    const raw = rateDrafts[a.id];
    if (raw === undefined) return false;
    return !isValidRateValue(raw);
  });

  const openInlineConfirm = () => {
    if (hasInvalidInlineRate) {
      setToastMsg("Nilai Seeds rate harus antara 0–100.000 dengan kelipatan 0,5.");
      return;
    }
    if (!changedRates.length) {
      setToastMsg("Tidak ada perubahan nilai Seeds.");
      return;
    }
    setInlineConfirmOpen(true);
  };

  const applyInlineRates = async () => {
    if (!changedRates.length || savingInline) return;
    setSavingInline(true);
    try {
      for (const ch of changedRates) {
        await api(`wegrow/activities/${ch.id}`, "PATCH", { seedsRate: ch.newRate });
      }
      setInlineConfirmOpen(false);
      setToastMsg(`Berhasil menyimpan ${changedRates.length} perubahan aturan Seeds.`);
      load();
    } catch (e) {
      setInlineConfirmOpen(false);
      setToastMsg(e instanceof Error ? e.message : "Gagal menyimpan aturan Seeds.");
    } finally {
      setSavingInline(false);
    }
  };

  const resetInlineDrafts = () => {
    const drafts: Record<string, string> = {};
    for (const a of items) drafts[a.id] = String(a.seedsRate);
    setRateDrafts(drafts);
  };

  const reset = () => {
    setOpen(false);
    setConfirmOpen(false);
    setEditing(null);
    setPendingPayload(null);
    setName("");
    setCategory("Do More");
    setUnit("activity");
    setRate("0");
    setMode("Manual");
    setManualFallback(false);
    setActive(true);
    setDescription("");
    setEvidenceRequirements("");
  };

  const startEdit = (a: Activity) => {
    setEditing(a);
    setName(a.name);
    setCategory(a.category);
    setUnit(a.unit);
    setRate(String(a.seedsRate));
    setMode(a.mode);
    setManualFallback(Boolean(a.manualFallback));
    setActive(a.active !== false);
    setDescription(a.description || "");
    setEvidenceRequirements(a.evidenceRequirements || a.description || "");
    setOpen(true);
  };

  const save = async () => {
    setError("");
    const trimmedName = name.trim();
    const trimmedUnit = unit.trim();
    const trimmedDesc = description.trim();
    const reqText = evidenceRequirements.trim() || trimmedDesc;

    if (!trimmedName || trimmedName.length > 90) {
      return setError("Activity Name wajib diisi (maksimal 90 karakter).");
    }
    if (!trimmedUnit || trimmedUnit.length > 55) {
      return setError("Unit wajib diisi (maksimal 55 karakter).");
    }
    if (!isValidRateValue(rate)) {
      return setError("Seeds per Unit harus angka 0–100.000 dengan kelipatan 0,5.");
    }
    if (!trimmedDesc || trimmedDesc.length > 400) {
      return setError("Description wajib diisi (maksimal 400 karakter).");
    }
    if (reqText.length > 400) {
      return setError("Syarat bukti maksimal 400 karakter.");
    }
    if (!["Do More", "Be More", "Get More"].includes(category)) {
      return setError("Kategori harus Do More, Be More, atau Get More.");
    }
    if (!["Manual", "Automatic"].includes(mode)) {
      return setError("Mode verifikasi tidak valid.");
    }
    if (!editing && items.some((a) => a.name.trim().toLowerCase() === trimmedName.toLowerCase())) {
      return setError("Nama aktivitas sudah digunakan (tidak membedakan huruf besar/kecil).");
    }

    const numericRate = Number(rate);

    if (editing) {
      const patchPayload: Record<string, unknown> = {
        category,
        unit: trimmedUnit,
        mode,
        manualFallback: mode === "Automatic" ? manualFallback : false,
        active,
        description: trimmedDesc,
        evidenceRequirements: reqText,
      };
      if (numericRate !== Number(editing.seedsRate)) {
        patchPayload.seedsRate = numericRate;
        setPendingPayload(patchPayload);
        setOpen(false);
        setConfirmOpen(true);
        return;
      }
      await api(`wegrow/activities/${editing.id}`, "PATCH", patchPayload);
      setToastMsg("Aktivitas berhasil diperbarui.");
      reset();
      load();
      return;
    }

    setPendingPayload({
      name: trimmedName,
      category,
      unit: trimmedUnit,
      seedsRate: numericRate,
      mode,
      manualFallback: mode === "Automatic" ? manualFallback : false,
      description: trimmedDesc,
      evidenceRequirements: reqText,
    });
    setOpen(false);
    setConfirmOpen(true);
  };

  const confirmSave = async () => {
    if (!pendingPayload) return;
    try {
      if (editing) {
        await api(`wegrow/activities/${editing.id}`, "PATCH", pendingPayload);
        setToastMsg("Perubahan aktivitas dan Seeds rate berhasil disimpan.");
      } else {
        await api("wegrow/activities", "POST", pendingPayload);
        setToastMsg("Aktivitas baru berhasil ditambahkan.");
      }
      reset();
      load();
    } catch (e) {
      setConfirmOpen(false);
      setOpen(true);
      setError(e instanceof Error ? e.message : "Gagal menyimpan activity.");
    }
  };

  return (
    <>
      {toastMsg && (
        <div
          className={
            "wegrow-toast " + (toastMsg.includes("Berhasil") || toastMsg.includes("berhasil") ? "wegrow-toast-success" : "")
          }
          role="status"
        >
          <span className="wegrow-toast-icon">
            {toastMsg.includes("Berhasil") || toastMsg.includes("berhasil") ? "✓" : "⊘"}
          </span>
          <span className="wegrow-toast-message">{toastMsg}</span>
          <button type="button" onClick={() => setToastMsg("")} aria-label="Tutup pesan">
            ×
          </button>
        </div>
      )}

      <PeriodRulesPanel />

      <section className="panel rules-panel">
        <div className="wg-rules-head">
          <div>
            <h2>Seeds per Activity</h2>
            <p className="muted">
              Ubah nilai Seeds langsung pada tabel lalu klik <strong>Save Seeds rules</strong>,
              atau tambahkan/edit detail aktivitas katalog.
            </p>
          </div>
          <button
            className="btn primary"
            onClick={() => {
              reset();
              setOpen(true);
            }}
          >
            + Add Activity
          </button>
        </div>
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>Activity</th>
                <th>Per unit</th>
                <th>Current Seeds</th>
                <th>Mode</th>
                <th>Action</th>
              </tr>
            </thead>
            <tbody>
              {items.map((a) => {
                const draftVal = rateDrafts[a.id] ?? String(a.seedsRate);
                const isDirty = Number(draftVal) !== Number(a.seedsRate);
                return (
                  <tr key={a.id} className={!a.active ? "wg-row-inactive" : undefined}>
                    <td>
                      <div className="wg-rule-activity-cell">
                        <strong>{a.name}</strong>
                        <span className="wg-cat-inline">{a.category}</span>
                        {!a.active && <span className="wg-inactive-pill">Nonaktif</span>}
                      </div>
                      <small className="muted">{a.evidenceRequirements || a.description}</small>
                    </td>
                    <td>{a.unit}</td>
                    <td>
                      <input
                        className={`field wg-inline-rate${isDirty ? " is-dirty" : ""}`}
                        type="number"
                        min="0"
                        max="100000"
                        step="0.5"
                        aria-label={`Seeds per unit untuk ${a.name}`}
                        value={draftVal}
                        onChange={(e) =>
                          setRateDrafts((prev) => ({ ...prev, [a.id]: e.target.value }))
                        }
                      />
                    </td>
                    <td>
                      {a.mode === "Manual"
                        ? "Manual evidence"
                        : a.manualFallback
                        ? "Automatic · Manual fallback"
                        : "Automatic · Terintegrasi"}
                    </td>
                    <td>
                      <button className="btn sm" onClick={() => startEdit(a)}>
                        Edit
                      </button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        <div className="wg-inline-rules-footer">
          <small className="muted">
            Perubahan nilai Seeds hanya berlaku untuk submission baru; submission historis tetap
            menggunakan snapshot sebelumnya.
          </small>
          <div className="wg-inline-rules-actions">
            {changedRates.length > 0 && (
              <button type="button" className="btn" onClick={resetInlineDrafts}>
                Reset
              </button>
            )}
            <button
              type="button"
              className="btn primary"
              disabled={!changedRates.length || hasInvalidInlineRate}
              onClick={openInlineConfirm}
            >
              Save Seeds rules{changedRates.length > 0 ? ` (${changedRates.length})` : ""}
            </button>
          </div>
        </div>
      </section>

      {inlineConfirmOpen && (
        <div className="modal-bg">
          <div className="modal confirmation-modal" role="dialog" aria-modal="true">
            <div className="modal-head">
              <div>
                <p className="eyebrow">CONFIRMATION</p>
                <h2>Confirm point rules</h2>
                <p>Existing submissions will retain submitted Seeds values.</p>
              </div>
              <button
                className="close"
                onClick={() => setInlineConfirmOpen(false)}
                aria-label="Tutup"
              >
                ×
              </button>
            </div>
            <div className="modal-body">
              <p>
                Update <strong>{changedRates.length}</strong>{" "}
                {changedRates.length === 1 ? "activity" : "activities"}? Perubahan ini hanya berlaku
                untuk pengajuan baru.
              </p>
              <dl className="wegrow-detail">
                {changedRates.map((ch) => (
                  <div className="wg-rate-diff-row" key={ch.id}>
                    <dt>{ch.name}</dt>
                    <dd>
                      {fmtSeeds(ch.oldRate)} → <strong>{fmtSeeds(ch.newRate)} Seeds</strong>
                    </dd>
                  </div>
                ))}
              </dl>
            </div>
            <div className="modal-foot">
              <button
                className="btn"
                disabled={savingInline}
                onClick={() => setInlineConfirmOpen(false)}
              >
                Cancel
              </button>
              <button
                className="btn primary"
                disabled={savingInline}
                onClick={() => void applyInlineRates()}
              >
                {savingInline ? "Saving…" : "Confirm"}
              </button>
            </div>
          </div>
        </div>
      )}

      {open && (
        <div className="modal-bg">
          <div className="modal" role="dialog" aria-modal="true">
            <div className="modal-head">
              <div>
                <h2>{editing ? "Edit Activity" : "Add Activity"}</h2>
                <p>
                  {editing
                    ? "Perubahan rate berlaku untuk submission berikutnya tanpa mengubah histori."
                    : "Tambahkan aktivitas baru ke katalog WeGrow."}
                </p>
              </div>
              <button className="close" onClick={reset} aria-label="Tutup">
                ×
              </button>
            </div>
            <div className="modal-body">
              {error && (
                <div className="wegrow-toast" role="alert">
                  <span className="wegrow-toast-icon" aria-hidden="true">
                    ⊘
                  </span>
                  <span className="wegrow-toast-message">{error}</span>
                  <button type="button" onClick={() => setError("")} aria-label="Tutup pesan">
                    ×
                  </button>
                </div>
              )}
              <div className="form-grid">
                <div className="form-field">
                  <label>
                    Activity Name <span className="required">*</span>
                  </label>
                  <input
                    className="field"
                    maxLength={90}
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    disabled={!!editing}
                  />
                  <small className="muted">Maks. 90 karakter · unik (case-insensitive)</small>
                </div>
                <div className="form-field">
                  <label>
                    Category <span className="required">*</span>
                  </label>
                  <select
                    className="field"
                    value={category}
                    onChange={(e) => setCategory(e.target.value)}
                  >
                    <option>Do More</option>
                    <option>Be More</option>
                    <option>Get More</option>
                  </select>
                </div>
                <div className="form-field">
                  <label>
                    Unit <span className="required">*</span>
                  </label>
                  <input
                    className="field"
                    maxLength={55}
                    value={unit}
                    onChange={(e) => setUnit(e.target.value)}
                  />
                </div>
                <div className="form-field">
                  <label>
                    Seeds per Unit <span className="required">*</span>
                  </label>
                  <input
                    className="field"
                    type="number"
                    min="0"
                    max="100000"
                    step="0.5"
                    value={rate}
                    onChange={(e) => setRate(e.target.value)}
                  />
                  <small className="muted">0–100.000 · kelipatan 0,5</small>
                </div>
                <div className="form-field">
                  <label>
                    Verification Mode <span className="required">*</span>
                  </label>
                  <select
                    className="field"
                    value={mode}
                    onChange={(e) => {
                      setMode(e.target.value);
                      if (e.target.value !== "Automatic") setManualFallback(false);
                    }}
                  >
                    <option>Manual</option>
                    <option>Automatic</option>
                  </select>
                </div>
                {editing && (
                  <div className="form-field">
                    <label>Status Katalog</label>
                    <select
                      className="field"
                      value={active ? "active" : "inactive"}
                      onChange={(e) => setActive(e.target.value === "active")}
                    >
                      <option value="active">Aktif</option>
                      <option value="inactive">Nonaktif</option>
                    </select>
                  </div>
                )}
                {mode === "Automatic" && (
                  <div className="form-field full">
                    <label className="wg-checkbox-label">
                      <input
                        type="checkbox"
                        checked={manualFallback}
                        onChange={(e) => setManualFallback(e.target.checked)}
                      />
                      <span>
                        Izinkan Manual Evidence Fallback (karyawan dapat mengunggah bukti manual
                        selama integrasi otomatis belum aktif)
                      </span>
                    </label>
                  </div>
                )}
                <div className="form-field full">
                  <label>
                    Description <span className="required">*</span>
                  </label>
                  <textarea
                    className="field"
                    rows={3}
                    maxLength={400}
                    value={description}
                    onChange={(e) => setDescription(e.target.value)}
                  />
                  <small className="muted">{description.length}/400 karakter</small>
                </div>
                <div className="form-field full">
                  <label>Syarat Bukti (Evidence Requirements)</label>
                  <textarea
                    className="field"
                    rows={3}
                    maxLength={400}
                    value={evidenceRequirements}
                    onChange={(e) => setEvidenceRequirements(e.target.value)}
                    placeholder="Contoh: Lampirkan tangkapan layar Strava minimal 1 km."
                  />
                  <small className="muted">{evidenceRequirements.length}/400 karakter</small>
                </div>
              </div>
            </div>
            <div className="modal-foot">
              <button className="btn" onClick={reset}>
                Batal
              </button>
              <button
                className="btn primary"
                onClick={() =>
                  void save().catch((e) =>
                    setError(e instanceof Error ? e.message : "Gagal menyimpan activity.")
                  )
                }
              >
                {editing ? "Simpan Perubahan" : "Simpan Activity"}
              </button>
            </div>
          </div>
        </div>
      )}

      {confirmOpen && (
        <div className="modal-bg">
          <div className="modal confirmation-modal" role="dialog" aria-modal="true">
            <div className="modal-head">
              <div>
                <p className="eyebrow">CONFIRMATION</p>
                <h2>{editing ? "Ubah Seeds per Unit?" : "Tambahkan Aktivitas WeGrow?"}</h2>
                <p>
                  {editing
                    ? "Rate baru hanya berlaku untuk submission berikutnya."
                    : "Aktivitas baru akan langsung tersedia pada katalog WeGrow."}
                </p>
              </div>
              <button
                className="close"
                onClick={() => {
                  setConfirmOpen(false);
                  setOpen(true);
                }}
                aria-label="Kembali ke form"
              >
                ×
              </button>
            </div>
            <div className="modal-body">
              {editing ? (
                <p>
                  Submission lama tetap menggunakan Seeds snapshot sebelumnya. Lanjutkan perubahan
                  rate untuk <strong>{editing.name}</strong>?
                </p>
              ) : (
                <dl className="wegrow-detail">
                  <dt>Activity Name</dt>
                  <dd>{name.trim()}</dd>
                  <dt>Category</dt>
                  <dd>{category}</dd>
                  <dt>Rate</dt>
                  <dd>
                    {fmtSeeds(Number(rate))} Seeds / {unit.trim()}
                  </dd>
                  <dt>Mode</dt>
                  <dd>
                    {mode}
                    {mode === "Automatic" && manualFallback ? " · Manual fallback" : ""}
                  </dd>
                </dl>
              )}
            </div>
            <div className="modal-foot">
              <button
                className="btn"
                onClick={() => {
                  setConfirmOpen(false);
                  setOpen(true);
                }}
              >
                Batal
              </button>
              <button className="btn primary" onClick={() => void confirmSave()}>
                Konfirmasi
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}


