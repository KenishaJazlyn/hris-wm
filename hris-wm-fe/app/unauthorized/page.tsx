import Link from "next/link";
import { WMBrand } from "@/components/wm-brand";

export default function UnauthorizedRoute() {
  return <main className="unauthorized-route"><WMBrand /><section><p className="eyebrow">AKSES TERBATAS</p><h1>Halaman ini tidak tersedia</h1><p>Anda tidak memiliki izin untuk mengakses halaman ini.</p><Link className="btn primary" href="/home">Kembali ke Beranda</Link></section></main>;
}
