import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { PageHeading } from "@/components/workspace";
const services: Record<
  string,
  { title: string; description: string; module: string }
> = {
  manpower: {
    title: "Manpower Request",
    description: "Ajukan dan pantau kebutuhan tenaga kerja.",
    module: "Manpower Request",
  },
  loan: {
    title: "Employee Loan",
    description: "Informasi pengajuan pinjaman karyawan.",
    module: "Employee Loan",
  },
  ga: {
    title: "General Affairs Request",
    description: "Ajukan kebutuhan barang atau laporkan perbaikan.",
    module: "General Affairs Request",
  },
  idp: {
    title: "Individual Development Plan",
    description: "Ajukan training dan rencana pengembangan.",
    module: "Individual Development Plan",
  },
  legal: {
    title: "Legal Request",
    description: "Ajukan layanan legal secara privat.",
    module: "Legal Request",
  },
};
export default async function ServicePage({
  params,
}: {
  params: Promise<{ service: string }>;
}) {
  const { service } = await params;
  const item = services[service];
  if (!item) notFound();
  if (service === "manpower") redirect("/manpower");
  if (service === "ga") redirect("/ga");
  return (
    <>
      <PageHeading
        eyebrow="EMPLOYEE SERVICES"
        title={item.title}
        description={item.description}
      />
      <div className="state-panel">
        <span className="state-icon">▦</span>
        <div>
          <strong>{item.module} sedang disiapkan</strong>
          <p>
            Daftar pengajuan dan pembuatan request akan tersedia saat modul ini
            mulai dikerjakan.
          </p>
          <button className="disabled-button" disabled>
            ＋ Add Request · segera tersedia
          </button>
        </div>
      </div>
      <Link className="back-link" href="/home">
        ← Kembali ke Home
      </Link>
    </>
  );
}
