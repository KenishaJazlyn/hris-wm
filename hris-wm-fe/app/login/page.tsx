"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { AdminIcon } from "@/components/admin-ui";
import { WMBrand } from "@/components/wm-brand";
import { useToast } from "@/components/toast";
import { api, type User } from "@/lib/api";

export default function LoginPage() {
  const router = useRouter();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [changed,setChanged]=useState(false);
  useEffect(()=>setChanged(new URLSearchParams(window.location.search).has("password-changed")),[]);

  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const data = new FormData(event.currentTarget);
    const email = String(data.get("email") ?? "").trim();
    const password = String(data.get("password") ?? "");
    if (!email && !password.trim()) { toast("Email dan password wajib diisi."); return; }
    if (!email) { toast("Email wajib diisi."); return; }
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) { toast("Format email tidak valid."); return; }
    if (!password.trim()) { toast("Password wajib diisi."); return; }
    setBusy(true);
    try {
      const user=await api<User>("auth/login", "POST", { email, password });
      router.replace(user.mustChangePassword ? "/set-password" : "/home");
      router.refresh();
    } catch (e) {
      toast(e instanceof Error ? e.message : "Gagal masuk. Silakan coba lagi.");
      setBusy(false);
    }
  }

  return <main className="admin admin-ui login hris-login">
    <section className="admin-login-intro" aria-label="People Space"><WMBrand /><div><h2>Ruang kerja untuk<br />semua karyawan.</h2><p>Akses layanan dan informasi karyawan dalam satu workspace.</p></div><span>People Space · WM Center</span></section>
    <div className="admin-login-form"><form className="panel stack" onSubmit={submit} noValidate>
      <WMBrand />
      <div className="stack admin-login-heading"><h1>Selamat datang kembali.</h1><p className="muted">Masuk dengan akun People Space Anda.</p></div>
      <label>Email<input type="email" name="email" required disabled={busy} autoComplete="username" maxLength={254} /></label>
      <div className="admin-login-password"><label htmlFor="hris-password">Password</label><span className="admin-password"><input id="hris-password" type={showPassword ? "text" : "password"} name="password" required disabled={busy} autoComplete="current-password" maxLength={72} /><button type="button" disabled={busy} aria-label={showPassword ? "Sembunyikan password" : "Tampilkan password"} aria-pressed={showPassword} onClick={() => setShowPassword((value) => !value)}>{showPassword ? "Sembunyikan" : "Tampilkan"}</button></span></div>
      {changed && <p role="status">Password baru tersimpan. Silakan masuk kembali.</p>}
      <button type="submit" className="btn primary" disabled={busy}>{busy ? "Memeriksa…" : "Masuk"}<AdminIcon name="arrow" /></button>
      <p className="link admin-login-footer">Butuh bantuan masuk? Hubungi administrator.</p>
    </form></div>
  </main>;
}
