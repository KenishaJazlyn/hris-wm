"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { AdminIcon } from "@/components/admin-ui";
import { api, type User } from "@/lib/api";

type HomeData = {
  weGrow: {
    available: boolean;
    activeSeeds?: number;
    message: string;
  } | null;
};

type DirectoryCountResponse = {
  summary?: { active?: number; total?: number };
  pagination?: { totalItems?: number };
  items?: { id: string }[];
};

type ManpowerListResponse = {
  items?: { id: string; approvalStatus?: string; recruitmentStatus?: string }[];
  counts?: {
    total?: number;
    open?: number;
    hold?: number;
    closed?: number;
    notReviewed?: number;
    onProgress?: number;
  };
};

export default function HomePage() {
  const [user, setUser] = useState<User | null>(null);
  const [activeEmployees, setActiveEmployees] = useState<number | null>(null);
  const [manpowerPending, setManpowerPending] = useState<number | null>(null);
  const [manpowerOngoing, setManpowerOngoing] = useState<number | null>(null);
  const [activeSeeds, setActiveSeeds] = useState<number | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = async () => {
    setLoading(true);
    setError("");
    try {
      const [sessionUser, homeData] = await Promise.all([
        api<User>("auth/session"),
        api<HomeData>("home"),
      ]);
      setUser(sessionUser);
      setActiveSeeds(homeData?.weGrow?.activeSeeds ?? 0);

      const perms = new Set(sessionUser.permissions ?? []);
      const canDirectory = perms.has("directory.employees.read");
      const manpowerView = perms.has("manpower.review")
        ? "all"
        : perms.has("manpower.read_queue")
          ? "review"
          : (sessionUser.roles ?? []).includes("line_manager") &&
              perms.has("manpower.read_own") &&
              perms.has("manpower.create")
            ? "own"
            : null;

      const [dirRes, mpRes] = await Promise.all([
        canDirectory
          ? api<DirectoryCountResponse>("directory/employees?status=Active&page=1").catch(() => null)
          : Promise.resolve(null),
        manpowerView
          ? api<ManpowerListResponse>(`manpower/requests?view=${manpowerView}&limit=100`).catch(() => null)
          : Promise.resolve(null),
      ]);

      if (dirRes) {
        setActiveEmployees(
          typeof dirRes.summary?.active === "number"
            ? dirRes.summary.active
            : typeof dirRes.pagination?.totalItems === "number"
              ? dirRes.pagination.totalItems
              : (dirRes.items?.length ?? 0),
        );
      } else {
        setActiveEmployees(null);
      }

      if (mpRes) {
        const items = mpRes.items ?? [];
        setManpowerPending(
          typeof mpRes.counts?.notReviewed === "number"
            ? mpRes.counts.notReviewed
            : items.filter((r) => r.approvalStatus === "Not Reviewed Yet").length,
        );
        setManpowerOngoing(
          typeof mpRes.counts?.open === "number" && typeof mpRes.counts?.hold === "number"
            ? (mpRes.counts.onProgress ?? mpRes.counts.open) + mpRes.counts.hold
            : items.filter(
                (r) =>
                  r.approvalStatus === "On Progress Hiring" &&
                  (r.recruitmentStatus === "On Progress Hiring" || r.recruitmentStatus === "On Hold"),
              ).length,
        );
      } else {
        setManpowerPending(null);
        setManpowerOngoing(null);
      }
    } catch (e) {
      setError((e as Error).message || "Gagal memuat data beranda.");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
  }, []);

  const perms = new Set(user?.permissions ?? []);
  const canDirectory = perms.has("directory.employees.read");
  const canManpower =
    perms.has("manpower.read_own") ||
    perms.has("manpower.read_queue") ||
    perms.has("manpower.review");
  const canWeGrow = perms.has("programs.wegrow.read");
  const canAdmin =
    perms.has("branch.manage") ||
    perms.has("user.manage") ||
    perms.has("system.shifts.view") ||
    perms.has("audit.read");

  const adminHref = perms.has("user.manage")
    ? "/admin/users"
    : perms.has("branch.manage")
      ? "/admin/master-data"
      : perms.has("system.shifts.view")
        ? "/admin/shift-configuration"
        : "/admin/audit";

  const tiles = [
    canDirectory
      ? {
          key: "directory",
          name: "Employee Directory",
          desc: "Direktori dan master data karyawan, profil, organization chart, serta impor data.",
          href: "/directory",
          icon: "users" as const,
        }
      : null,
    canManpower
      ? {
          key: "manpower",
          name: "Manpower Request",
          desc: "Ajukan dan kelola kebutuhan tenaga kerja melalui status intake HR tanpa Candidate Pipeline.",
          href: "/manpower",
          icon: "pages" as const,
        }
      : null,
    canWeGrow
      ? {
          key: "wegrow",
          name: "WeGrow",
          desc: "Aktivitas karyawan, Seeds, dan leaderboard. HR dapat mengakses verification & rules.",
          href: "/wegrow",
          icon: "sprout" as const,
        }
      : null,
    canAdmin
      ? {
          key: "admin",
          name: "System Administrator",
          desc: "Branch Management, User Management (Users, Roles, RBAC), dan Audit Trail.",
          href: adminHref,
          icon: "settings" as const,
        }
      : null,
  ].filter((item): item is NonNullable<typeof item> => item !== null);

  return (
    <section className="v58-home">
      <div className="v58-home-hero">
        <div>
          <span className="v58-home-kicker">WM CENTER · PEOPLE SPACE</span>
          <h1>People Space</h1>
          <p>
            Ruang kerja dengan fokus pada master karyawan, kebutuhan Manpower, dan
            WeGrow. System Administrator tersedia sesuai permission.
          </p>
        </div>
        <span className="v58-home-chip">CORE MODULES · MVP</span>
      </div>

      <div className="v58-home-overview">
        {canDirectory && (
          <div className="v58-mini-stat">
            <span>Karyawan aktif</span>
            <strong>{activeEmployees ?? "—"}</strong>
            <span>Employee Directory</span>
          </div>
        )}
        {canManpower && (
          <>
            <div className="v58-mini-stat">
              <span>Manpower menunggu HR</span>
              <strong>{manpowerPending ?? "—"}</strong>
              <span>Not Reviewed Yet</span>
            </div>
            <div className="v58-mini-stat">
              <span>Manpower berjalan / Hold</span>
              <strong>{manpowerOngoing ?? "—"}</strong>
              <span>On Progress &amp; On Hold</span>
            </div>
          </>
        )}
        <div className="v58-mini-stat">
          <span>My Active Seeds</span>
          <strong>{activeSeeds ?? "—"}</strong>
          <span>WeGrow</span>
        </div>
      </div>

      <h2 className="v92-quick-title">Quick Access</h2>

      {error ? (
        <div className="panel cms-home-message" role="alert">
          <strong>Unable to load data</strong>
          <p>{error}</p>
          <button type="button" className="btn" onClick={() => void load()} style={{ marginTop: 12 }}>
            Try again
          </button>
        </div>
      ) : loading ? (
        <div className="panel admin-loading-state">
          <span>Memuat workspace…</span>
          <div className="admin-skeleton" />
          <div className="admin-skeleton" />
        </div>
      ) : tiles.length ? (
        <div className="v58-home-grid">
          {tiles.map((tile) => (
            <Link key={tile.key} href={tile.href} className="v58-service">
              <div className="v58-tile-icon">
                <AdminIcon name={tile.icon} />
              </div>
              <div>
                <h3>{tile.name}</h3>
                <p>{tile.desc}</p>
                <b>Buka modul →</b>
              </div>
            </Link>
          ))}
        </div>
      ) : (
        <div className="panel cms-home-message">
          <strong>No menus available for this account</strong>
          <p>Menus will appear when access is granted.</p>
        </div>
      )}
    </section>
  );
}
