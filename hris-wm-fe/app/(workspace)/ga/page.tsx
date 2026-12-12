"use client";

import { RequestStatusBadge } from "@/components/request-detail";
import { StatusKpis } from "@/components/status-kpis";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { api } from "@/lib/api";
import { PageBanner } from "@/components/workspace";
import { useToast } from "@/components/toast";
import { ActionButton, LoadingState } from "@/components/admin-ui";

type Branch = { id: string; name: string };
type DamageType = { id: string; code: string; name: string; status: string };
type DamagePhoto = { file: File; preview: string };
type Profile = { name: string; department: string; permissions?: string[] };
type RequestItem = {
  id: string;
  ownerId: string;
  requestNumber: string;
  requestType: string;
  itemName: string;
  urgency: string;
  status: string;
  branchId: string;
  submittedAt: string;
};
type GAForm = {
  branchId: string;
  requesterPosition: string;
  requestType: string;
  urgency: string;
  itemName: string;
  quantity: number;
  brandPreference: string;
  requestReason: string;
  referenceUrl: string;
  damageType: string;
  description: string;
};
const emptyForm: GAForm = {
  branchId: "",
  requesterPosition: "",
  requestType: "Goods",
  urgency: "P2",
  itemName: "",
  quantity: 1,
  brandPreference: "",
  requestReason: "",
  referenceUrl: "",
  damageType: "",
  description: "",
};
const months = [
  ["1", "Januari"],
  ["2", "Februari"],
  ["3", "Maret"],
  ["4", "April"],
  ["5", "Mei"],
  ["6", "Juni"],
  ["7", "Juli"],
  ["8", "Agustus"],
  ["9", "September"],
  ["10", "Oktober"],
  ["11", "November"],
  ["12", "Desember"],
];

