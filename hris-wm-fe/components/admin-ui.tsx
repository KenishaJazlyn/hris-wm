import type { ReactNode } from "react";

const paths = {
  calendar: "M7 3v3m10-3v3M4 9h16M5 5h14a1 1 0 0 1 1 1v13H4V6a1 1 0 0 1 1-1Zm3 8h.01M12 13h.01M16 13h.01M8 17h.01M12 17h.01",
  home: "M3 10 12 3l9 7v11h-6v-7H9v7H3Z",
  clock: "M12 8v4l3 2m6-2a9 9 0 1 1-18 0 9 9 0 0 1 18 0Z",
  sprout: "M12 21v-9m0 4C5 16 3 11 3 6c5 0 9 2 9 7m0-1c0-5 3-8 8-9 0 5-2 9-8 9Z",
  person: "M20 21v-2a7 7 0 0 0-14 0v2m7-11a4 4 0 1 0 0-8 4 4 0 0 0 0 8Z",
  pages: "M14 2H5v20h14V7Zm0 0v5h5M8 12h8M8 16h8",
  navigation: "M4 5h16M4 12h10M4 19h16m-3-10 3 3-3 3",
  articles: "M4 3h16v18H4Zm4 5h8M8 12h8M8 16h5",
  categories: "M3 3h7v7H3Zm11 0h7v7h-7ZM3 14h7v7H3Zm11 0h7v7h-7Z",
  promotions: "m3 11 8-8h9v9l-8 8Zm12-4h.01",
  testimonials: "M4 4h16v12H9l-5 4Zm4 5h8M8 12h5",
  media: "M3 3h18v18H3Zm0 14 6-6 4 4 3-3 5 5M15 7h.01",
  catalog: "m3 7 9-4 9 4-9 4Zm0 0v10l9 4 9-4V7M12 11v10",
  settings:
    "M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8ZM12 2v3m0 14v3M2 12h3m14 0h3M5 5l2 2m10 10 2 2M5 19l2-2M17 7l2-2",
  arrow: "M7 17 17 7M7 7h10v10",
  menu: "M4 6h16M4 12h16M4 18h16",
  close: "m6 6 12 12M6 18 18 6",
  chevron: "m8 10 4 4 4-4",
  collapse: "M9 3v18M3 3h18v18H3Zm8 9h7m-3-3-3 3 3 3",
  logout: "M9 3H3v18h6m6-14 5 5-5 5M8 12h12",
  check: "m5 12 4 4L19 6",
  hourglass: "M6 2h12M6 22h12M7 2v4l5 6 5-6V2M7 22v-4l5-6 5 6v4",
  error: "M12 8v5m0 3h.01M12 3 2 21h20Z",
  info: "M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4",
  bell: "M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4",
  trash: "M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7",
  search: "M11 3a8 8 0 1 0 0 16 8 8 0 0 0 0-16Zm6 14 5 5",
  users: "M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2m7-8a4 4 0 1 0 0-8 4 4 0 0 0 0 8Zm7-3a4 4 0 0 1 3 4v2",
  edit: "M4 20h4L19 9l-4-4L4 16v4ZM13 6l4 4",
  assign: "M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2m7-8a4 4 0 1 0 0-8 4 4 0 0 0 0 8m8 3v6m-3-3h6",
  activate: "M5 12h14m-6-6 6 6-6 6",
  deactivate: "M5 12h14",
  more: "M12 5h.01M12 12h.01M12 19h.01",
} as const;

export function AdminIcon({
  name,
  className = "",
}: {
  name: keyof typeof paths;
  className?: string;
}) {
  return (
    <svg
      className={"admin-icon " + className}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.65"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {name === "more" ? <><circle cx="12" cy="5" r="1.55" fill="currentColor" stroke="none" /><circle cx="12" cy="12" r="1.55" fill="currentColor" stroke="none" /><circle cx="12" cy="19" r="1.55" fill="currentColor" stroke="none" /></> : <path d={paths[name]} />}
    </svg>
  );
}

