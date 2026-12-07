"use client";

import { createContext, useContext, useEffect, useState } from "react";

type Language = "id" | "en";
const translations: Record<string, string> = {
  "Ruang Kerja Saya": "My Workspace", "Permintaan saya": "My Requests", "Referral saya": "My Referrals",
  "Layanan Karyawan": "Employee Services", "Permintaan Tenaga Kerja": "Manpower Request",
  "Pinjaman Karyawan": "Employee Loan", "Layanan Umum": "General Affairs",
  "Rencana Pengembangan Individu": "Individual Development Plan", "Layanan Hukum": "Legal Services",
  "Program Karyawan": "Employee Programs", "Verifikasi & Persetujuan": "Verification & Approval",
  "Verifikasi Tenaga Kerja": "Manpower Verification", "Verifikasi GA": "GA Verification",
  "Verifikasi Pinjaman": "Loan Verification", "Verifikasi Hukum": "Legal Verification",
  "Verifikasi IDP": "IDP Verification", "Verifikasi Referral": "Referral Verification",
  "Verifikasi WeGrow": "WeGrow Verification", "Akun Saya": "My Account", "Profil Saya": "My Profile",
  "Administrasi": "Administration", "Manajemen User": "User Management", "Master data": "Master Data",
  "Ringkasan": "Overview", "Profil saya": "My profile",
  "Lewati navigasi": "Skip navigation", "Buka menu": "Open menu", "Tutup menu": "Close menu",
  "Buka menu navigasi": "Open navigation menu", "Tutup menu navigasi": "Close navigation menu",
  "Notifikasi": "Notifications", "Belum ada notifikasi.": "No notifications yet.",
  "Akun yang sedang digunakan": "Current account", "Keluar": "Sign out",
  "Memeriksa sesi…": "Checking session…", "Mengarahkan ke login…": "Redirecting to login…",
  "Ruang kerja Anda.": "Your workspace.", "Akses layanan, pantau permintaan, dan temukan informasi karyawan dari satu ruang kerja.": "Access services, track requests, and find employee information in one workspace.",
  "Lihat profil": "View profile", "Akses cepat layanan": "Quick access to services",
  "Pilih layanan yang paling sering Anda gunakan.": "Choose the services you use most often.",
  "Lihat semua layanan": "View all services", "Belum dapat memuat data": "Unable to load data",
  "Coba lagi": "Try again", "Memuat layanan…": "Loading services…",
  "Buka layanan karyawan.": "Open employee service.", "Belum ada layanan untuk akun ini": "No services for this account yet",
  "Layanan akan muncul setelah akses diberikan.": "Services will appear once access is granted.",
  "Ringkasan WeGrow": "WeGrow overview", "Seeds Disetujui": "Approved Seeds",
  "Seeds Menunggu": "Pending Seeds", "Posisi Anda": "Your position", "di Leaderboard": "on the leaderboard",
  "Top karyawan dalam program WeGrow.": "Top employees in the WeGrow program.",
  "Lihat semua": "View all", "Karyawan": "Employee", "Belum ada Seeds yang disetujui.": "No approved Seeds yet.",
  "Lihat informasi dan alur permintaan tenaga kerja.": "View manpower request information and steps.",
  "Akses informasi pinjaman karyawan.": "Access employee loan information.",
  "Lihat layanan General Affairs.": "Explore General Affairs services.",
  "Rencanakan pengembangan diri Anda.": "Plan your personal development.",
  "Akses informasi layanan legal.": "Access legal service information.",
  "Ruang kerja untuk": "A workspace for", "semua karyawan.": "every employee.",
  "Akses layanan dan informasi karyawan dalam satu workspace.": "Access employee services and information in one workspace.",
  "Selamat datang kembali.": "Welcome back.", "Masuk dengan akun People Space Anda.": "Sign in with your People Space account.",
  "Sembunyikan password": "Hide password", "Tampilkan password": "Show password",
  "Sembunyikan": "Hide", "Tampilkan": "Show", "Memeriksa…": "Checking…", "Masuk": "Sign in",
  "Butuh bantuan masuk? Hubungi administrator.": "Need help signing in? Contact your administrator.",
};
const LanguageContext = createContext<{ language: Language; setLanguage: (value: Language) => void; t: (value: string) => string }>({ language: "id", setLanguage: () => {}, t: (value) => value });

export function LanguageProvider({ children }: { children: React.ReactNode }) {
  const [language, setLanguage] = useState<Language>("id");
  useEffect(() => { try { setLanguage(localStorage.getItem("wm-language") === "en" ? "en" : "id"); } catch {} }, []);
  useEffect(() => { document.documentElement.lang = language; try { localStorage.setItem("wm-language", language); } catch {} }, [language]);
  const t = (value: string) => language === "en" ? translations[value] ?? value : value;
  return <LanguageContext.Provider value={{ language, setLanguage, t }}>{children}</LanguageContext.Provider>;
}

export function useLanguage() { return useContext(LanguageContext); }

// Covers existing page copy while pages migrate to the shared translation helper.
export function LanguageContent({ children }: { children: React.ReactNode }) {
  const { language } = useLanguage();
  useEffect(() => {
    const reverse = Object.fromEntries(Object.entries(translations).map(([id, en]) => [en, id]));
    let scheduled = false;
    const translate = () => {
      scheduled = false;
      const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
      let node: Node | null;
      while ((node = walker.nextNode())) {
        if (node.parentElement?.closest("script,style,textarea,option,[data-no-translate]")) continue;
        const value = node.textContent ?? "";
        const trimmed = value.trim();
        const source = reverse[trimmed] ?? trimmed;
        const target = language === "en" ? translations[source] ?? source : source;
        if (target !== trimmed) node.textContent = value.replace(trimmed, target);
      }
      document.querySelectorAll<HTMLElement>("[aria-label],[title],[placeholder]").forEach((element) => {
        for (const name of ["aria-label", "title", "placeholder"]) {
          const value = element.getAttribute(name);
          if (!value) continue;
          const source = reverse[value] ?? value;
          const target = language === "en" ? translations[source] ?? source : source;
          if (target !== value) element.setAttribute(name, target);
        }
      });
    };
    const observer = new MutationObserver(() => { if (!scheduled) { scheduled = true; queueMicrotask(translate); } });
    translate();
    observer.observe(document.body, { subtree: true, childList: true, characterData: true });
    return () => observer.disconnect();
  }, [language]);
  return children;
}

export function LanguageSelect() {
  const { language, setLanguage } = useLanguage();
  return <select aria-label={language === "id" ? "Pilih bahasa" : "Choose language"} title={language === "id" ? "Bahasa" : "Language"} value={language} onChange={(event) => setLanguage(event.target.value as Language)} style={{ border: "1px solid #d6dbe5", borderRadius: 8, padding: "7px 9px", background: "white", color: "#25334a", font: "inherit" }}><option value="id">Bahasa Indonesia</option><option value="en">English</option></select>;
}
