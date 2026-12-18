"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { useToast } from "@/components/toast";
import { api, type User } from "@/lib/api";

export default function LoginPage() {
  const router = useRouter();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [changed, setChanged] = useState(false);

  useEffect(() => {
    setChanged(new URLSearchParams(window.location.search).has("password-changed"));
  }, []);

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
      const user = await api<User>("auth/login", "POST", { email, password });
      router.replace(user.mustChangePassword ? "/set-password" : "/home");
      router.refresh();
    } catch (e) {
      toast(e instanceof Error ? e.message : "Gagal masuk. Silakan coba lagi.");
      setBusy(false);
    }
  }

  return (
    <main className="hris-login ps-login">
      <section className="ps-login-art" aria-label="People Space">
        <div className="ps-login-hero-brand">
          <img className="ps-logo-white" src="/brand/download.png" alt="Logo resmi WM Center" />
        </div>
        <h1>
          One space for
          <br />
          your people
          <br />
          operations.
        </h1>
        <p>
          Kelola data karyawan, kebutuhan Manpower, dan aktivitas WeGrow dalam
          satu workspace.
        </p>
        <div className="ps-login-caption">PEOPLE SPACE · WM CENTER</div>
      </section>

      <div className="ps-login-right">
        <form className="ps-login-form" onSubmit={submit} noValidate>
          <div className="ps-login-mobile-brand">
            <img src="/brand/download.png" alt="" />
            <div>
              <strong>People Space</strong>
              <span>WM Center · Employee Hub</span>
            </div>
          </div>

          <p className="ps-login-eyebrow">UNIFIED EMPLOYEE PLATFORM</p>
          <h2>Selamat datang kembali</h2>
          <p className="muted">Masuk menggunakan akun perusahaan.</p>

          <div className="ps-form-field">
            <label htmlFor="hris-email">Email</label>
            <input
              id="hris-email"
              type="email"
              name="email"
              placeholder="nama@wmcenter.id"
              required
              disabled={busy}
              autoComplete="username"
              maxLength={254}
            />
          </div>

          <div className="ps-form-field">
            <label htmlFor="hris-password">Password</label>
            <div className="ps-password-wrap">
              <input
                id="hris-password"
                type={showPassword ? "text" : "password"}
                name="password"
                required
                disabled={busy}
                autoComplete="current-password"
                maxLength={72}
              />
              <button
                type="button"
                className="ps-password-eye"
                disabled={busy}
                aria-label={showPassword ? "Sembunyikan password" : "Tampilkan password"}
                title={showPassword ? "Sembunyikan password" : "Tampilkan password"}
                aria-pressed={showPassword}
                onClick={() => setShowPassword((value) => !value)}
              >
                {showPassword ? (
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                    <path d="m3 3 18 18M10.6 10.6a2 2 0 0 0 2.8 2.8M9.9 5.2A11 11 0 0 1 12 5c6.4 0 10 7 10 7a15 15 0 0 1-3 3.9M6.3 6.3C3.5 8.4 2 12 2 12s3.6 7 10 7a11 11 0 0 0 5.7-1.7" />
                  </svg>
                ) : (
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                    <path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12Z" />
                    <circle cx="12" cy="12" r="3" />
                  </svg>
                )}
              </button>
            </div>
          </div>

          {changed && (
            <p role="status" className="ps-login-note" style={{ marginTop: 0, marginBottom: 14 }}>
              Password baru tersimpan. Silakan masuk kembali.
            </p>
          )}

          <button type="submit" className="ps-login-submit" disabled={busy}>
            {busy ? "Memeriksa…" : "Masuk"}
            <span aria-hidden="true">→</span>
          </button>

          <div className="ps-login-note">
            Butuh bantuan masuk? Hubungi administrator sistem WM Center Anda.
          </div>
        </form>
      </div>
    </main>
  );
}
