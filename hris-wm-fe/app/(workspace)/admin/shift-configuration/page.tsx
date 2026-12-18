"use client";

import { useCallback, useEffect, useState } from "react";
import { AdminIcon, EmptyState } from "@/components/admin-ui";
import { PageBanner } from "@/components/workspace";
import { api, type User } from "@/lib/api";

type ShiftType = { id: string; code: string; name: string; start: string; end: string; off: boolean; locked: boolean; version: number };
const blank = { code: "", name: "", start: "09:00", end: "17:00", off: false };

export default function ShiftConfigurationPage() {
  const [user, setUser] = useState<User | null>(null);
  const [items, setItems] = useState<ShiftType[]>([]);
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState<ShiftType | null>(null);
  const [form, setForm] = useState(blank);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [mobile, setMobile] = useState(false);
  const can = (permission: string) => !!user?.permissions.includes(permission);
  const canView = can("system.shifts.view");
  const canCreate = can("system.shifts.create");
  const canEdit = can("system.shifts.edit");
  const load = useCallback(async () => {
    setLoading(true);
    try { const result = await api<{ items: ShiftType[] }>("attendance/shift-types"); setItems(result.items); }
    catch (e) { setError(e instanceof Error ? e.message : "Gagal memuat katalog shift."); }
    finally { setLoading(false); }
  }, []);

  useEffect(() => {
    api<User>("auth/session").then(setUser).catch(() => setUser(null));
    const media = window.matchMedia("(max-width: 760px)");
    const sync = () => setMobile(media.matches);
    sync(); media.addEventListener("change", sync);
    return () => media.removeEventListener("change", sync);
  }, []);
  useEffect(() => { if (user && canView) void load(); }, [user, canView, load]);

  function showForm(item?: ShiftType) {
    if (item && !canEdit) return;
    if (!item && !canCreate) return;
    setEditing(item ?? null);
    setForm(item ? { code: item.code, name: item.name, start: item.start, end: item.end, off: item.off } : blank);
    setError(""); setOpen(true);
  }
  async function save() {
    if (editing ? !canEdit : !canCreate) return;
    const code = form.code.trim().toUpperCase();
    if (!/^[A-Z]$/.test(code) || !form.name.trim() || (!form.off && (!form.start || !form.end || form.end <= form.start))) {
      setError("Isi kode satu huruf, nama, dan jam selesai setelah jam mulai. Overnight belum didukung."); return;
    }
    setBusy(true); setError("");
    try {
      await api(editing ? `attendance/shift-types/${editing.id}` : "attendance/shift-types", editing ? "PATCH" : "POST", { ...form, code, name: form.name.trim(), start: form.off ? "" : form.start, end: form.off ? "" : form.end });
      setOpen(false); await load();
    } catch (e) { setError(e instanceof Error ? e.message : "Shift gagal disimpan."); }
    finally { setBusy(false); }
  }

  if (!user) return null;
  if (mobile || !canView) return <section className="panel"><EmptyState title="Akses tidak tersedia">Shift Configuration hanya tersedia untuk role yang memiliki permission dan dibuka di desktop.</EmptyState></section>;
  return <>
    <PageBanner eyebrow="SYSTEM ADMINISTRATOR" title="Shift Configuration" description="Kelola kode shift, nama, dan jam kerja untuk jadwal bulanan maupun fixed schedule." action={canCreate ? <button type="button" className="btn primary" onClick={() => showForm()}><AdminIcon name="catalog" /> Add Shift</button> : undefined} />
    <section className="panel ps-table-card">
      <div className="ps-table-note"><strong>Shift Types</strong> — Perubahan tipe berlaku untuk penugasan berikutnya. Jadwal dan riwayat yang sudah tersimpan tetap menggunakan jam dan status sebelumnya.</div>
      {error && !open && <p className="form-error" style={{ padding: "12px 18px 0" }} role="alert">{error}</p>}
      <div className="table-scroll"><table><thead><tr><th>SHIFT CODE</th><th>SHIFT NAME</th><th>TYPE</th><th>START TIME</th><th>END TIME</th><th>VERSION</th><th>ACTION</th></tr></thead><tbody>
        {items.map(item => <tr key={item.id}><td>{item.code}</td><td>{item.name}</td><td>{item.off ? "Off" : "Work"}</td><td>{item.start || "—"}</td><td>{item.end || "—"}</td><td>{item.version}</td><td>{canEdit ? <button type="button" className="btn sm" onClick={() => showForm(item)}>Edit</button> : <span className="idp-status-badge">View only</span>}</td></tr>)}
      </tbody></table></div>
      {loading && <p className="muted" style={{ padding: 18 }}>Memuat katalog shift…</p>}
      {!loading && !items.length && <p className="muted" style={{ padding: 18 }}>Belum ada shift type.</p>}
    </section>
    {open && <div className="admin-modal-backdrop"><section className="admin-modal" role="dialog" aria-modal="true" aria-labelledby="shift-config-title"><div className="admin-modal-head"><div><p className="eyebrow">SHIFT CONFIGURATION</p><h2 id="shift-config-title">{editing ? "Edit Shift" : "Add Shift"}</h2><p>Configure shift code, name, and working hours.</p></div><button type="button" className="admin-icon-button" onClick={() => setOpen(false)} aria-label="Close">×</button></div><div className="admin-user-form">
      <label>Shift Code (1 letter)<input autoFocus maxLength={1} value={form.code} onChange={e => setForm({ ...form, code: e.target.value.toUpperCase() })} placeholder="N" disabled={!!editing} /></label>
      <label>Shift Name<input maxLength={45} value={form.name} onChange={e => setForm({ ...form, name: e.target.value })} placeholder="Middle Shift" /></label>
      <label>Type<select value={form.off ? "off" : "work"} onChange={e => setForm({ ...form, off: e.target.value === "off" })}><option value="work">Work</option><option value="off">Off</option></select></label>
      {!form.off && <><label>Start Time<input type="time" required value={form.start} onChange={e => setForm({ ...form, start: e.target.value })} /></label>
      <label>End Time<input type="time" required value={form.end} onChange={e => setForm({ ...form, end: e.target.value })} /></label></>}
      <p className="muted">Kode tetap setelah dibuat. Perubahan berlaku pada penugasan berikutnya; jadwal lama tidak berubah. Overnight belum didukung.</p>
      {error && <p className="form-error" role="alert">{error}</p>}
      <div className="admin-modal-actions"><button type="button" className="btn" onClick={() => setOpen(false)} disabled={busy}>Cancel</button><button type="button" className="btn primary" onClick={() => void save()} disabled={busy}>{busy ? "Saving…" : "Save Shift"}</button></div>
    </div></section></div>}
  </>;
}
