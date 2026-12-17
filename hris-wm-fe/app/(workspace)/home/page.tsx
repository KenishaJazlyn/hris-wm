"use client";
import Link from "next/link";
import { useEffect, useState } from "react";
import { AdminIcon } from "@/components/admin-ui";
import { navigationForUser } from "@/components/workspace";
import { api, type User } from "@/lib/api";
const quickAccessOrder: Record<string, string[]> = {
  employee: ["/directory", "/attendance", "/wegrow"],
  superadmin: ["/admin/users", "/directory", "/manpower", "/wegrow"],
  hr_staff: ["/directory", "/attendance", "/manpower", "/wegrow"],
  ga_staff: ["/directory", "/attendance", "/wegrow"],
  line_manager: ["/directory", "/attendance", "/manpower", "/wegrow"],
};
type Service = { key: string; label: string };
type Board = {
  rank: number;
  name: string;
  approvedSeeds: number;
  userId: string;
};
type WeGrowPeriod = {
  key: string;
  startDate: string;
  endDate: string;
  cutoffDay: number;
  cutoffTime: string;
  status: string;
  canSubmit: boolean;
  message: string;
};
type HomeData = {
  services: Service[] | null;
  weGrow: {
    available: boolean;
    activeSeeds?: number;
    totalSeeds?: number;
    approvedSeeds?: number;
    pendingSubmissions?: number;
    revisionSubmissions?: number;
    pendingSeeds?: number;
    period?: WeGrowPeriod;
    message: string;
  } | null;
};
const HOME_MONTHS_ID = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];
function formatPeriodDate(iso?: string) {
  if (!iso) return "—";
  const [y, m, d] = iso.split("-").map(Number);
  if (!y || !m || !d) return iso;
  return `${d} ${HOME_MONTHS_ID[m - 1] ?? m} ${y}`;
}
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
  const load = () => {
    setError("");
    Promise.all([
      api<HomeData>("home"),
      api<{ items: Board[]; myRank: number }>("wegrow/leaderboard?period=active"),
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
  const primaryRole = user?.roles.includes("superadmin") ? "superadmin"
    : user?.roles.includes("hr_staff") ? "hr_staff"
    : user?.roles.includes("ga_staff") ? "ga_staff"
    : user?.roles.includes("line_manager") ? "line_manager"
    : "employee";
  const navigation = user ? navigationForUser(user) : [];
  const shortcuts = user ? (quickAccessOrder[primaryRole] ?? quickAccessOrder.employee).flatMap((href) => {
    const item = navigation.find((entry) => entry.href === href);
    return item ? [item] : [];
  }).map((item) => ({
    key: item.href,
    label: item.label,
    href: item.href,
    icon: item.icon,
    description: item.description,
  })) : [];
  useEffect(() => {
    load();
  }, []);
  return (
    <div className="cms-home stack">
      <div className="admin-dashboard-intro">
        <div>
          <h1>Your workspace.</h1>
          <p className="muted">
            Access services, track requests, and find employee information in
            one place.
          </p>
        </div>
        <Link className="btn primary" href="/profile">
          View profile <AdminIcon name="arrow" />
        </Link>
      </div>
      <div className="admin-dashboard-layout home-dashboard-layout">
        <section className="panel home-services-panel">
          <div className="home-section-heading">
            <div>
              <h2>Quick Access</h2>
              <p className="muted">Open the menu items you use most often.</p>
            </div>
          </div>
          {error ? (
            <div className="cms-home-message" role="alert">
              <strong>Unable to load data</strong>
              <p>{error}</p>
              <button className="btn" onClick={load}>
                Try again
              </button>
            </div>
          ) : !data ? (
            <div className="admin-loading-state">
              <span>Loading services…</span>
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
              <strong>No menus available for this account</strong>
              <p>Menus will appear when access is granted.</p>
            </div>
          )}
        </section>
        <div className="home-dashboard-bottom">
          <section className="panel home-wegrow-summary">
            <div className="home-section-heading">
              <div>
                <h2>WeGrow Summary</h2>
                {data?.weGrow?.period && (
                  <p className="muted">
                    Periode {formatPeriodDate(data.weGrow.period.startDate)} – {formatPeriodDate(data.weGrow.period.endDate)} ({data.weGrow.period.cutoffTime} WIB)
                  </p>
                )}
              </div>
              <Link className="home-view-all" href="/wegrow">
                Explore <AdminIcon name="arrow" />
              </Link>
            </div>
            <div className="wegrow-summary-grid">
              <div className="approved-seeds-card"><div><small>Active Seeds (Current Period)</small>
                <strong>{data?.weGrow?.activeSeeds ?? "—"}</strong>
                <span>{data?.weGrow?.period?.canSubmit === false ? "Periode berakhir" : "Periode berjalan"}</span></div>
              </div>
              <div className="approved-seeds-card"><div><small>Total Seeds (All-Time)</small>
                <strong>{data?.weGrow?.totalSeeds ?? data?.weGrow?.approvedSeeds ?? "—"}</strong>
                <span>Tidak di-reset saat ganti periode</span></div>
              </div>
              <div className="approved-seeds-card"><div><small>Pending Submissions</small>
                <strong>{data?.weGrow?.pendingSubmissions ?? "—"}</strong>
                <span>{data?.weGrow ? `${data.weGrow.pendingSeeds ?? 0} potensi Seeds` : "Menunggu verifikasi"}</span></div>
              </div>
              <div className="approved-seeds-card"><div><small>Your Rank</small>
                <strong>{rank || "—"}</strong><span>on the leaderboard</span></div>
              </div>
            </div>
          </section>
          <section className="panel home-leaderboard-panel">
            <div className="home-section-heading"><div><h2>Leaderboard</h2><p className="muted">Top employees in the WeGrow program.</p></div><Link className="home-view-all" href="/wegrow">View all <AdminIcon name="arrow" /></Link></div>
            <div className="home-leaderboard-table"><div className="home-leaderboard-row home-leaderboard-header"><b>#</b><b>Employee</b><b>Approved Seeds</b></div>
              {board.slice(0, 5).map((x) => <Link href="/wegrow" className="home-leaderboard-row" key={x.userId}><b className={x.rank <= 3 ? `home-rank-medal medal-${x.rank}` : "home-rank-number"}>{x.rank}</b><span className="home-leaderboard-person"><i>{x.name.split(/\s+/).slice(0,2).map((part) => part[0]).join("").toUpperCase()}</i>{x.name}</span><strong>{x.approvedSeeds}</strong></Link>)}
              {data && !board.length && <p className="muted">No Seeds have been approved yet.</p>}
            </div>
          </section>
        </div>
      </div>
    </div>
  );
}
