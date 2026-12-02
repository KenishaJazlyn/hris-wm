"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { AdminIcon } from "@/components/admin-ui";
import { WMBrand } from "@/components/wm-brand";
import { api, type User } from "@/lib/api";

const serviceLinks = [
  { slug: "manpower", label: "Manpower Request", icon: "pages" },
  { slug: "loan", label: "Employee Loan", icon: "catalog" },
  { slug: "ga", label: "General Affairs Request", icon: "settings" },
  { slug: "idp", label: "Individual Development Plan", icon: "articles" },
  { slug: "legal", label: "Legal Request", icon: "pages" },
] as const;

export function Workspace({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [ready, setReady] = useState(false);
  const [collapsed, setCollapsed] = useState(false);
  const [mobile, setMobile] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const router = useRouter();
  const pathname = usePathname();

  useEffect(() => {
    api<User>("auth/session").then(setUser).catch(() => router.replace("/login")).finally(() => setReady(true));
  }, [router]);
  useEffect(() => { setMobile(false); }, [pathname]);

  async function signOut() {
    if (leaving) return;
    setLeaving(true);
    try { await api("auth/logout", "POST", {}); } catch { /* session may already be expired */ }
    router.replace("/login");
    router.refresh();
  }

  if (!ready || !user) return <main className="admin admin-ui admin-session"><div className="admin-session-content"><WMBrand /><p>{ready ? "Mengarahkan ke login…" : "Memeriksa sesi…"}</p><div className="admin-session-track"><span /></div></div></main>;

  const can = (permission: string) => (user.permissions ?? []).includes(permission);
  const initials = user.name.split(/\s+/).slice(0, 2).map((part) => part[0]).join("").toUpperCase();
  const activeLabel = pathname === "/home" ? "Ringkasan" : pathname === "/profile" ? "Profil saya" : pathname === "/my-requests" ? "Permintaan saya" : pathname === "/my-referrals" ? "Referral saya" : pathname === "/wegrow" ? "WeGrow" : pathname === "/admin/users" ? "Manajemen user" : serviceLinks.find((link) => pathname === `/services/${link.slug}`)?.label ?? "Workspace";
  const menu = <>
    <Link className="admin-brand-link" href="/home" aria-label="Beranda People Space" onClick={() => setMobile(false)}><WMBrand /></Link>
    <nav aria-label="Menu People Space">
      <div className="admin-nav-group">
        <p className="admin-nav-label">Workspace</p>
        <Link href="/home" aria-current={pathname === "/home" ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="home" /><span className="admin-nav-text">Ringkasan</span>{pathname === "/home" && <span className="admin-nav-dot" />}</Link>
        {can("requests.read_own") && <Link href="/my-requests" aria-current={pathname === "/my-requests" ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="articles" /><span className="admin-nav-text">Permintaan saya</span>{pathname === "/my-requests" && <span className="admin-nav-dot" />}</Link>}
        {can("referrals.read_own") && <Link href="/my-referrals" aria-current={pathname === "/my-referrals" ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="testimonials" /><span className="admin-nav-text">Referral saya</span>{pathname === "/my-referrals" && <span className="admin-nav-dot" />}</Link>}
      </div>
      {can("employee.services.read") && <div className="admin-nav-group"><p className="admin-nav-label">Layanan karyawan</p>{serviceLinks.map((link) => <Link key={link.slug} href={`/services/${link.slug}`} aria-current={pathname === `/services/${link.slug}` ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name={link.icon} /><span className="admin-nav-text">{link.label}</span>{pathname === `/services/${link.slug}` && <span className="admin-nav-dot" />}</Link>)}</div>}
      <div className="admin-nav-group"><p className="admin-nav-label">Akun & program</p>{can("programs.wegrow.read") && <Link href="/wegrow" aria-current={pathname === "/wegrow" ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="categories" /><span className="admin-nav-text">WeGrow</span>{pathname === "/wegrow" && <span className="admin-nav-dot" />}</Link>}{can("profile.read_self") && <Link href="/profile" aria-current={pathname === "/profile" ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="settings" /><span className="admin-nav-text">Profil saya</span>{pathname === "/profile" && <span className="admin-nav-dot" />}</Link>}</div>
      {can("user.manage") && <div className="admin-nav-group"><p className="admin-nav-label">Administrasi</p><Link href="/admin/users" aria-current={pathname === "/admin/users" ? "page" : undefined} onClick={() => setMobile(false)}><AdminIcon name="users" /><span className="admin-nav-text">Manajemen user</span>{pathname === "/admin/users" && <span className="admin-nav-dot" />}</Link></div>}
    </nav>
    <div className="admin-sidebar-bottom"><button type="button" className="admin-collapse" onClick={() => setCollapsed((value) => !value)} aria-label={collapsed ? "Perluas sidebar" : "Ringkas sidebar"}><AdminIcon name="collapse" /><span className="admin-nav-text">Ringkas sidebar</span></button></div>
  </>;

  return <div className="admin admin-ui hris-admin" data-collapsed={collapsed}>
    <a className="admin-skip" href="#admin-content">Lewati navigasi</a>
    <div className="admin-shell">
      <aside className="sidebar">{menu}</aside>
      <div className="admin-workspace">
        <header className="admin-topbar">
          <button type="button" className="admin-icon-button admin-mobile-trigger" aria-label="Buka menu" aria-expanded={mobile} onClick={() => setMobile(true)}><AdminIcon name="menu" /></button>
          <div className="admin-breadcrumb"><span>People Space</span><span aria-hidden="true">/</span><strong>{activeLabel}</strong></div>
          <div className="admin-account"><button type="button" className="admin-account-trigger" popoverTarget="hris-account-menu"><span className="admin-avatar">{initials}</span><span className="admin-account-name"><strong>{user.name}</strong><small>{user.email}</small></span><AdminIcon name="chevron" /></button>
            <div id="hris-account-menu" popover="auto" className="admin-ui admin-account-menu"><p>Akun yang sedang digunakan</p><strong>{user.name}</strong><span>{user.email}</span><button type="button" className="btn" disabled={leaving} onClick={signOut}><AdminIcon name="logout" />Keluar</button></div>
          </div>
        </header>
        <main id="admin-content" className="admin-main" tabIndex={-1}><div className="admin-page" key={pathname}>{children}</div></main>
      </div>
    </div>
    {mobile && <><button type="button" className="cms-mobile-scrim" aria-label="Tutup menu" onClick={() => setMobile(false)} /><aside className="cms-mobile-drawer"><button type="button" className="admin-icon-button cms-mobile-close" aria-label="Tutup menu" onClick={() => setMobile(false)}><AdminIcon name="close" /></button>{menu}</aside></>}
  </div>;
}

export function PageHeading({ eyebrow, title, description, action }: { eyebrow: string; title: string; description?: string; action?: React.ReactNode }) {
  return <div className="page-heading"><div>{eyebrow && <p className="eyebrow">{eyebrow}</p>}<h1>{title}</h1>{description && <p className="page-description">{description}</p>}</div>{action}</div>;
}
