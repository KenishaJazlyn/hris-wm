"use client";
import { useEffect, useRef, useState } from "react";
import { useSearchParams } from "next/navigation";
import Link from "next/link";
import {
  AdminIcon,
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
  filterOptions: { years: number[]; months: number[]; stages: string[] };
  counts: { total: number; open: number; hold: number; closed: number };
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
export default function ManpowerPage() {
  const requestSequence = useRef(0);
  const [canCreate, setCanCreate] = useState(false);
  const [canReview, setCanReview] = useState(false);
  const [sessionReady, setSessionReady] = useState(false);
  useEffect(() => { api<{roles:string[];permissions:string[]}>("auth/session").then(u => { setCanCreate(u.roles.includes("line_manager") && u.permissions.includes("manpower.create")); setCanReview(u.permissions.includes("manpower.review")); }).catch(() => { setCanCreate(false); setCanReview(false); }).finally(() => setSessionReady(true)); }, []);
  const reviewView = useSearchParams().get("view") === "review";
  const [r, setR] = useState<R | null>(null),
    [q, setQ] = useState(""),
    [filters, setFilters] = useState({
      year: "",
      month: "",
      urgency: "",
      stage: "",
      status: "",
    }),
    [draft, setDraft] = useState(filters),
    [page, setPage] = useState(1),
    [drawer, setDrawer] = useState(false),
    [e, setE] = useState("");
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
    const timer = setTimeout(() => { void load(1); }, 250);
    return () => { clearTimeout(timer); requestSequence.current++; };
  }, [
    filters.year,
    filters.month,
    filters.urgency,
    filters.stage,
    filters.status,
    q,
    reviewView,
    canReview,
    sessionReady,
  ]);
  const reset = () => {
      const z = { year: "", month: "", urgency: "", stage: "", status: "" };
      setFilters(z);
      setDraft(z);
      setQ("");
      setDrawer(false);
    };
  const field = (label: string, content: React.ReactNode) => (
    <label>
      {label}
      {content}
    </label>
  );
  const fields = (
    <>
      {field(
        "Tahun",
        <select
          value={filters.year}
          onChange={(x) => setFilters((current) => ({ ...current, year: x.target.value }))}
        >
          <option value="">Semua</option>
          {(r?.filterOptions.years ?? []).map((year) => <option key={year}>{year}</option>)}
        </select>,
      )}
      {field(
        "Bulan",
        <select
          value={filters.month}
          onChange={(x) => setFilters((current) => ({ ...current, month: x.target.value }))}
        >
          <option value="">Semua</option>
          {(r?.filterOptions.months ?? []).map((month) => (
            <option key={month} value={month}>
              {months[month - 1]}
            </option>
          ))}
        </select>,
      )}
      {field(
        "Urgensi",
        <select
          value={filters.urgency}
          onChange={(x) => setFilters((current) => ({ ...current, urgency: x.target.value }))}
        >
          <option value="">Semua</option>
          {["P0", "P1", "P2"].map((x) => (
            <option key={x}>{x}</option>
          ))}
        </select>,
      )}
      {field(
        "Tahap Rekrutmen",
        <select
          value={filters.stage}
          onChange={(x) => setFilters((current) => ({ ...current, stage: x.target.value }))}
        >
          <option value="">Semua</option>
          {(r?.filterOptions.stages ?? []).map((x) => (
            <option key={x}>{x}</option>
          ))}
        </select>,
      )}
      {field(
        "Status",
        <select
          value={filters.status}
          onChange={(x) => setFilters((current) => ({ ...current, status: x.target.value }))}
        >
          <option value="">Semua</option>
          {["Not Yet Reviewed", "Under Review", "Open", "Hold", "Rejected", "Closed", "Success"].map((x) => (
            <option key={x} value={x}>{{"Not Yet Reviewed":"Not Reviewed Yet","Under Review":"Under Review",Open:"On Progress Hiring",Hold:"On Hold",Rejected:"Rejected",Closed:"Closed",Success:"Success"}[x]}</option>
          ))}
        </select>,
      )}
    </>
  );
  return (
    <>
      <PageHeading
        eyebrow="LAYANAN KARYAWAN"
        title={reviewView ? "Manpower Review" : "Manpower Request"}
        description={reviewView ? "Tinjau permintaan tenaga kerja dari karyawan lain." : "Pantau kebutuhan tenaga kerja dan progres rekrutmen."}
        action={!reviewView && canCreate ?
          <Link href="/manpower/new" className="btn primary">
            <AdminIcon name="pages" /> Buat Pengajuan
          </Link>
        : undefined}
      />
      {e && (
        <div className="state-panel error-panel">
          <strong>Permintaan gagal</strong>
          <p>{e}</p>
        </div>
      )}
      <div className="manpower-stats">
        {[
          ["Total Pengajuan", r?.counts.total],
          ["Dibuka", r?.counts.open],
          ["Ditunda", r?.counts.hold],
          ["Ditutup", r?.counts.closed],
        ].map(([label, count]) => (
          <div key={String(label)}>
            <small>{label}</small>
            <strong>{count ?? "—"}</strong>
          </div>
        ))}
      </div>
      <section className="panel">
        <div className="list-toolbar">
          <div>
            <h2>Status Rekrutmen</h2>
            <p>
              {r
                ? `${r.pagination.totalItems} request ditemukan`
                : "Memuat request…"}
            </p>
          </div>
          <div className="manpower-toolbar">
            <input
              placeholder="Cari request atau posisi"
              value={q}
              onChange={(x) => setQ(x.target.value)}
            />
            <button
              className="btn"
              onClick={() => {
                setDraft(filters);
                setDrawer(true);
              }}
            >
              Filter
            </button>
            <button className="btn" onClick={reset}>
              Reset
            </button>
          </div>
        </div>
        {!r ? (
          <LoadingState />
        ) : r.items.length === 0 ? (
          <EmptyState title="Belum ada manpower request">
            Belum ada request sesuai filter.
          </EmptyState>
        ) : (
          <>
            <div className="table-scroll">
              <table>
                <thead>
                  <tr>
                    <th>Nama HM</th>
                    <th>Posisi</th>
                    <th>Headcount</th>
                    <th>Urgensi</th>
                    <th>Tahap</th>
                    <th>Status</th>
                    <th>Tanggal</th>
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
                      onKeyDown={(event) => { if (event.key === "Enter" || event.key === " ") { event.preventDefault(); window.location.href = `/manpower/${x.id}${reviewView ? "?view=review" : ""}`; } }}
                    >
                      <td>{x.hiringManagerName || "-"}</td>
                      <td>{x.position || "-"}</td>
                      <td>{x.headcount || "-"}</td>
                      <td>{x.urgency || "-"}</td>
                      <td>{x.recruitmentStage || "-"}</td>
                      <td>
                        <span className="manpower-table-status" data-status={x.approvalStatus === "Approved" ? x.recruitmentStatus : x.approvalStatus}><RequestStatusBadge status={x.approvalStatus === "Approved" ? x.recruitmentStatus : x.approvalStatus}/></span>
                      </td>
                      <td>
                        {x.submittedAt
                          ? new Date(x.submittedAt).toLocaleDateString("id-ID")
                          : "-"}
                      </td>
                      <td><a className="btn sm" href={`/manpower/${x.id}${reviewView ? "?view=review" : ""}`} onClick={(event) => event.stopPropagation()}>{reviewView && ["Not Yet Reviewed", "Under Review"].includes(x.approvalStatus) ? "Review" : "Detail"}</a></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="admin-pagination">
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
          </>
        )}
      </section>
      {drawer && (
        <div
          className="filter-drawer-backdrop"
          onClick={() => setDrawer(false)}
        >
          <aside
            className="manpower-filter-drawer"
            onClick={(x) => x.stopPropagation()}
          >
            <div className="admin-modal-head">
              <h2>Filter Request</h2>
              <button
                className="admin-icon-button"
                onClick={() => setDrawer(false)}
              >
                <AdminIcon name="close" />
              </button>
            </div>
            {fields}
            <div className="filter-drawer-actions">
              <button className="btn" onClick={reset}>
                Reset
              </button>

            </div>
          </aside>
        </div>
      )}
    </>
  );
}
