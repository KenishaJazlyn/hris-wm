"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { AdminIcon } from "@/components/admin-ui";
import { api } from "@/lib/api";

type Service = { key: string; label: string };
type HomeData = { services: Service[] | null; weGrow: { available: boolean; message: string } | null };

const details: Record<string, { icon: "pages" | "catalog" | "settings" | "articles"; description: string }> = {
  manpower: { icon: "pages", description: "Lihat informasi dan alur permintaan tenaga kerja." },
  loan: { icon: "catalog", description: "Akses informasi pinjaman karyawan." },
  ga: { icon: "settings", description: "Lihat layanan General Affairs." },
  idp: { icon: "articles", description: "Rencanakan pengembangan diri Anda." },
  legal: { icon: "pages", description: "Akses informasi layanan legal." },
};

export default function HomePage() {
  const [data, setData] = useState<HomeData | null>(null);
  const [error, setError] = useState("");
  const services = data?.services ?? [];

  function load() {
    setError("");
    api<HomeData>("home").then(setData).catch((e) => setError((e as Error).message));
  }
  useEffect(() => { load(); }, []);

  return <div className="cms-home stack">
    <div className="admin-dashboard-intro">
      <div><h1>Ruang kerja Anda.</h1><p className="muted">Akses layanan, pantau permintaan, dan temukan informasi karyawan dari satu workspace.</p></div>
      <Link className="btn primary" href="/profile">Lihat profil <AdminIcon name="arrow" /></Link>
    </div>
    <div className="admin-dashboard-layout">
      <section className="panel">
        <h2>Layanan karyawan</h2>
        {error ? <div className="cms-home-message" role="alert"><strong>Belum dapat memuat layanan</strong><p>{error}</p><button className="btn" onClick={load}>Coba lagi</button></div>
          : !data ? <div className="admin-loading-state"><span>Memuat layanan…</span><div className="admin-skeleton" /><div className="admin-skeleton" /></div>
          : services.length ? <div className="admin-dashboard-links">{services.map((service) => <Link key={service.key} href={'/services/' + service.key}><AdminIcon name={details[service.key]?.icon ?? "pages"} /><div><h3>{service.label}</h3><p className="muted">{details[service.key]?.description ?? "Buka layanan karyawan."}</p></div><AdminIcon name="arrow" /></Link>)}</div>
          : <div className="cms-home-message"><strong>Belum ada layanan untuk akun ini</strong><p>Layanan akan muncul setelah akses diberikan.</p></div>}
      </section>
      <div className="admin-dashboard-aside">
        <section className="panel"><h2>Akun & workspace</h2><div className="admin-dashboard-links">
          <Link href="/profile"><AdminIcon name="settings" /><div><h3>Profil saya</h3><p className="muted">Lihat identitas dan akses akun Anda.</p></div><AdminIcon name="arrow" /></Link>
          <Link href="/my-requests"><AdminIcon name="articles" /><div><h3>Permintaan saya</h3><p className="muted">Pantau pengajuan dan proses yang berjalan.</p></div><AdminIcon name="arrow" /></Link>
        </div></section>
        <section className="admin-workflow-note"><h2>WeGrow</h2><p>{data?.weGrow?.message || "Ringkasan WeGrow akan tersedia saat modul WeGrow diaktifkan."}</p></section>
      </div>
    </div>
  </div>;
}