export default function GAPage() {
  const router = useRouter();
  const reviewView = useSearchParams().get("view") === "review";
  const toast = useToast();
  const [items, setItems] = useState<RequestItem[] | null>(null);
  const [branches, setBranches] = useState<Branch[]>([]);
  const [damageTypes, setDamageTypes] = useState<DamageType[]>([]);
  const [photos, setPhotos] = useState<DamagePhoto[]>([]);
  const [profile, setProfile] = useState<Profile | null>(null);
  const [tab, setTab] = useState<"Goods" | "Damage">("Goods");
  const [typePickerOpen, setTypePickerOpen] = useState(false);
  const [formOpen, setFormOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [drawer, setDrawer] = useState(false);
  const [form, setForm] = useState<GAForm>(emptyForm);
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState({
    month: "",
    branch: "",
    status: "",
    urgency: "",
  });
  const [draft, setDraft] = useState(filters);
  const [startReviewItem, setStartReviewItem] = useState<RequestItem | null>(
    null,
  );
  const [startingReview, setStartingReview] = useState(false);
  const canReview = reviewView && (profile?.permissions ?? []).includes("ga.review");

  async function load() {
    setItems(null);
    try {
      const result = await api<{ items: RequestItem[] }>(`ga/requests?view=${reviewView ? "review" : "own"}`);
      setItems(result.items);
    } catch (error) {
      setItems([]);
      toast((error as Error).message);
    }
  }
  useEffect(() => {
    void load();
    api<Branch[]>("branches")
      .then(setBranches)
      .catch((error) => toast((error as Error).message));
    api<DamageType[]>("ga/damage-types")
      .then(setDamageTypes)
      .catch((error) => toast((error as Error).message));
    api<Profile>("me")
      .then(setProfile)
      .catch((error) => toast((error as Error).message));
  }, [reviewView]);

  const shown = useMemo(
    () =>
      (items ?? []).filter((item) => {
        const date = item.submittedAt ? new Date(item.submittedAt) : null;
        const search = `${item.requestNumber} ${item.itemName} ${item.status}`
          .toLowerCase()
          .includes(query.toLowerCase());
        return (
          item.requestType === tab &&
          search &&
          (!filters.month ||
            (!!date && String(date.getMonth() + 1) === filters.month)) &&
          (!filters.branch || item.branchId === filters.branch) &&
          (!filters.status || item.status === filters.status) &&
          (!filters.urgency || item.urgency === filters.urgency)
        );
      }),
    [items, tab, query, filters],
  );
  const totalPages = Math.max(1, Math.ceil(shown.length / 10));
  useEffect(() => { setPage(1); }, [tab, query, filters]);
  const update = (key: keyof GAForm, value: string | number) =>
    setForm((current) => ({ ...current, [key]: value }));
  const openTypePicker = () => setTypePickerOpen(true);
  const chooseType = (type: "Goods" | "Damage") => {
    photos.forEach((photo) => URL.revokeObjectURL(photo.preview));
    setTab(type);
    setPhotos([]);
    setForm({
      ...emptyForm,
      requesterPosition: profile?.department ?? "",
      requestType: type,
    });
    setTypePickerOpen(false);
    setFormOpen(true);
  };
  function addPhotos(list: FileList | null) {
    if (!list) return;
    const incoming = Array.from(list);
    if (photos.length + incoming.length > 3) {
      toast("Foto kerusakan maksimal 3 file.");
      return;
    }
    const allowed = new Set(["image/jpeg", "image/png", "image/webp"]);
    const validName = /\.(jpe?g|png|webp)$/i;
    const invalid = incoming.find(
      (file) =>
        (!allowed.has(file.type) && !validName.test(file.name)) ||
        file.size <= 0 ||
        file.size > 5 * 1024 * 1024,
    );
    if (invalid) {
      toast(
        invalid.size > 5 * 1024 * 1024
          ? invalid.name + ": ukuran foto maksimal 5 MB."
          : invalid.name + ": format foto harus JPG, PNG, atau WEBP.",
      );
      return;
    }
    setPhotos((current) => [
      ...current,
      ...incoming.map((file) => ({ file, preview: URL.createObjectURL(file) })),
    ]);
  }
  function removePhoto(index: number) {
    setPhotos((current) => {
      const removed = current[index];
      if (removed) URL.revokeObjectURL(removed.preview);
      return current.filter((_, i) => i !== index);
    });
  }
  function validateForm() {
    const errors: string[] = [];
    if (!profile?.name.trim())
      errors.push("Nama pemohon belum tersedia dari profil akun.");
    if (!form.requesterPosition.trim()) errors.push("Posisi wajib diisi.");
    if (!form.branchId) errors.push("Cabang / Unit Kerja wajib dipilih.");
    if (!form.urgency || !["P0", "P1", "P2"].includes(form.urgency))
      errors.push("Urgensi harus dipilih: P0, P1, atau P2.");
    if (tab === "Goods") {
      if (!form.itemName.trim()) errors.push("Nama Barang wajib diisi.");
      if (!Number.isInteger(Number(form.quantity)) || Number(form.quantity) < 1)
        errors.push(
          "Kuantitas harus berupa bilangan bulat positif (minimal 1); angka desimal dan nilai negatif tidak diperbolehkan.",
        );
      const reasonLength = form.requestReason.trim().length;
      if (reasonLength < 10)
        errors.push(
          `Alasan Permintaan minimal 10 karakter (saat ini ${reasonLength}).`,
        );
      if (reasonLength > 1000)
        errors.push("Alasan Permintaan maksimal 1000 karakter.");
      if (form.referenceUrl.trim()) {
        try {
          const parsed = new URL(form.referenceUrl.trim());
          if (
            !["http:", "https:"].includes(parsed.protocol) ||
            !parsed.hostname
          )
            throw new Error();
        } catch {
          errors.push(
            "Link Referensi harus berupa URL lengkap, contohnya https://contoh.com/item.",
          );
        }
      }
    } else {
      if (!form.damageType.trim()) errors.push("Jenis Kerusakan wajib diisi.");
      const descriptionLength = form.description.trim().length;
      if (descriptionLength < 10)
        errors.push(
          `Detail Kerusakan minimal 10 karakter (saat ini ${descriptionLength}).`,
        );
      if (descriptionLength > 2000)
        errors.push("Detail Kerusakan maksimal 2000 karakter.");
    }
    if (errors.length) {
      toast(errors.join(" "));
      return false;
    }
    return true;
  }
  async function submit(event: React.FormEvent) {
    event.preventDefault();
    if (submitting || !validateForm()) return;
    setSubmitting(true);
    try {
      const payload = new FormData();
      Object.entries({
        ...form,
        requestType: tab,
        idempotencyKey: crypto.randomUUID(),
      }).forEach(([key, value]) => payload.append(key, String(value)));
      photos.forEach(({ file }) => payload.append("photos", file, file.name));
      const created = await api<{ id: string }>("ga/requests", "POST", payload);
      setPhotos((current) => {
        current.forEach((photo) => URL.revokeObjectURL(photo.preview));
        return [];
      });
      setFormOpen(false);
      router.push(`/ga/${created.id}`);
    } catch (error) {
      toast((error as Error).message);
    } finally {
      setSubmitting(false);
    }
  }
  async function confirmStartReview() {
    if (!startReviewItem || startingReview) return;
    setStartingReview(true);
    try {
      await api(`ga/requests/${startReviewItem.id}/start-review`, "POST", {});
      setStartReviewItem(null);
      await load();
      toast("Request masuk ke status Under Review.", "success");
    } catch (error) {
      toast((error as Error).message);
    } finally {
      setStartingReview(false);
    }
  }
  const resetFilters = () => {
    const clear = { month: "", branch: "", status: "", urgency: "" };
    setFilters(clear);
    setDraft(clear);
    setDrawer(false);
  };
  return (
    <>
      <PageBanner
        eyebrow="WM CENTER · GENERAL AFFAIRS"
        title={reviewView ? "General Affairs Review" : "General Affairs Request"}
        description={reviewView ? "Tinjau pengajuan barang dan perbaikan dari karyawan lain." : "Ajukan kebutuhan barang atau laporkan perbaikan fasilitas."}
        action={!reviewView ?
          <button className="btn primary" onClick={openTypePicker}>
            ＋ Buat Pengajuan
          </button>
        : undefined}
      />
      <StatusKpis items={items ?? []} statuses={reviewView ? ["Submitted","Under Review"] : ["Draft","Submitted","Under Review","Need Revision","Approved","Rejected","Completed"]} />
      <section className="panel ga-list-panel">
        <div className="ga-tabs" role="tablist">
          <button
            className={tab === "Goods" ? "active" : ""}
            onClick={() => setTab("Goods")}
          >
            Permintaan Barang{" "}
            <span>
              {items?.filter((item) => item.requestType === "Goods").length ?? "—"}
            </span>
          </button>
          <button
            className={tab === "Damage" ? "active" : ""}
            onClick={() => setTab("Damage")}
          >
            Perbaikan / Kerusakan{" "}
            <span>
              {items?.filter((item) => item.requestType === "Damage").length ?? "—"}
            </span>
          </button>
        </div>
        <div className="list-toolbar ga-toolbar">
          <div>
            <h2>
              {tab === "Goods" ? "Permintaan Barang" : "Perbaikan / Kerusakan"}
            </h2>
            <p>{shown.length} request ditemukan</p>
          </div>
          <div className="manpower-toolbar">
            <input
              className="field ga-search"
              placeholder="Cari request"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
            />
            <button
              className="btn"
              onClick={() => {
                setDraft(filters);
                setDrawer(true);
              }}
            >
              Filter
            </button>
            <button className="btn" onClick={resetFilters}>
              Reset
            </button>
          </div>
        </div>
        {items === null ? <LoadingState label="Memuat request…" /> : shown.length === 0 ? (
          <div className="empty-state">
            <h3>{reviewView ? "Tidak ada pengajuan untuk diverifikasi" : "Belum ada request"}</h3>
            <p>{reviewView ? "Pengajuan yang perlu Anda review akan tampil di sini." : "Request pada tab ini akan tampil di sini."}</p>
            {!reviewView && <button className="btn primary" onClick={openTypePicker}>
              ＋ Buat Pengajuan
            </button>}
          </div>
        ) : (
          <>
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>Nomor</th>
                  <th>{tab === "Goods" ? "Nama Barang" : "Jenis Kerusakan"}</th>
                  <th>Urgensi</th>
                  <th>Status</th>
                  <th>Tanggal</th>
                  <th>Action</th>
                </tr>
              </thead>
              <tbody>
                {shown.slice((page - 1) * 10, page * 10).map((item) => (
                  <tr
                    key={item.id}
                    className="clickable-row"
                    tabIndex={0}
                    onClick={() => router.push(`/ga/${item.id}${reviewView ? "?view=review" : ""}`)}
                    onKeyDown={(event) => {
                      if (event.key === "Enter" || event.key === " ") {
                        event.preventDefault();
                        router.push(`/ga/${item.id}${reviewView ? "?view=review" : ""}`);
                      }
                    }}
                  >
                    <td>
                      <Link
                        href={`/ga/${item.id}${reviewView ? "?view=review" : ""}`}
                        onClick={(event) => event.stopPropagation()}
                      >
                        {item.requestNumber}
                      </Link>
                    </td>
                    <td>{item.itemName || "—"}</td>
                    <td>{item.urgency}</td>
                    <td><RequestStatusBadge status={item.status}/></td>
                    <td>
                      {item.submittedAt
                        ? new Date(item.submittedAt).toLocaleDateString("id-ID")
                        : "—"}
                    </td>
                    <td>
                      <Link className="btn sm" href={`/ga/${item.id}${reviewView ? "?view=review" : ""}`} onClick={(event) => event.stopPropagation()}>Detail</Link>
                      {canReview && item.status === "Submitted" ? <ActionButton
                          variant="activate"
                          icon="activate"
                          onClick={(event) => {
                            event.stopPropagation();
                            setStartReviewItem(item);
                          }}
                        >Mulai Peninjauan</ActionButton> : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
            <div className="admin-pagination table-pagination"><button className="btn" disabled={page <= 1} onClick={() => setPage(page - 1)}>Sebelumnya</button><span>Halaman {page} dari {totalPages}</span><button className="btn" disabled={page >= totalPages} onClick={() => setPage(page + 1)}>Berikutnya</button></div>
          </>
        )}
      </section>
      {typePickerOpen && (
        <div className="modal-bg" onClick={() => setTypePickerOpen(false)}>
          <section
            className="modal ga-type-picker"
            role="dialog"
            aria-modal="true"
            aria-labelledby="ga-type-title"
            onClick={(event) => event.stopPropagation()}
          >
            <div className="modal-head">
              <div>
                <p className="eyebrow">GENERAL AFFAIRS REQUEST</p>
                <h2 id="ga-type-title">Pilih jenis request</h2>
                <p>Pilih layanan yang ingin Anda ajukan.</p>
              </div>
              <button
                type="button"
                className="close"
                onClick={() => setTypePickerOpen(false)}
                aria-label="Tutup"
              >
                ×
              </button>
            </div>
            <div className="modal-body ga-type-options">
              <button
                type="button"
                className="ga-type-option"
                onClick={() => chooseType("Goods")}
              >
                <span className="ga-type-icon">
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M4 8.5 12 4l8 4.5v9L12 22l-8-4.5z" />
                    <path d="m4.5 8.7 7.5 4.2 7.5-4.2M12 13v8M8 6.2l8 4.6" />
                  </svg>
                </span>
                <span>
                  <strong>Permintaan Barang</strong>
                  <small>Ajukan kebutuhan barang untuk pekerjaan.</small>
                </span>
                <b aria-hidden="true">→</b>
              </button>
              <button
                type="button"
                className="ga-type-option"
                onClick={() => chooseType("Damage")}
              >
                <span className="ga-type-icon">
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M12 3 2.8 19h18.4L12 3Z" />
                    <path d="m13 8-3 5h3l-2 4M12 21v.01" />
                  </svg>
                </span>
                <span>
                  <strong>Perbaikan / Kerusakan</strong>
                  <small>Laporkan kerusakan atau kebutuhan perbaikan.</small>
                </span>
                <b aria-hidden="true">→</b>
              </button>
            </div>
            <div className="modal-foot">
              <button className="btn" onClick={() => setTypePickerOpen(false)}>
                Batal
              </button>
            </div>
          </section>
        </div>
      )}
      {drawer && (
        <div
          className="filter-drawer-backdrop"
          onClick={() => setDrawer(false)}
        >
          <aside
            className="manpower-filter-drawer"
            onClick={(event) => event.stopPropagation()}
          >
            <div className="admin-modal-head">
              <h2>Filter Request</h2>
              <button
                className="admin-icon-button"
                onClick={() => setDrawer(false)}
                aria-label="Tutup filter"
              >
                ×
              </button>
            </div>
            <label>
              Bulan
              <select
                value={filters.month}
                onChange={(event) =>
                  setFilters((current) => ({ ...current, month: event.target.value }))
                }
              >
                <option value="">Semua bulan</option>
                {months.map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </select>
            </label>
            <label>
              Cabang
              <select
                value={filters.branch}
                onChange={(event) =>
                  setFilters((current) => ({ ...current, branch: event.target.value }))
                }
              >
                <option value="">Semua cabang</option>
                {branches.map((branch) => (
                  <option key={branch.id} value={branch.id}>
                    {branch.name}
                  </option>
                ))}
              </select>
            </label>
            <label>
              Status
              <select
                value={filters.status}
                onChange={(event) =>
                  setFilters((current) => ({ ...current, status: event.target.value }))
                }
              >
                <option value="">Semua status</option>
                {[
                  "Submitted",
                  "Under Review",
                  "Need Revision",
                  "Approved",
                  "Rejected",
                  "Completed",
                ].map((status) => (
                  <option key={status}>{status}</option>
                ))}
              </select>
            </label>
            <label>
              Urgensi
              <select
                value={filters.urgency}
                onChange={(event) =>
                  setFilters((current) => ({ ...current, urgency: event.target.value }))
                }
              >
                <option value="">Semua urgensi</option>
                {["P0", "P1", "P2"].map((urgency) => (
                  <option key={urgency}>{urgency}</option>
                ))}
              </select>
            </label>
            <div className="filter-drawer-actions">
              <button className="btn" onClick={resetFilters}>
                Reset
              </button>
            </div>
          </aside>
        </div>
      )}
      {formOpen && (
        <div
          className="modal-bg"
          onClick={() => !submitting && setFormOpen(false)}
        >
          <form
            noValidate
            className="modal ga-modal"
            onClick={(event) => event.stopPropagation()}
            onSubmit={submit}
          >
            <div className="modal-head">
              <div>
                <p className="eyebrow">GENERAL AFFAIRS REQUEST</p>
                <h2>
                  {tab === "Goods"
                    ? "Permintaan Barang"
                    : "Perbaikan / Kerusakan"}
                </h2>
                <p>Lengkapi data pengajuan Anda.</p>
              </div>
              <button
                type="button"
                className="close"
                disabled={submitting}
                onClick={() => setFormOpen(false)}
              >
                ×
              </button>
            </div>
            <div className="modal-body">
              <div className="ga-form-grid">
                <label>
                  Nama
                  <input
                    value={profile?.name ?? ""}
                    readOnly
                    aria-readonly="true"
                  />
                </label>
                <label>
                  Posisi
                  <input
                    value={form.requesterPosition}
                    onChange={(event) =>
                      update("requesterPosition", event.target.value)
                    }
                  />
                </label>
                <label>
                  Cabang / Unit Kerja
                  <select
                    value={form.branchId}
                    onChange={(event) => update("branchId", event.target.value)}
                  >
                    <option value="">Pilih branch</option>
                    {branches.map((branch) => (
                      <option key={branch.id} value={branch.id}>
                        {branch.name}
                      </option>
                    ))}
                  </select>
                </label>
                <label>
                  Urgensi
                  <select
                    value={form.urgency}
                    onChange={(event) => update("urgency", event.target.value)}
                  >
                    <option>P0</option>
                    <option>P1</option>
                    <option>P2</option>
                  </select>
                </label>
                {tab === "Goods" ? (
                  <>
                    <label>
                      Nama Barang
                      <input
                        value={form.itemName}
                        onChange={(event) =>
                          update("itemName", event.target.value)
                        }
                      />
                    </label>
                    <label>
                      Kuantitas
                      <input
                        type="number"
                        inputMode="numeric"
                        value={form.quantity}
                        onChange={(event) =>
                          update(
                            "quantity",
                            event.target.value === ""
                              ? 0
                              : Number(event.target.value),
                          )
                        }
                      />
                    </label>
                    <label>
                      Preferensi Merk
                      <input
                        value={form.brandPreference}
                        onChange={(event) =>
                          update("brandPreference", event.target.value)
                        }
                      />
                    </label>
                    <label>
                      Link Referensi
                      <input
                        type="text"
                        inputMode="url"
                        value={form.referenceUrl}
                        onChange={(event) =>
                          update("referenceUrl", event.target.value)
                        }
                      />
                    </label>
                    <label className="full">
                      Alasan Permintaan
                      <textarea
                        rows={5}
                        maxLength={1200}
                        value={form.requestReason}
                        onChange={(event) =>
                          update("requestReason", event.target.value)
                        }
                      />
                    </label>
                  </>
                ) : (
                  <>
                    <label>
                      Jenis Kerusakan
                      <select
                        value={form.damageType}
                        onChange={(event) =>
                          update("damageType", event.target.value)
                        }
                      >
                        <option value="">Pilih jenis kerusakan</option>
                        {damageTypes.map((item) => (
                          <option key={item.id} value={item.id}>
                            {item.name}
                          </option>
                        ))}
                      </select>
                    </label>
                    <label className="full">
                      Detail Kerusakan
                      <textarea
                        rows={5}
                        maxLength={2200}
                        value={form.description}
                        onChange={(event) =>
                          update("description", event.target.value)
                        }
                      />
                    </label>
                    <div className="full ga-photo-field">
                      <label htmlFor="ga-damage-photos">
                        Foto Kerusakan{" "}
                        <small>
                          Maksimal 3 foto · JPG, PNG, WEBP · maks. 5 MB per foto
                        </small>
                      </label>
                      <input
                        id="ga-damage-photos"
                        type="file"
                        accept="image/jpeg,image/png,image/webp,.jpg,.jpeg,.png,.webp"
                        multiple
                        disabled={photos.length >= 3 || submitting}
                        onChange={(event) => {
                          addPhotos(event.target.files);
                          event.currentTarget.value = "";
                        }}
                      />
                      <div className="ga-photo-previews">
                        {photos.map((photo, index) => (
                          <figure key={photo.preview}>
                            <img
                              src={photo.preview}
                              alt={`Preview ${photo.file.name}`}
                            />
                            <figcaption>
                              {photo.file.name}
                              <button
                                type="button"
                                aria-label={`Hapus ${photo.file.name}`}
                                onClick={() => removePhoto(index)}
                              >
                                ×
                              </button>
                            </figcaption>
                          </figure>
                        ))}
                      </div>
                    </div>
                  </>
                )}
              </div>
            </div>
            <div className="modal-foot">
              <button
                type="button"
                className="btn"
                disabled={submitting}
                onClick={() => setFormOpen(false)}
              >
                Batal
              </button>
              <button
                className="btn primary"
                type="submit"
                disabled={submitting}
              >
                {submitting ? "Mengirim…" : "Submit Request"}
              </button>
            </div>
          </form>
        </div>
      )}
      {startReviewItem && (
        <div
          className="admin-modal-backdrop"
          role="presentation"
          onClick={() => !startingReview && setStartReviewItem(null)}
        >
          <section
            className="admin-modal manpower-confirm-modal"
            role="dialog"
            aria-modal="true"
            onClick={(event) => event.stopPropagation()}
          >
            <div className="admin-modal-head">
              <div>
             
                <h2>Mulai Review?</h2>
              </div>
              <button
                className="admin-icon-button"
                disabled={startingReview}
                onClick={() => setStartReviewItem(null)}
              >
                ×
              </button>
            </div>
            <p className="manpower-confirm-description">
              Status request akan berubah menjadi Under Review.
            </p>
            <div className="close-position-summary">
              <p>
                <small>Request</small>
                <strong>{startReviewItem.requestNumber}</strong>
              </p>
              <p>
                <small>Item / Jenis kerusakan</small>
                <strong>{startReviewItem.itemName}</strong>
              </p>
            </div>
            <div className="admin-modal-actions">
              <button
                className="btn"
                disabled={startingReview}
                onClick={() => setStartReviewItem(null)}
              >
                Batal
              </button>
              <button
                className="btn primary"
                disabled={startingReview}
                onClick={() => void confirmStartReview()}
              >
                {startingReview ? "Memproses…" : "Konfirmasi"}
              </button>
            </div>
          </section>
        </div>
      )}
    </>
  );
}
