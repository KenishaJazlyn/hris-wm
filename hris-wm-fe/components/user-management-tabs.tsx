"use client";

import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";

export function UserManagementTabs() {
  const pathname = usePathname();
  const search = useSearchParams();
  const active = pathname === "/admin/users" ? "Users" : search.get("tab") === "rbac" ? "RBAC / Permissions" : "Roles";
  const tabs = [
    { label: "Users", href: "/admin/users" },
    { label: "Roles", href: "/admin/roles?tab=roles" },
    { label: "RBAC / Permissions", href: "/admin/roles?tab=rbac" },
  ];
  return <nav className="master-tabs user-management-tabs" aria-label="User Management">{tabs.map(tab => <Link key={tab.label} href={tab.href} className={active === tab.label ? "active" : ""} aria-current={active === tab.label ? "page" : undefined}>{tab.label}</Link>)}</nav>;
}
