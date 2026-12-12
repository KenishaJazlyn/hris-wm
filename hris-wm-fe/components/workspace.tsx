"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { AdminIcon } from "@/components/admin-ui";
import { WMBrand } from "@/components/wm-brand";
import { api, type Notification, type User } from "@/lib/api";

const serviceLinks = [
  { slug: "manpower", label: "Manpower Request", icon: "pages" },
  { slug: "loan", label: "Employee Loan", icon: "catalog" },
  { slug: "ga", label: "General Affairs Request", icon: "settings" },
  { slug: "idp", label: "Individual Development Plan", icon: "articles" },
  { slug: "legal", label: "Legal Request", icon: "pages" },
] as const;

function notificationIcon(type?: string): "users" | "error" | "check" | "catalog" | "categories" | "info" {
  const key = (type ?? "").toLowerCase();
  if (key.includes("reject")) return "error";
  if (key.includes("revision")) return "error";
  if (key.includes("approv")) return "check";
  if (key.includes("review")) return key.startsWith("manpower") ? "users" : "catalog";
  if (key.startsWith("wegrow")) return "categories";
  if (key.startsWith("ga_")) return "catalog";
  return "info";
}

export function Workspace({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [ready, setReady] = useState(false);
  const [collapsed, setCollapsed] = useState(false);
  const [mobile, setMobile] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const [notifications, setNotifications] = useState<Notification[]>([]);
  const [notificationOpen, setNotificationOpen] = useState(false);
  const [accountOpen, setAccountOpen] = useState(false);
  const router = useRouter();
  const pathname = usePathname();
  const reviewView = useSearchParams().get("view") === "review";

  useEffect(() => {
    try { setCollapsed(window.localStorage.getItem("wm-sidebar-collapsed") === "true"); }
    catch { /* storage may be unavailable */ }
  }, []);

  function toggleSidebar() {
    setCollapsed((value) => {
      const next = !value;
      try { window.localStorage.setItem("wm-sidebar-collapsed", String(next)); }
      catch { /* keep the current session usable */ }
      return next;
    });
  }

  useEffect(() => {
    api<User>("auth/session")
      .then((sessionUser) => {
        if (sessionUser.mustChangePassword) {
          router.replace("/set-password");
          return;
        }
        setUser(sessionUser);
      })
      .catch(() => router.replace("/login"))
      .finally(() => setReady(true));
  }, [router]);
  useEffect(() => {
    setMobile(false);
  }, [pathname]);
  const refreshNotifications = () =>
    api<{ items: Notification[] }>("notifications")
      .then((response) =>
        setNotifications(Array.isArray(response?.items) ? response.items : []),
      )
      .catch(() => {});
  async function openNotification(event: React.MouseEvent<HTMLAnchorElement>, item: Notification) {
    event.preventDefault();
    if (!item.readAt) {
      const readAt = new Date().toISOString();
      setNotifications((current) => current.map((notification) => notification.id === item.id ? { ...notification, readAt } : notification));
      try { await api(`notifications/${item.id}/read`, "POST", {}); }
      catch { await refreshNotifications(); }
    }
    router.push(item.targetPath);
  }
  useEffect(() => {
    if (user) refreshNotifications();
  }, [user]);
  useEffect(() => {
    if (!user) return;
    const stream = new EventSource("/api/hris/notifications/stream");
    stream.addEventListener("notification", refreshNotifications);
    return () => stream.close();
  }, [user]);

  async function signOut() {
    if (leaving) return;
    setLeaving(true);
    try {
      await api("auth/logout", "POST", {});
    } catch {
      /* session may already be expired */
    }
    router.replace("/login");
    router.refresh();
  }

  if (!ready || !user)
    return (
      <main className="admin admin-ui admin-session">
        <div className="admin-session-content">
          <WMBrand />
          <p>{ready ? "Mengarahkan ke login…" : "Memeriksa sesi…"}</p>
          <div className="admin-session-track">
            <span />
          </div>
        </div>
      </main>
    );

  const can = (permission: string) =>
    (user.permissions ?? []).includes(permission);
  const canOpenShiftConfiguration = can("system.shifts.view") || can("attendance.manage") || can("user.manage");
  const initials = user.name
    .split(/\s+/)
    .slice(0, 2)
    .map((part) => part[0])
    .join("")
    .toUpperCase();
  const unreadCount = notifications.filter((item) => !item.readAt).length;
  const activeService = (slug: string) => !reviewView && (slug === "manpower" ? pathname.startsWith("/manpower") || pathname.startsWith("/services/manpower") : slug === "ga" ? pathname.startsWith("/ga") || pathname.startsWith("/services/ga") : pathname.startsWith(`/services/${slug}`));
  const activeLabel =
    pathname === "/home"
      ? "Ringkasan"
      : pathname === "/profile"
        ? "Profil saya"
        : pathname === "/attendance"
          ? "Attendance"
          : pathname.startsWith("/admin/shift-configuration")
            ? "Shift Configuration"
        : pathname === "/my-requests"
          ? "Permintaan saya"
          : pathname.startsWith("/my-referrals")
            ? "Referral saya"
            : pathname.startsWith("/wegrow")
              ? "WeGrow"
                  : pathname === "/ga" || pathname.startsWith("/ga/")
                ? "General Affairs Request"
              : pathname === "/admin/users" || pathname === "/admin/roles"
                ? "Manajemen User"
                  : pathname === "/admin/audit"
                    ? "Audit Trail"
                : pathname === "/admin/master-data"
                  ? "Master data"
                  : (serviceLinks.find(
                      (link) => activeService(link.slug),
                    )?.label ?? "Workspace");
  const menu = (
    <>
      <Link
        className="admin-brand-link"
        href="/home"
        aria-label="Beranda People Space"
        onClick={() => setMobile(false)}
      >
        <WMBrand />
      </Link>
      <nav aria-label="Menu People Space">
        <div className="admin-nav-group">
          <p className="admin-nav-label">Ruang Kerja Saya</p>
          {can("requests.read_own") && (
            <Link
              href="/my-requests"
              aria-current={pathname === "/my-requests" ? "page" : undefined}
              onClick={() => setMobile(false)}
            >
              <AdminIcon name="articles" />
              <span className="admin-nav-text">Permintaan saya</span>
              {pathname === "/my-requests" && (
                <span className="admin-nav-dot" />
              )}
            </Link>
          )}
          {can("referrals.read_own") && (
            <Link
              href="/my-referrals"
              aria-current={pathname.startsWith("/my-referrals") && !reviewView ? "page" : undefined}
              onClick={() => setMobile(false)}
            >
              <AdminIcon name="testimonials" />
              <span className="admin-nav-text">Referral saya</span>
              {pathname.startsWith("/my-referrals") && !reviewView && (
                <span className="admin-nav-dot" />
              )}
            </Link>
          )}
        </div>
        {can("employee.services.read") && (
          <div className="admin-nav-group">
            <p className="admin-nav-label">Layanan Karyawan</p>
            {serviceLinks.map((link) => (
              <Link
                key={link.slug}
                href={`/services/${link.slug}`}
                aria-current={
                  activeService(link.slug) ? "page" : undefined
                }
                onClick={() => setMobile(false)}
              >
                <AdminIcon name={link.icon} />
                <span className="admin-nav-text">{link.label}</span>
                {activeService(link.slug) && (
                  <span className="admin-nav-dot" />
                )}
              </Link>
            ))}
          </div>
        )}
        {(can("attendance.read_own") || can("attendance.review") || can("attendance.manage")) && <div className="admin-nav-group"><p className="admin-nav-label">Attendance</p><Link href="/attendance" aria-current={pathname === "/attendance" ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="check" /><span className="admin-nav-text">Presensi &amp; Shift</span>{pathname === "/attendance" && <span className="admin-nav-dot" />}</Link></div>}
        {(canOpenShiftConfiguration || can("system.shifts.create") || can("system.shifts.edit")) && <div className="admin-nav-group admin-nav-shift-configuration"><p className="admin-nav-label">System Administrator</p><Link href="/admin/shift-configuration" aria-current={pathname.startsWith("/admin/shift-configuration") ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="settings" /><span className="admin-nav-text">Shift Configuration</span>{pathname.startsWith("/admin/shift-configuration") && <span className="admin-nav-dot" />}</Link></div>}
        {can("directory.employees.read") && <div className="admin-nav-group"><p className="admin-nav-label">People</p><Link href="/directory" aria-current={pathname.startsWith("/directory") ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="users" /><span className="admin-nav-text">Employee Directory</span>{pathname.startsWith("/directory") && <span className="admin-nav-dot" />}</Link></div>}
        {can("programs.wegrow.read") && (
          <div className="admin-nav-group">
            <p className="admin-nav-label">Program Karyawan</p>
            <Link
              href="/wegrow"
              aria-current={pathname === "/wegrow" ? "page" : undefined}
              onClick={() => setMobile(false)}
            >
              <AdminIcon name="categories" />
              <span className="admin-nav-text">WeGrow</span>
              {pathname === "/wegrow" && <span className="admin-nav-dot" />}
            </Link>
          </div>
        )}
        {(can("wegrow.read_verification_queue") || can("referral.read_queue") || can("legal.read_queue") || can("loan.read_queue") || can("ga.read_queue") || can("manpower.read_queue") || can("idp.read_queue")) && (
          <div className="admin-nav-group">
            <p className="admin-nav-label">Verifikasi &amp; Persetujuan</p>
            {can("manpower.read_queue") && <Link href="/manpower?view=review" aria-current={pathname.startsWith("/manpower") && reviewView ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="pages" /><span className="admin-nav-text">Manpower Review</span>{pathname.startsWith("/manpower") && reviewView && <span className="admin-nav-dot" />}</Link>}
            {can("ga.read_queue") && <Link href="/ga?view=review" aria-current={pathname.startsWith("/ga") && reviewView ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="settings" /><span className="admin-nav-text">General Affairs Review</span>{pathname.startsWith("/ga") && reviewView && <span className="admin-nav-dot" />}</Link>}
            {can("loan.read_queue") && <Link href="/services/loan?view=review" aria-current={pathname.startsWith("/services/loan") && reviewView ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="catalog" /><span className="admin-nav-text">Employee Loan Review</span>{pathname.startsWith("/services/loan") && reviewView && <span className="admin-nav-dot" />}</Link>}
            {can("legal.read_queue") && <Link href="/services/legal?view=review" aria-current={pathname.startsWith("/services/legal") && reviewView ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="pages" /><span className="admin-nav-text">Legal Request Review</span>{pathname.startsWith("/services/legal") && reviewView && <span className="admin-nav-dot" />}</Link>}
            {can("idp.read_queue") && <Link href="/services/idp?view=review" aria-current={pathname.startsWith("/services/idp") && reviewView ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="articles" /><span className="admin-nav-text">IDP Review</span>{pathname.startsWith("/services/idp") && reviewView && <span className="admin-nav-dot" />}</Link>}
            {can("referral.read_queue") && <Link href="/referrals?view=review" aria-current={(pathname.startsWith("/referrals") || pathname.startsWith("/my-referrals") && reviewView) ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="users" /><span className="admin-nav-text">Employee Referral Review</span>{(pathname.startsWith("/referrals") || pathname.startsWith("/my-referrals") && reviewView) && <span className="admin-nav-dot" />}</Link>}
            {can("wegrow.read_verification_queue") && (
            <Link
              href="/wegrow/review"
              aria-current={pathname === "/wegrow/review" ? "page" : undefined}
              onClick={() => setMobile(false)}
            >
              <AdminIcon name="articles" />
              <span className="admin-nav-text">Verifikasi WeGrow</span>
              {pathname === "/wegrow/review" && (
                <span className="admin-nav-dot" />
              )}
            </Link>
            )}
          </div>
        )}
        {can("profile.read_self") && (
          <div className="admin-nav-group">
            <p className="admin-nav-label">Akun Saya</p>
            <Link
              href="/profile"
              aria-current={pathname === "/profile" ? "page" : undefined}
              onClick={() => setMobile(false)}
            >
              <AdminIcon name="settings" />
              <span className="admin-nav-text">Profil Saya</span>
              {pathname === "/profile" && <span className="admin-nav-dot" />}
            </Link>
          </div>
        )}
        {(can("user.manage") || can("role.read") || can("audit.read")) && (
          <div className="admin-nav-group">
            <p className="admin-nav-label">Administrasi</p>
            {(can("user.manage") || can("role.read")) && <Link
              href={can("user.manage") ? "/admin/users" : "/admin/roles"}
              aria-current={pathname === "/admin/users" || pathname.startsWith("/admin/roles") ? "page" : undefined}
              onClick={() => setMobile(false)}
            >
              <AdminIcon name="users" />
              <span className="admin-nav-text">Manajemen User</span>
              {(pathname === "/admin/users" || pathname.startsWith("/admin/roles")) && (
                <span className="admin-nav-dot" />
              )}
            </Link>}
            {can("audit.read") && <Link href="/admin/audit" aria-current={pathname === "/admin/audit" ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="articles" /><span className="admin-nav-text">Audit Trail</span>{pathname === "/admin/audit" && <span className="admin-nav-dot" />}</Link>}
            {can("user.manage") && <Link
              href="/admin/master-data"
              aria-current={
                pathname === "/admin/master-data" ? "page" : undefined
              }
              onClick={() => setMobile(false)}
            >
              <AdminIcon name="catalog" />
              <span className="admin-nav-text">Master data</span>
              {pathname === "/admin/master-data" && (
                <span className="admin-nav-dot" />
              )}
            </Link>}
          </div>
        )}
      </nav>
    </>
  );

  const requiredPermission = pathname.startsWith("/admin/shift-configuration")
    ? (canOpenShiftConfiguration || can("system.shifts.create") || can("system.shifts.edit") ? null : "system.shifts.view")
    : pathname.startsWith("/admin/audit")
    ? "audit.read"
    : pathname.startsWith("/admin/roles")
      ? "role.read"
      : pathname.startsWith("/admin")
        ? "user.manage"
    : pathname === "/attendance"
      ? (can("attendance.read_own") || can("attendance.review") || can("attendance.manage") ? null : "attendance.read_own")
    : pathname.startsWith("/directory")
      ? "directory.employees.read"
    : pathname.startsWith("/manpower") || pathname === "/services/manpower"
      ? reviewView ? "manpower.read_queue" : can("manpower.read_own") ? "manpower.read_own" : "manpower.review"
      : pathname.startsWith("/ga") || pathname === "/services/ga"
        ? reviewView ? "ga.read_queue" : "ga.read_own"
      : pathname.startsWith("/wegrow/review")
        ? "wegrow.read_verification_queue"
        : null;
  const unauthorized = (pathname === "/manpower/new" && (!(user.roles ?? []).includes("line_manager") || !can("manpower.create"))) || (requiredPermission !== null && !can(requiredPermission));
  return (
    <div className="admin admin-ui hris-admin" data-collapsed={collapsed}>
      <a className="admin-skip" href="#admin-content">
        Lewati navigasi
      </a>
      <div className="admin-shell">
        <aside className="sidebar" id="admin-sidebar">{menu}</aside>
        <div className="admin-workspace">
          <header className="admin-topbar">
            <button
              type="button"
              className="admin-sidebar-toggle"
              onClick={toggleSidebar}
              aria-label={collapsed ? "Buka menu navigasi" : "Tutup menu navigasi"}
              aria-expanded={!collapsed}
              aria-controls="admin-sidebar"
              title={collapsed ? "Buka menu navigasi" : "Tutup menu navigasi"}
            >
              <AdminIcon name={collapsed ? "menu" : "collapse"} />
              <span>{collapsed ? "Buka menu" : "Tutup menu"}</span>
            </button>
            <button
              type="button"
              className="admin-icon-button admin-mobile-trigger"
              aria-label="Buka menu"
              aria-expanded={mobile}
              onClick={() => setMobile(true)}
            >
              <AdminIcon name="menu" />
              <span>Menu</span>
            </button>
            <div className="admin-breadcrumb">
              <span>People Space</span>
              <span aria-hidden="true">/</span>
              <strong>{activeLabel}</strong>
            </div>
            <div className="admin-topbar-actions">
              <div className="admin-notifications">
                <button
                  type="button"
                  className="admin-icon-button admin-notification-trigger"
                  popoverTarget="hris-notification-menu"
                  aria-label={`Notifikasi${unreadCount ? `, ${unreadCount} belum dibaca` : ""}`}
                >
                  <AdminIcon name="info" />
                  {unreadCount > 0 && (
                    <span className="admin-notification-count">{unreadCount > 99 ? "99+" : unreadCount}</span>
                  )}
                </button>
                <div
                  id="hris-notification-menu"
                  popover="auto"
                  className="admin-ui admin-notification-menu"
                >
                  <div className="admin-notification-head">
                    <strong>Notifikasi</strong>
                    <span>
                      {unreadCount} belum dibaca
                    </span>
                  </div>
                  {notifications.length === 0 ? (
                    <p className="admin-notification-empty">
                      Belum ada notifikasi.
                    </p>
                  ) : (
                    notifications.slice(0, 8).map((item) => (
                      <Link
                        key={item.id}
                        href={item.targetPath}
                        className={`admin-notification-item ${item.readAt ? "is-read" : "is-unread"}`}
                        onClick={(event) => void openNotification(event, item)}
                      >
                        <span className={`admin-notification-icon type-${(item.notificationType ?? "other").replace(/[^a-z0-9_-]/gi, "-")}`}>
                          <AdminIcon name={notificationIcon(item.notificationType)} />
                        </span>
                        <span>
                          <strong>{item.title}</strong>
                          <small>{item.body}</small>
                          <em>
                            {new Date(item.createdAt).toLocaleString("id-ID", {
                              dateStyle: "medium",
                              timeStyle: "short",
                            })}
                          </em>
                        </span>
                      </Link>
                    ))
                  )}
                </div>
              </div>
              <div className="admin-account">
                <button
                  type="button"
                  className="admin-account-trigger"
                  popoverTarget="hris-account-menu"
                >
                  <span className="admin-avatar">{initials}</span>
                  <span className="admin-account-name">
                    <strong>{user.name}</strong>
                    <small>{user.email}</small>
                  </span>
                  <AdminIcon name="chevron" />
                </button>
                <div
                  id="hris-account-menu"
                  popover="auto"
                  className="admin-ui admin-account-menu"
                >
                  <p>Akun yang sedang digunakan</p>
                  <strong>{user.name}</strong>
                  <span>{user.email}</span>
                  <button
                    type="button"
                    className="btn"
                    disabled={leaving}
                    onClick={signOut}
                  >
                    <AdminIcon name="logout" />
                    Keluar
                  </button>
                </div>
              </div>
            </div>
          </header>
          <main id="admin-content" className="admin-main" tabIndex={-1}>
            <div className="admin-page" key={pathname}>
              {unauthorized ? <UnauthorizedPage /> : children}
            </div>
          </main>
        </div>
      </div>
      <nav className="mobile-bottom-nav" aria-label="Navigasi utama">
        <Link href="/home" aria-current={pathname === "/home" ? "page" : undefined}><AdminIcon name="home" /><span>Home</span></Link>
        <Link href="/attendance" aria-current={pathname === "/attendance" ? "page" : undefined}><AdminIcon name="clock" /><span>Attendance</span></Link>
        <Link href="/wegrow" aria-current={pathname === "/wegrow" || pathname.startsWith("/wegrow/") ? "page" : undefined}><AdminIcon name="sprout" /><span>WeGrow</span></Link>
        <Link href="/profile" aria-current={pathname === "/profile" ? "page" : undefined}><AdminIcon name="person" /><span>Profile</span></Link>
      </nav>
      {mobile && (
        <>
          <button
            type="button"
            className="cms-mobile-scrim"
            aria-label="Tutup menu"
            onClick={() => setMobile(false)}
          />
          <aside className="cms-mobile-drawer">
            <button
              type="button"
              className="admin-icon-button cms-mobile-close"
              aria-label="Tutup menu"
              onClick={() => setMobile(false)}
            >
              <AdminIcon name="close" />
            </button>
            {menu}
          </aside>
        </>
      )}
    </div>
  );
}

export function UnauthorizedPage() {
  return (
    <section className="unauthorized-page" aria-labelledby="unauthorized-title">
      <div className="unauthorized-icon" aria-hidden="true">
        !
      </div>
      <h1 id="unauthorized-title">Halaman ini tidak tersedia</h1>
      <p>
        Anda tidak memiliki izin untuk mengakses halaman ini. Hubungi
        administrator jika akses ini diperlukan.
      </p>
      <Link className="btn primary" href="/home">
        Kembali ke Beranda
      </Link>
    </section>
  );
}

export function PageHeading({
  eyebrow,
  title,
  description,
  action,
}: {
  eyebrow: string;
  title: string;
  description?: string;
  action?: React.ReactNode;
}) {
  return (
    <section className="page-heading page-banner">
      <div className="page-banner-copy">
        <h1>{title}</h1>
        {description && <p className="page-description">{description}</p>}
        {action && <div className="page-banner-actions">{action}</div>}
      </div>
    </section>
  );
}

export function PageBanner({
  eyebrow,
  title,
  description,
  action,
  card,
}: {
  eyebrow?: string;
  title: string;
  description?: string;
  action?: React.ReactNode;
  card?: React.ReactNode;
}) {
  return (
    <section className="wegrow-banner panel shared-page-banner">
      <div>
        <h2>{title}</h2>
        {description && <p>{description}</p>}
        {action}
      </div>
      {card && <div className="wegrow-banner-seed">{card}</div>}
    </section>
  );
}
