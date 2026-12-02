export function WMBrand({ subtitle = "People workspace" }: { subtitle?: string }) {
  return <span className="admin-brand">
    <span className="admin-brand-mark"><img src="/brand/wm-center-logo.png" width="44" height="44" alt="" /></span>
    <span className="admin-brand-copy"><strong>WM CENTER</strong><small>{subtitle}</small></span>
  </span>;
}
