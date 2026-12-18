"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { AdminIcon } from "@/components/admin-ui";
import { WMBrand } from "@/components/wm-brand";
import { api, type Notification, type User } from "@/lib/api";
import { useIsMobile } from "@/lib/use-is-mobile";

const serviceLinks = [
  { slug: "manpower", label: "Manpower Request", icon: "pages" },
  { slug: "loan", label: "Employee Loan", icon: "catalog" },
  { slug: "ga", label: "General Affairs Request", icon: "settings" },
  { slug: "idp", label: "Individual Development Plan", icon: "articles" },
  { slug: "legal", label: "Legal Request", icon: "pages" },
] as const;

export function navigationForUser(user: User) {
  const permissions = new Set(user.permissions ?? []);
  const canAny = (...keys: string[]) => keys.some((permission) => permissions.has(permission));
  return [
    { group: "EMPLOYEE DATA", label: "Employee Directory", href: "/directory", icon: "users" as const, description: "Cari informasi karyawan.", visible: canAny("directory.employees.read") },
    { group: "EMPLOYEE DATA", label: "My Profile", href: "/profile", icon: "person" as const, description: "Lihat dan perbarui profil Anda.", visible: canAny("profile.read_self") && !(user.roles ?? []).includes("superadmin") },
    { group: "EMPLOYEE SERVICES", label: "Manpower Request", href: "/manpower", icon: "pages" as const, description: "Ajukan atau tinjau kebutuhan tenaga kerja.", visible: canAny("manpower.read_own", "manpower.read_queue", "manpower.review") },
    { group: "TIME MANAGEMENT", label: "Attendance", href: "/attendance", icon: "clock" as const, description: "Lihat kehadiran dan jadwal kerja.", visible: canAny("attendance.read_own", "attendance.review", "attendance.manage") },
    { group: "EMPLOYEE PROGRAMS", label: "WeGrow", href: "/wegrow", icon: "sprout" as const, description: "Ikuti program pengembangan.", visible: canAny("programs.wegrow.read") },
    { group: "SYSTEM ADMINISTRATOR", label: "Branch Management", href: "/admin/master-data", icon: "catalog" as const, description: "Kelola data cabang perusahaan.", visible: canAny("branch.manage") },
    { group: "SYSTEM ADMINISTRATOR", label: "User Management", href: "/admin/users", icon: "users" as const, description: "Kelola akun dan akses pengguna.", visible: canAny("user.manage") },
    { group: "SYSTEM ADMINISTRATOR", label: "Shift Configuration", href: "/admin/shift-configuration", icon: "settings" as const, description: "Atur jadwal dan shift kerja.", visible: canAny("system.shifts.view", "system.shifts.create", "system.shifts.edit", "attendance.manage", "user.manage") },
    { group: "SYSTEM ADMINISTRATOR", label: "Audit Trail", href: "/admin/audit", icon: "articles" as const, description: "Tinjau aktivitas sistem.", visible: canAny("audit.read") },
  ].filter((item) => item.visible).map(({ visible: _visible, ...item }) => item);
}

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
  const router = useRouter();
  const pathname = usePathname();
  const reviewView = useSearchParams().get("view") === "review";
  const isMobile = useIsMobile();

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
  async function markNotificationRead(event: React.MouseEvent<HTMLButtonElement>, item: Notification) {
    event.preventDefault();
    event.stopPropagation();
    if (item.readAt) return;
    const readAt = new Date().toISOString();
    setNotifications((current) => current.map((notification) => notification.id === item.id ? { ...notification, readAt } : notification));
    try { await api(`notifications/${item.id}/read`, "POST", {}); }
    catch { await refreshNotifications(); }
  }
  async function markAllNotificationsRead() {
    if (unreadCount === 0) return;
    const readAt = new Date().toISOString();
    setNotifications((current) => current.map((notification) => (notification.readAt ? notification : { ...notification, readAt })));
    try { await api("notifications/read-all", "POST", {}); }
    catch { await refreshNotifications(); }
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
      ? "People Space"
      : pathname === "/profile"
        ? "My Profile"
        : pathname.startsWith("/directory")
          ? "Employee Directory"
          : pathname.startsWith("/manpower")
            ? "Manpower Request"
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
                ? "User Management"
                  : pathname === "/admin/audit"
                    ? "Audit Trail"
                : pathname === "/admin/master-data"
                  ? "Branch Management"
                  : (serviceLinks.find(
                      (link) => activeService(link.slug),
                    )?.label ?? "Workspace");
  const roles = user.roles ?? [];
  const primaryRole = roles.includes("superadmin") ? "superadmin"
    : roles.includes("hr_staff") ? "hr_staff"
    : roles.includes("ga_staff") ? "ga_staff"
    : roles.includes("line_manager") ? "line_manager"
    : "employee";
  const navigation = navigationForUser(user);
  const groupedNavigation = navigation.reduce<{ group: string; items: typeof navigation }[]>((acc, item) => {
    const existing = acc.find((entry) => entry.group === item.group);
    if (existing) existing.items.push(item);
    else acc.push({ group: item.group, items: [item] });
    return acc;
  }, []);
  const isActive = (href: string) => pathname === href || (href !== "/manpower" && href !== "/profile" && pathname.startsWith(`${href}/`)) || (href === "/manpower" && pathname.startsWith("/manpower"));
  const menu = (
    <>
      <Link className="admin-brand-link" href="/home" aria-label="Beranda People Space" onClick={() => setMobile(false)}><WMBrand /></Link>
      <nav aria-label="Menu People Space">
        {groupedNavigation.map((section) => (
          <div key={section.group}>
            <div className="nav-label">{section.group}</div>
            <div className="admin-nav-group">
              {section.items.map((item) => (
                <Link key={item.href} href={item.href} aria-current={isActive(item.href) ? "page" : undefined} onClick={() => setMobile(false)}>
                  <AdminIcon name={item.icon} />
                  <span className="admin-nav-text">{item.label}</span>
                  {isActive(item.href) && <span className="admin-nav-dot" />}
                </Link>
              ))}
            </div>
          </div>
        ))}
      </nav>
      <div className="sidebar-bottom">
        <div className="pill">● People Space</div>
        <p>WM Center · Employee Hub</p>
        <button type="button" className="btn sm" disabled={leaving} onClick={signOut}>
          <AdminIcon name="logout" />
          Sign out
        </button>
      </div>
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
        ? (can("wegrow.read_verification_queue") || can("wegrow.verify") || can("wegrow.configure") ? null : "wegrow.read_verification_queue")
        : null;
  const unauthorized = (pathname === "/manpower/new" && (!(user.roles ?? []).includes("line_manager") || !can("manpower.create"))) || (requiredPermission !== null && !can(requiredPermission));
  const isAdminAccount = roles.includes("superadmin");
  const isDesktopOnlyOnMobile =
    isMobile &&
    (pathname.startsWith("/admin") ||
      pathname.startsWith("/wegrow/review") ||
      pathname === "/directory/new" ||
      /^\/directory\/[^/]+\/edit$/.test(pathname) ||
      ((pathname.startsWith("/manpower") || pathname === "/services/manpower") &&
        (reviewView || !roles.includes("line_manager"))));
  const firstName = user.name.trim().split(/\s+/)[0] || "User";
  const mobileGreeting = primaryRole === "superadmin" ? "Welcome, Superadmin" : `Hi, ${firstName}!`;
  const isHomeRoute = pathname === "/home";
  const roleDisplayLabel = roles.includes("superadmin")
    ? "Superadmin"
    : roles.includes("hr_staff")
      ? "Employee + HR Staff"
      : roles.includes("ga_staff")
        ? "Employee + GA Staff"
        : roles.includes("line_manager")
          ? "Line Manager"
          : "Employee";

  return (
    <div className={`admin admin-ui hris-admin${isHomeRoute ? " is-home-route" : ""}`}>
      <a className="admin-skip" href="#admin-content">
        Lewati navigasi
      </a>
      <div className="admin-shell">
        <aside className="sidebar" id="admin-sidebar">{menu}</aside>
        <div className="admin-workspace">
          <header className="admin-topbar">
            <div className="admin-topbar-left">
              <Link href="/home" className="v115-home-logo" aria-label="People Space Home" title="Home">
                <img src="/brand/download.png" alt="WM Center" />
              </Link>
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
              <div className="v92-home-greeting">
                <small>People Space</small>
                <h1>{mobileGreeting}</h1>
              </div>
              <div className="admin-breadcrumb">
                <span>WM Center</span>
                <span aria-hidden="true">/</span>
                <strong>{activeLabel}</strong>
              </div>
              <span className="v99-page-title">{activeLabel}</span>
            </div>
            <div className="admin-topbar-actions">
              <div className="admin-notifications">
                <button
                  type="button"
                  className="admin-icon-button admin-notification-trigger v23-bell"
                  popoverTarget="hris-notification-menu"
                  aria-label={`Notifikasi${unreadCount ? `, ${unreadCount} belum dibaca` : ""}`}
                >
                  <AdminIcon name="bell" />
                  <span className="v23-bell-label">Notifikasi</span>
                  {unreadCount > 0 && (
                    <span className="v23-unread">{unreadCount > 99 ? "99+" : unreadCount}</span>
                  )}
                </button>
                <div
                  id="hris-notification-menu"
                  popover="auto"
                  className="admin-ui admin-notification-menu"
                >
                  <div className="admin-notification-head">
                    <div>
                      <strong>Notifikasi</strong>
                      <span>
                        {unreadCount ? ` · ${unreadCount} belum dibaca` : ""}
                      </span>
                    </div>
                    <button
                      type="button"
                      className="admin-notification-mark-all"
                      disabled={unreadCount === 0}
                      onClick={() => void markAllNotificationsRead()}
                    >
                      Tandai semua dibaca
                    </button>
                  </div>
                  {notifications.length === 0 ? (
                    <p className="admin-notification-empty">
                      Belum ada notifikasi.
                    </p>
                  ) : (
                    notifications.slice(0, 8).map((item) => (
                      <div
                        key={item.id}
                        className={`admin-notification-item ${item.readAt ? "is-read" : "is-unread"}`}
                      >
                        <span className={`admin-notification-icon type-${(item.notificationType ?? "other").replace(/[^a-z0-9_-]/gi, "-")}`}>
                          <AdminIcon name={notificationIcon(item.notificationType)} />
                        </span>
                        <Link href={item.targetPath} className="admin-notification-content" onClick={(event) => void openNotification(event, item)}>
                          <strong>{item.title}</strong>
                          <small>{item.body}</small>
                          <em>
                            {new Date(item.createdAt).toLocaleString("id-ID", {
                              dateStyle: "medium",
                              timeStyle: "short",
                            })}
                          </em>
                        </Link>
                        {!item.readAt && <button type="button" className="admin-notification-mark-read" aria-label={`Tandai ${item.title} sudah dibaca`} title="Tandai sudah dibaca" onClick={(event) => void markNotificationRead(event, item)}><AdminIcon name="check" /><span>Dibaca</span></button>}
                      </div>
                    ))
                  )}
                </div>
              </div>
              <span className="ps-role-tag">{roleDisplayLabel}</span>
              <div className="admin-account">
                <button
                  type="button"
                  className="admin-account-trigger ps-avatar-trigger"
                  popoverTarget="hris-account-menu"
                  aria-label={`Akun ${user.name}`}
                  title={`${user.name} (${user.email})`}
                >
                  <span className="admin-avatar">{initials}</span>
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
              {unauthorized ? <UnauthorizedPage /> : isDesktopOnlyOnMobile ? <DesktopOnlyPage /> : children}
            </div>
          </main>
        </div>
      </div>
      {isAdminAccount ? (
        <nav className="mobile-bottom-nav is-admin-nav" aria-label="Navigasi utama">
          <Link href="/home" aria-current={pathname === "/home" ? "page" : undefined}>
            <AdminIcon name="home" />
            <span>Home</span>
          </Link>
          <button
            type="button"
            className={mobile || pathname !== "/home" ? "is-active" : undefined}
            aria-expanded={mobile}
            onClick={() => setMobile(true)}
          >
            <AdminIcon name="menu" />
            <span>Menu</span>
          </button>
        </nav>
      ) : (
        <nav className="mobile-bottom-nav" aria-label="Navigasi utama">
          <Link href="/home" aria-current={pathname === "/home" ? "page" : undefined}>
            <AdminIcon name="home" />
            <span>Home</span>
          </Link>
          <Link href="/attendance" aria-current={isActive("/attendance") ? "page" : undefined}>
            <AdminIcon name="clock" />
            <span>Attendance</span>
          </Link>
          <Link href="/wegrow" aria-current={isActive("/wegrow") ? "page" : undefined}>
            <AdminIcon name="sprout" />
            <span>WeGrow</span>
          </Link>
          <Link href="/profile" aria-current={isActive("/profile") ? "page" : undefined}>
            <AdminIcon name="person" />
            <span>Profile</span>
          </Link>
        </nav>
      )}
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

export function DesktopOnlyPage() {
  return (
    <section className="desktop-only-notice" role="status">
      <h2>Tersedia di Desktop</h2>
      <p>
        Halaman manajemen dan administrasi ini hanya tersedia pada tampilan
        desktop.
      </p>
      <Link className="btn primary" href="/home">
        Kembali ke Home
      </Link>
    </section>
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
  eyebrow: _eyebrow,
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
      </div>
      {action && <div className="page-banner-actions">{action}</div>}
    </section>
  );
}

export function PageBanner({
  eyebrow: _eyebrow,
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
      </div>
      {action}
      {card && <div className="wegrow-banner-seed">{card}</div>}
    </section>
  );
}