export function PendingButton({
  busy,
  children,
  pending = "Menyimpan…",
  ...props
}: React.ButtonHTMLAttributes<HTMLButtonElement> & {
  busy: boolean;
  children: ReactNode;
  pending?: string;
}) {
  return (
    <button {...props} disabled={busy || props.disabled} aria-busy={busy}>
      {busy && <span className="admin-spinner" aria-hidden="true" />}
      {busy ? pending : children}
    </button>
  );
}

export function LoadingState({ label = "Memuat konten…" }: { label?: string }) {
  return (
    <div className="admin-loading-state" role="status">
      <span>{label}</span>
      <div className="admin-skeleton" />
      <div className="admin-skeleton" />
      <div className="admin-skeleton short" />
    </div>
  );
}

export function TableLoadingState({ columns = 5, rows = 5 }: { columns?: number; rows?: number }) {
  return <div className="table-loading-state" role="status" aria-label="Memuat tabel">
    {Array.from({ length: rows }).map((_, row) => <div className="table-loading-row" key={row}>{Array.from({ length: columns }).map((__, column) => <span key={column} />)}</div>)}
  </div>;
}

export function KpiLoadingState({ count = 4 }: { count?: number }) {
  return <div className="kpi-loading-state" role="status" aria-label="Memuat ringkasan">
    {Array.from({ length: count }).map((_, index) => <div className="kpi-loading-card" key={index}><span /><span /><span /></div>)}
  </div>;
}

export function EmptyState({
  title,
  children,
}: {
  title: string;
  children?: ReactNode;
}) {
  return (
    <div className="admin-empty">
      <AdminIcon name="search" />
      <h3>{title}</h3>
      <p className="muted">
        {children || "Ubah pencarian atau tambahkan konten baru."}
      </p>
    </div>
  );
}

export function StatusBadge({
  active,
  on = "Terbit",
  off = "Draft",
}: {
  active?: boolean | null;
  on?: string;
  off?: string;
}) {
  return (
    <span className="idp-status-badge" data-tone={active ? "success" : "neutral"}>
      {active ? on : off}
    </span>
  );
}

export function ConfirmationModal({
  title,
  description,
  confirmLabel = "Konfirmasi",
  busy = false,
  confirmDisabled = false,
  children,
  onCancel,
  onConfirm,
}: {
  title: string;
  description: string;
  confirmLabel?: string;
  busy?: boolean;
  confirmDisabled?: boolean;
  children?: ReactNode;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  return <div className="admin-modal-backdrop" role="presentation" onClick={() => !busy && onCancel()}><section className={`admin-modal manpower-confirm-modal ${children ? "confirmation-with-content" : ""}`} role="dialog" aria-modal="true" aria-labelledby="confirmation-modal-title" onClick={(event) => event.stopPropagation()}><div className="admin-modal-head"><div><h2 id="confirmation-modal-title">{title}</h2></div><button type="button" className="admin-icon-button" disabled={busy} onClick={onCancel} aria-label="Tutup dialog">×</button></div><p className="manpower-confirm-description">{description}</p>{children}<div className="admin-modal-actions"><button type="button" className="btn" disabled={busy} onClick={onCancel}>Batal</button><button type="button" className="btn primary" disabled={busy || confirmDisabled} onClick={onConfirm}>{busy ? "Memproses…" : confirmLabel}</button></div></section></div>;
}

export function ActionButton({
  variant = "neutral",
  children,
  icon,
  iconOnly = false,
  ...props
}: React.ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: "edit" | "activate" | "deactivate" | "delete" | "neutral";
  icon?: keyof typeof paths;
  iconOnly?: boolean;
}) {
  return <button {...props} type={props.type ?? "button"} className={`action-button action-button-${variant} ${iconOnly ? "action-button-icon-only" : ""} ${props.className ?? ""}`} aria-label={iconOnly ? (props["aria-label"] ?? String(children)) : props["aria-label"]}>{icon && <AdminIcon name={icon} />}{!iconOnly && children}</button>;
}
