"use client";
import Link from "next/link";
import { useEffect, useState } from "react";
import { AdminIcon } from "@/components/admin-ui";
import { api, type User } from "@/lib/api";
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
const roleShortcuts: Record<string, { key: string; label: string; href: string; icon: "pages" | "catalog" | "settings" | "articles"; description: string; permission: string }[]> = {
  superadmin: [
    { key: "directory", label: "Employee Directory", href: "/directory", icon: "catalog", description: "Cari dan kelola data karyawan.", permission: "directory.employees.read" },
    { key: "attendance", label: "Attendance", href: "/attendance", icon: "settings", description: "Lihat kehadiran dan jadwal kerja.", permission: "attendance.read_own" },
    { key: "users", label: "User Management", href: "/admin/users", icon: "articles", description: "Kelola akun dan akses pengguna.", permission: "user.manage" },
    { key: "master-data", label: "Master Data", href: "/admin/master-data", icon: "catalog", description: "Kelola data cabang perusahaan.", permission: "branch.manage" },
    { key: "audit", label: "Audit Trail", href: "/admin/audit", icon: "pages", description: "Tinjau aktivitas sistem.", permission: "audit.read" },
  ],
  hr_staff: [
    { key: "directory", label: "Employee Directory", href: "/directory", icon: "catalog", description: "Cari informasi karyawan.", permission: "directory.employees.read" },
    { key: "manpower", label: "Manpower Request", href: "/manpower", icon: "pages", description: "Tinjau permintaan tenaga kerja.", permission: "manpower.read_queue" },
    { key: "attendance", label: "Attendance", href: "/attendance", icon: "settings", description: "Pantau kehadiran karyawan.", permission: "attendance.review" },
    { key: "shifts", label: "Shift Configuration", href: "/admin/shift-configuration", icon: "catalog", description: "Atur jadwal dan shift kerja.", permission: "system.shifts.view" },
    { key: "wegrow", label: "WeGrow", href: "/wegrow", icon: "articles", description: "Lihat program pengembangan.", permission: "programs.wegrow.read" },
  ],
  ga_staff: [
    { key: "ga", label: "General Affairs Request", href: "/ga", icon: "settings", description: "Kelola permintaan General Affairs.", permission: "ga.read_queue" },
    { key: "directory", label: "Employee Directory", href: "/directory", icon: "catalog", description: "Cari informasi karyawan.", permission: "directory.employees.read" },
    { key: "attendance", label: "Attendance", href: "/attendance", icon: "pages", description: "Lihat kehadiran Anda.", permission: "attendance.read_own" },
    { key: "wegrow", label: "WeGrow", href: "/wegrow", icon: "articles", description: "Ikuti program pengembangan.", permission: "programs.wegrow.read" },
    { key: "profile", label: "Profil saya", href: "/profile", icon: "pages", description: "Perbarui informasi profil.", permission: "profile.read_self" },
  ],
  line_manager: [
    { key: "manpower", label: "Manpower Request", href: "/manpower", icon: "pages", description: "Ajukan atau tinjau kebutuhan tim.", permission: "manpower.read_own" },
    { key: "my-requests", label: "Permintaan saya", href: "/my-requests", icon: "catalog", description: "Pantau status permintaan Anda.", permission: "profile.read_self" },
    { key: "directory", label: "Employee Directory", href: "/directory", icon: "settings", description: "Cari informasi karyawan.", permission: "directory.employees.read" },
    { key: "attendance", label: "Attendance", href: "/attendance", icon: "articles", description: "Lihat kehadiran Anda.", permission: "attendance.read_own" },
    { key: "wegrow", label: "WeGrow", href: "/wegrow", icon: "catalog", description: "Ikuti program pengembangan.", permission: "programs.wegrow.read" },
  ],
  employee: [
    { key: "my-requests", label: "Permintaan saya", href: "/my-requests", icon: "catalog", description: "Pantau status permintaan Anda.", permission: "profile.read_self" },
    { key: "attendance", label: "Attendance", href: "/attendance", icon: "settings", description: "Lihat kehadiran dan jadwal kerja.", permission: "attendance.read_own" },
    { key: "wegrow", label: "WeGrow", href: "/wegrow", icon: "articles", description: "Ikuti program pengembangan.", permission: "programs.wegrow.read" },
    { key: "profile", label: "Profil saya", href: "/profile", icon: "pages", description: "Lihat dan perbarui profil Anda.", permission: "profile.read_self" },
    { key: "referrals", label: "Referral saya", href: "/my-referrals", icon: "catalog", description: "Kelola referral kandidat Anda.", permission: "referral.read_own" },
  ],
};
export default function HomePage() {
  const [data, setData] = useState<HomeData | null>(null),
    [user, setUser] = useState<User | null>(null),
    [board, setBoard] = useState<Board[]>([]),
    [rank, setRank] = useState(0),
    [error, setError] = useState("");
  const services = data?.services ?? [];
  const load = () => {
    setError("");
    Promise.all([
      api<HomeData>("home"),
      api<{ items: Board[]; myRank: number }>("wegrow/leaderboard?period=all"),
      api<User>("auth/session"),
    ])
      .then(([h, b, u]) => {
        setData(h);
        setBoard(b.items);
        setRank(b.myRank);
        setUser(u);
      })
      .catch((e) => setError((e as Error).message));
  };
  const roles = user?.roles ?? [];
  const primaryRole = ["superadmin", "hr_staff", "ga_staff", "line_manager"].find((role) => roles.includes(role)) ?? "employee";
  const permissions = new Set(user?.permissions ?? []);
  const permittedServices = services.filter((service) => service.key === "manpower"
    ? (roles.includes("line_manager") && permissions.has("manpower.read_own")) || (roles.includes("hr_staff") && (permissions.has("manpower.read_queue") || permissions.has("manpower.review"))) || roles.includes("superadmin")
    : service.key === "ga"
      ? permissions.has("ga.read_own") || permissions.has("ga.read_queue")
      : permissions.has(`${service.key}.read_own`) || permissions.has(`services.${service.key}.read`));
  const shortcuts = [
    ...permittedServices.map((service) => ({ key: service.key, label: service.label, href: `/services/${service.key}`, icon: details[service.key]?.icon ?? "pages" as const, description: details[service.key]?.description ?? "Buka layanan karyawan." })),
    ...(roleShortcuts[primaryRole] ?? roleShortcuts.employee).filter((item) => permissions.has(item.permission) && !permittedServices.some((service) => service.key === item.key)),
  ].slice(0, 5);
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
            dari satu ruang kerja.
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
            {services.length > 0 && <Link className="home-view-all" href="/services">Lihat semua layanan <AdminIcon name="arrow" /></Link>}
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
          ) : shortcuts.length ? (
            <div className="admin-dashboard-links home-service-grid">
              {shortcuts.map((s) => (
                <Link key={s.key} href={s.href}>
                  <AdminIcon name={s.icon} />
                  <div>
                    <h3>{s.label}</h3>
                    <p className="muted">
                      {s.description}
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
              <div className="approved-seeds-card"><div><small>Seeds Disetujui</small>
                <strong>{data?.weGrow?.approvedSeeds ?? "—"}</strong></div>
              </div>
              <div className="approved-seeds-card"><div><small>Seeds Menunggu</small>
                <strong>{data?.weGrow?.pendingSeeds ?? "—"}</strong></div>
              </div>
              <div className="approved-seeds-card"><div><small>Posisi Anda</small>
                <strong>{rank || "—"}</strong><span>di Leaderboard</span></div>
              </div>
            </div>
          </section>
          <section className="panel home-leaderboard-panel">
            <div className="home-section-heading"><div><h2>Leaderboard</h2><p className="muted">Top karyawan dalam program WeGrow.</p></div><Link className="home-view-all" href="/wegrow">Lihat semua <AdminIcon name="arrow" /></Link></div>
            <div className="home-leaderboard-table"><div className="home-leaderboard-row home-leaderboard-header"><b>#</b><b>Karyawan</b><b>Seeds Disetujui</b></div>
              {board.slice(0, 5).map((x) => <Link href="/wegrow" className="home-leaderboard-row" key={x.userId}><b className={x.rank <= 3 ? `home-rank-medal medal-${x.rank}` : "home-rank-number"}>{x.rank}</b><span className="home-leaderboard-person"><i>{x.name.split(/\s+/).slice(0,2).map((part) => part[0]).join("").toUpperCase()}</i>{x.name}</span><strong>{x.approvedSeeds}</strong></Link>)}
              {data && !board.length && <p className="muted">Belum ada Seeds yang disetujui.</p>}
            </div>
          </section>
        </div>
      </div>
    </div>
  );
}
