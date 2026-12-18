"use client";
import { useEffect, useRef, useState } from "react";
import { useSearchParams } from "next/navigation";
import Link from "next/link";
import {
  EmptyState,
  LoadingState,
} from "@/components/admin-ui";
import { PageHeading } from "@/components/workspace";
import { RequestStatusBadge } from "@/components/request-detail";
import { api } from "@/lib/api";

type I = {
  id: string;
  requestNumber: string;
  hiringManagerName: string;
  division?: string;
  jobType?: string;
  position: string;
  headcount: number;
  urgency: string;
  recruitmentStage: string;
  recruitmentStatus: string;
  approvalStatus: string;
  submittedAt?: string;
};

type R = {
  items: I[];
  filterOptions: { years: number[]; months: number[] };
  counts: {
    total: number;
    open: number;
    hold: number;
    closed: number;
    notReviewed?: number;
    onProgress?: number;
    success?: number;
    rejected?: number;
  };
  pagination: {
    page: number;
    limit: number;
    totalItems: number;
    totalPages: number;
  };
};

const months = [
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

function effectiveStatus(x: I): string {
  return x.approvalStatus === "On Progress Hiring" ? x.recruitmentStatus : x.approvalStatus;
}

export default function ManpowerPage() {
  const requestSequence = useRef(0);
  const [canCreate, setCanCreate] = useState(false);
  const [canReview, setCanReview] = useState(false);
  const [sessionReady, setSessionReady] = useState(false);

  useEffect(() => {
    api<{ roles: string[]; permissions: string[] }>("auth/session")
      .then((u) => {
        setCanCreate(u.roles.includes("line_manager") && u.permissions.includes("manpower.create"));
        setCanReview(u.permissions.includes("manpower.review"));
      })
      .catch(() => {
        setCanCreate(false);
        setCanReview(false);
      })
      .finally(() => setSessionReady(true));
  }, []);

  const reviewView = useSearchParams().get("view") === "review";
  const [r, setR] = useState<R | null>(null);
  const [q, setQ] = useState("");
  const [filters, setFilters] = useState({
    year: "",
    month: "",
    urgency: "",
    status: "",
  });
  const [page, setPage] = useState(1);
  const [e, setE] = useState("");

  async function load(next = 1) {
    if (!sessionReady) return;
    const sequence = ++requestSequence.current;
    try {
      setE("");
      const p = new URLSearchParams({
        q,
        ...filters,
        page: String(next),
        limit: "25",
        view: reviewView ? "review" : canReview ? "all" : "own",
      });
      const result = await api<R>(`manpower/requests?${p}`);
      if (sequence !== requestSequence.current) return;
      setR(result);
      setPage(next);
    } catch (x) {
      if (sequence === requestSequence.current) setE((x as Error).message);
    }
  }

  useEffect(() => {
    requestSequence.current++;
    setR(null);
    if (!sessionReady) return;
    const timer = setTimeout(() => {
      void load(1);
    }, 250);
    return () => {
      clearTimeout(timer);
      requestSequence.current++;
    };
  }, [
    filters.year,
    filters.month,
    filters.urgency,
    filters.status,
    q,
    reviewView,
    canReview,
    sessionReady,
  ]);

  const reset = () => {
    setFilters({ year: "", month: "", urgency: "", status: "" });
    setQ("");
  };

  const items = r?.items ?? [];
  const countByStatus = (status: string) => items.filter((item) => effectiveStatus(item) === status).length;
  const kpiCards: [string, number | undefined][] = [
    ["Not Reviewed Yet", r ? (r.counts.notReviewed ?? countByStatus("Not Reviewed Yet")) : undefined],
    ["On Progress Hiring", r ? (r.counts.onProgress ?? r.counts.open ?? countByStatus("On Progress Hiring")) : undefined],
    ["Success", r ? (r.counts.success ?? countByStatus("Success")) : undefined],
    ["Rejected", r ? (r.counts.rejected ?? countByStatus("Rejected")) : undefined],
    ["On Hold", r ? (r.counts.hold ?? countByStatus("On Hold")) : undefined],
    ["Closed", r ? (r.counts.closed ?? countByStatus("Closed")) : undefined],
  ];

  return (
    <>
      <PageHeading
        eyebrow="MVP 2 · HIRING NEED INTAKE"
        title={reviewView ? "Manpower Review" : "Status Rekrutmen"}
        description="Satu baris = satu kebutuhan posisi, bukan satu kandidat. Tanpa Candidate Pipeline, interview stages, maupun CV kandidat."
        action={
          !reviewView && canCreate ? (
            <Link href="/manpower/new" className="btn primary">
              ＋ Man Power Request
            </Link>
          ) : undefined
        }
      />

      {e && (
        <div className="state-panel error-panel" style={{ marginBottom: 14 }}>
          <strong>Permintaan gagal</strong>
          <p>{e}</p>
        </div>
      )}

      <div className="manpower-stats mp-v50-stats">
        {kpiCards.map(([label, count]) => (
          <div key={label}>
            <small>{label}</small>
            <strong>{count ?? "—"}</strong>
          </div>
        ))}
      </div>

      <div className="ps-notice">
        <b>Alur MVP:</b> Submit → Not Reviewed Yet → HR Accept (On Progress Hiring) / Reject → Success, Rejected, On Hold atau Closed. On Hold dapat dilanjutkan dengan Resume. Detail proses seleksi kandidat berada di fase produk selanjutnya.
      </div>

      <div className="panel ps-filter-card">
        <input
          className="ps-search-input"
          aria-label="Cari manpower request"
          placeholder="Cari request ID, posisi, hiring manager..."
          value={q}
          onChange={(x) => setQ(x.target.value)}
        />
        <select
          aria-label="Filter status"
          value={filters.status}
          onChange={(x) => setFilters((current) => ({ ...current, status: x.target.value }))}
        >
          <option value="">Semua Status</option>
          {["Not Reviewed Yet", "On Progress Hiring", "Success", "Rejected", "On Hold", "Closed"].map((x) => (
            <option key={x} value={x}>{x}</option>
          ))}
        </select>
        <select
          aria-label="Filter urgensi"
          value={filters.urgency}
          onChange={(x) => setFilters((current) => ({ ...current, urgency: x.target.value }))}
        >
          <option value="">Semua Urgensi</option>
          {["P0", "P1", "P2"].map((x) => (
            <option key={x} value={x}>{x}</option>
          ))}
        </select>
        <select
          aria-label="Filter tahun"
          value={filters.year}
          onChange={(x) => setFilters((current) => ({ ...current, year: x.target.value }))}
        >
          <option value="">Semua Tahun</option>
          {(r?.filterOptions.years ?? []).map((year) => (
            <option key={year} value={year}>{year}</option>
          ))}
        </select>
        <select
          aria-label="Filter bulan"
          value={filters.month}
          onChange={(x) => setFilters((current) => ({ ...current, month: x.target.value }))}
        >
          <option value="">Semua Bulan</option>
          {(r?.filterOptions.months ?? []).map((month) => (
            <option key={month} value={month}>
              {months[month - 1]}
            </option>
          ))}
        </select>
        <button type="button" className="btn sm" onClick={reset}>
          Reset
        </button>
      </div>

      <section className="panel ps-table-card">
        {!r ? (
          <div style={{ padding: 20 }}>
            <LoadingState />
          </div>
        ) : r.items.length === 0 ? (
          <div style={{ padding: 20 }}>
            <EmptyState title="Belum ada manpower request">
              Belum ada request yang sesuai filter.
            </EmptyState>
          </div>
        ) : (
          <>
            <div className="table-scroll">
              <table>
                <thead>
                  <tr>
                    <th>Request ID</th>
                    <th>Position Requested</th>
                    <th>Hiring Manager</th>
                    <th>Headcount</th>
                    <th>Urgency</th>
                    <th>Status</th>
                    <th>Submitted</th>
                    <th>Action</th>
                  </tr>
                </thead>
                <tbody>
                  {r.items.map((x) => (
                    <tr
                      key={x.id}
                      className="clickable-row"
                      tabIndex={0}
                      onClick={() => {
                        window.location.href = `/manpower/${x.id}${reviewView ? "?view=review" : ""}`;
                      }}
                      onKeyDown={(event) => {
                        if (event.key === "Enter" || event.key === " ") {
                          event.preventDefault();
                          window.location.href = `/manpower/${x.id}${reviewView ? "?view=review" : ""}`;
                        }
                      }}
                    >
                      <td>
                        <strong style={{ color: "#193b74" }}>{x.requestNumber || x.id}</strong>
                      </td>
                      <td>
                        <strong>{x.position || "-"}</strong>
                        {(x.division || x.jobType) && (
                          <small className="muted" style={{ display: "block" }}>
                            {[x.division, x.jobType].filter(Boolean).join(" · ")}
                          </small>
                        )}
                      </td>
                      <td>{x.hiringManagerName || "-"}</td>
                      <td><strong>{x.headcount || "-"}</strong></td>
                      <td>
                        <span className="mp-priority-badge" data-priority={x.urgency}>
                          {x.urgency || "-"}
                        </span>
                      </td>
                      <td>
                        <span className="manpower-table-status" data-status={effectiveStatus(x)}>
                          <RequestStatusBadge status={effectiveStatus(x)} />
                        </span>
                      </td>
                      <td>
                        {x.submittedAt
                          ? new Date(x.submittedAt).toLocaleDateString("id-ID")
                          : "-"}
                      </td>
                      <td>
                        <a
                          className="btn sm"
                          href={`/manpower/${x.id}${reviewView ? "?view=review" : ""}`}
                          onClick={(event) => event.stopPropagation()}
                        >
                          {reviewView && x.approvalStatus === "Not Reviewed Yet" ? "Review" : "Detail"}
                        </a>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="ps-table-footer">
              <span>
                Menampilkan {r.items.length} dari {r.pagination.totalItems} request · Klik baris untuk melihat detail dan tindakan HR
              </span>
              <div className="admin-pagination" style={{ marginTop: 0 }}>
                <button
                  className="btn"
                  disabled={page <= 1}
                  onClick={() => load(page - 1)}
                >
                  Sebelumnya
                </button>
                <span>
                  Halaman {page} dari {Math.max(1, r.pagination.totalPages)}
                </span>
                <button
                  className="btn"
                  disabled={page >= r.pagination.totalPages}
                  onClick={() => load(page + 1)}
                >
                  Berikutnya
                </button>
              </div>
            </div>
          </>
        )}
      </section>
    </>
  );
}
