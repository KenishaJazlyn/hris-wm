"use client";
import Link from "next/link";
import { useEffect, useState } from "react";
import { AdminIcon } from "@/components/admin-ui";
import { api } from "@/lib/api";
type Service = { key: string; label: string };
type Board = {
  rank: number;
  name: string;
  approvedSeeds: number;
  userId: string;
};
type HomeData = {
  services: Service[] | null;
  weGrow: {
    available: boolean;
    approvedSeeds?: number;
    pendingSeeds?: number;
    message: string;
  } | null;
};
const details: Record<
  string,
  { icon: "pages" | "catalog" | "settings" | "articles"; description: string }
> = {
  manpower: {
    icon: "pages",
    description: "Lihat informasi dan alur permintaan tenaga kerja.",
  },
  loan: { icon: "catalog", description: "Akses informasi pinjaman karyawan." },
  ga: { icon: "settings", description: "Lihat layanan General Affairs." },
  idp: { icon: "articles", description: "Rencanakan pengembangan diri Anda." },
  legal: { icon: "pages", description: "Akses informasi layanan legal." },
};
export default function HomePage() {
  const [data, setData] = useState<HomeData | null>(null),
    [board, setBoard] = useState<Board[]>([]),
    [rank, setRank] = useState(0),
    [error, setError] = useState("");
  const services = data?.services ?? [];
  const load = () => {
    setError("");
    Promise.all([
      api<HomeData>("home"),
      api<{ items: Board[]; myRank: number }>("wegrow/leaderboard?period=all"),
    ])
      .then(([h, b]) => {
        setData(h);
        setBoard(b.items);
        setRank(b.myRank);
      })
      .catch((e) => setError((e as Error).message));
  };
  useEffect(() => {
    load();
  }, []);
  return (
    <div className="cms-home stack">
      <div className="admin-dashboard-intro">
        <div>
          <h1>Ruang kerja Anda.</h1>
          <p className="muted">
            Akses layanan, pantau permintaan, dan temukan informasi karyawan
            dari satu workspace.
          </p>
        </div>
        <Link className="btn primary" href="/profile">
          Lihat profil <AdminIcon name="arrow" />
        </Link>
      </div>
      <div className="admin-dashboard-layout home-dashboard-layout">
        <section className="panel home-services-panel">
          <div className="home-section-heading">
            <div>
              <h2>Akses cepat layanan</h2>
              <p className="muted">Pilih layanan yang paling sering Anda gunakan.</p>
            </div>
            <Link className="home-view-all" href="/services/manpower">Lihat semua layanan <AdminIcon name="arrow" /></Link>
          </div>
          {error ? (
            <div className="cms-home-message" role="alert">
              <strong>Belum dapat memuat data</strong>
              <p>{error}</p>
              <button className="btn" onClick={load}>
                Coba lagi
              </button>
            </div>
          ) : !data ? (
            <div className="admin-loading-state">
              <span>Memuat layanan…</span>
              <div className="admin-skeleton" />
              <div className="admin-skeleton" />
            </div>
          ) : services.length ? (
            <div className="admin-dashboard-links home-service-grid">
              {services.map((s) => (
                <Link key={s.key} href={"/services/" + s.key}>
                  <AdminIcon name={details[s.key]?.icon ?? "pages"} />
                  <div>
                    <h3>{s.label}</h3>
                    <p className="muted">
                      {details[s.key]?.description ?? "Buka layanan karyawan."}
                    </p>
                  </div>
                  <AdminIcon name="arrow" />
                </Link>
              ))}
            </div>
          ) : (
            <div className="cms-home-message">
              <strong>Belum ada layanan untuk akun ini</strong>
              <p>Layanan akan muncul setelah akses diberikan.</p>
            </div>
          )}
        </section>
        <div className="home-dashboard-bottom">
          <section className="panel home-wegrow-summary">
            <div className="home-section-heading">
              <div>
                <h2>Ringkasan WeGrow</h2>
              </div>
            </div>
            <div className="wegrow-summary-grid">
              <div className="approved-seeds-card"><span className="home-summary-icon"><AdminIcon name="check" /></span>
                <div><small>Approved Seeds</small>
                <strong>{data?.weGrow?.approvedSeeds ?? "—"}</strong></div>
              </div>
              <div className="approved-seeds-card"><span className="home-summary-icon"><AdminIcon name="hourglass" /></span>
                <div><small>Pending Seeds</small>
                <strong>{data?.weGrow?.pendingSeeds ?? "—"}</strong></div>
              </div>
              <div className="approved-seeds-card"><span className="home-summary-icon"><AdminIcon name="users" /></span>
                <div><small>Posisi Anda</small>
                <strong>{rank || "—"}</strong><span>di Leaderboard</span></div>
              </div>
            </div>
          </section>
          <section className="panel home-leaderboard-panel">
            <div className="home-section-heading"><div><h2>Leaderboard</h2><p className="muted">Top karyawan dalam program WeGrow.</p></div><Link className="home-view-all" href="/wegrow">Lihat semua <AdminIcon name="arrow" /></Link></div>
            <div className="home-leaderboard-table"><div className="home-leaderboard-row home-leaderboard-header"><b>#</b><b>Karyawan</b><b>Approved Seeds</b></div>
              {board.slice(0, 5).map((x) => <Link href="/wegrow" className="home-leaderboard-row" key={x.userId}><b className={x.rank <= 3 ? `home-rank-medal medal-${x.rank}` : "home-rank-number"}>{x.rank}</b><span className="home-leaderboard-person"><i>{x.name.split(/\s+/).slice(0,2).map((part) => part[0]).join("").toUpperCase()}</i>{x.name}</span><strong>{x.approvedSeeds}</strong></Link>)}
              {!board.length && <p className="muted">Belum ada approved Seeds.</p>}
            </div>
          </section>
        </div>
      </div>
    </div>
  );
}
