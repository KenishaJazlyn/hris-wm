"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { api, type User } from "@/lib/api";
import { PageHeading } from "@/components/workspace";
import { useToast } from "@/components/toast";

type Attachment = { id: string; name: string; type: string; size: number; url: string };
type RevisionPhoto = { id?: string; file?: File; name: string; preview: string };
type GARequest = {
  id: string; requestNumber: string; ownerId: string; requesterName: string;
  requesterPosition: string; branchId: string; branchName: string; requestType: "Goods" | "Damage";
  urgency: string; itemName: string; quantity: number; brandPreference: string;
  requestReason: string; referenceUrl: string; damageType: string;
  damageTypeId: string;
  description: string; status: string; submittedAt: string;
  attachments: Attachment[];
};
type History = { action: string; from: string; to: string; note: string; actor: string; createdAt: string };
type Action = "start-review" | "approve" | "reject" | "request-revision";
type RevisionForm = { urgency: string; itemName: string; quantity: number; brandPreference: string; requestReason: string; referenceUrl: string; damageType: string; description: string };
const readable = (status: string) => ({ Submitted: "Submitted", "Under Review": "Under Review", "Need Revision": "Perlu Revisi", Approved: "Disetujui", Rejected: "Ditolak", Completed: "Selesai" }[status] || status);

export default function GADetail() {
  const { id } = useParams<{ id: string }>();
  const toast = useToast();
  const [data, setData] = useState<{ request: GARequest; history: History[] } | null>(null);
  const [me, setMe] = useState<User | null>(null);
  const [action, setAction] = useState<Action | null>(null);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [editOpen, setEditOpen] = useState(false);
  const [revisionForm, setRevisionForm] = useState<RevisionForm | null>(null);
  const [revisionPhotos, setRevisionPhotos] = useState<RevisionPhoto[]>([]);
  const [damageTypes, setDamageTypes] = useState<{id:string;name:string}[]>([]);
  async function refresh() { setData(await api<{ request: GARequest; history: History[] }>("ga/requests/" + id)); }
  useEffect(() => {
    void refresh().catch((error) => toast((error as Error).message));
    api<User>("auth/session").then(setMe).catch(() => {});
  }, [id]);
  const canReview = (me?.permissions || []).includes("ga.review");
  const isReviewerQueue = (me?.permissions || []).includes("ga.read_queue");
  async function submitAction() {
    if (!action || !data || busy) return;
    if ((action === "reject" || action === "request-revision") && !note.trim()) {
      toast(action === "reject" ? "Alasan Reject wajib diisi." : "Catatan revisi wajib diisi.");
      return;
    }
    setBusy(true);
    try {
      await api("ga/requests/" + id + "/" + action, "POST", note.trim() ? { note: note.trim() } : {});
      setAction(null); setNote(""); await refresh();
      toast("Perubahan status request berhasil disimpan.", "success");
    } catch (error) { toast((error as Error).message); }
    finally { setBusy(false); }
  }
  async function submitRevision(event: React.FormEvent) {
    event.preventDefault();
    if (!revisionForm || !data || busy) return;
    setBusy(true);
    try {
      let payload: FormData | RevisionForm = revisionForm;
      if (r.requestType === "Damage") {
        const formData = new FormData();
        Object.entries(revisionForm).forEach(([key, value]) => formData.append(key, String(value)));
        revisionPhotos.forEach((photo) => photo.id ? formData.append("keepAttachmentIds", photo.id) : photo.file && formData.append("photos", photo.file, photo.file.name));
        payload = formData;
      }
      await api("ga/requests/" + id + "/resubmit", "POST", payload);
      revisionPhotos.forEach((photo) => { if (photo.file) URL.revokeObjectURL(photo.preview); });
      setRevisionPhotos([]); setEditOpen(false); setRevisionForm(null); await refresh(); toast("Request berhasil dikirim ulang.", "success");
    }
    catch (error) { toast((error as Error).message); }
    finally { setBusy(false); }
  }
  function addRevisionPhotos(list: FileList | null) {
    if (!list) return;
    const incoming = Array.from(list);
    if (revisionPhotos.length + incoming.length > 3) { toast("Total foto kerusakan maksimal 3 file."); return; }
    const allowed = new Set(["image/jpeg", "image/png", "image/webp"]);
    const validName = /\.(jpe?g|png|webp)$/i;
    const invalid = incoming.find((file) => (!allowed.has(file.type) && !validName.test(file.name)) || file.size <= 0 || file.size > 5 * 1024 * 1024);
    if (invalid) { toast(invalid.size > 5 * 1024 * 1024 ? invalid.name + ": ukuran foto maksimal 5 MB." : invalid.name + ": format foto harus JPG, PNG, atau WEBP."); return; }
    setRevisionPhotos((current) => [...current, ...incoming.map((file) => ({ file, name:file.name, preview:URL.createObjectURL(file) }))]);
  }
  function removeRevisionPhoto(index: number) {
    setRevisionPhotos((current) => { const removed=current[index]; if (removed?.file) URL.revokeObjectURL(removed.preview); return current.filter((_,i)=>i!==index); });
  }
  if (!data) return <div className="table-skeleton" />;
  const r = data.request;
  const reviewerActions = canReview && isReviewerQueue && (r.status === "Submitted" || r.status === "Under Review");
  const canStart = r.status === "Submitted";
  const canDecide = r.status === "Under Review";
  return <>
    <PageHeading eyebrow="GENERAL AFFAIRS REQUEST" title={r.requestNumber} description={readable(r.status)} action={r.ownerId === me?.id && r.status === "Need Revision" ? <button className="btn primary" onClick={async () => { try { setDamageTypes(await api<{id:string;name:string}[]>("ga/damage-types")); setRevisionForm({ urgency:r.urgency,itemName:r.itemName,quantity:r.quantity,brandPreference:r.brandPreference,requestReason:r.requestReason,referenceUrl:r.referenceUrl,damageType:r.damageTypeId,description:r.description }); setRevisionPhotos((r.attachments||[]).map((photo)=>({id:photo.id,name:photo.name,preview:photo.url}))); setEditOpen(true); } catch (error) { toast((error as Error).message); } }}>Perbaiki & Kirim Ulang</button> : undefined} />
    <div className="panel ga-detail-panel">
      <section className="ga-detail-section">
        <h2>Informasi Request</h2>
        <div className="ga-detail-grid">
          <div><small>Nomor Request</small><strong>{r.requestNumber}</strong></div>
          <div><small>Tanggal Pengajuan</small><strong>{r.submittedAt ? new Date(r.submittedAt).toLocaleString("id-ID") : "—"}</strong></div>
          <div><small>Jenis Request</small><strong>{r.requestType === "Goods" ? "Permintaan Barang" : "Perbaikan / Kerusakan"}</strong></div>
          <div><small>Status</small><strong className={"ga-status-pill status-" + r.status.toLowerCase().replaceAll(" ", "-")}>{readable(r.status)}</strong></div>
        </div>
      </section>
      <section className="ga-detail-section">
        <h2>Informasi Pemohon</h2>
        <div className="ga-detail-grid">
          <div><small>Nama</small><strong>{r.requesterName || "—"}</strong></div>
          <div><small>Posisi</small><strong>{r.requesterPosition || "—"}</strong></div>
          <div><small>Cabang / Unit Kerja</small><strong>{r.branchName || r.branchId}</strong></div>
          <div><small>Urgensi</small><strong>{r.urgency}</strong></div>
        </div>
      </section>
      {r.requestType === "Goods" ? <section className="ga-detail-section">
        <h2>Detail Permintaan Barang</h2>
        <div className="ga-detail-grid">
          <div><small>Nama Barang</small><strong>{r.itemName || "—"}</strong></div>
          <div><small>Kuantitas</small><strong>{r.quantity}</strong></div>
          <div><small>Preferensi Merk</small><strong>{r.brandPreference || "—"}</strong></div>
          <div><small>Link Referensi</small><strong>{r.referenceUrl ? <a href={r.referenceUrl} target="_blank" rel="noreferrer">Buka referensi</a> : "—"}</strong></div>
          <div className="full"><small>Alasan Permintaan</small><p>{r.requestReason || "—"}</p></div>
        </div>
      </section> : <section className="ga-detail-section">
        <h2>Detail Perbaikan / Kerusakan</h2>
        <div className="ga-detail-grid">
          <div><small>Jenis Kerusakan</small><strong>{r.damageType || "—"}</strong></div>
          <div className="full"><small>Detail Kerusakan</small><p>{r.description || "—"}</p></div>
          <div className="full"><small>Foto Kerusakan</small><div className="ga-detail-photos">{(r.attachments || []).map((photo) => <a key={photo.id} href={photo.url} target="_blank" rel="noreferrer"><img src={photo.url} alt={photo.name} /><span>{photo.name}</span></a>)}{!r.attachments?.length && <p>Tidak ada foto dilampirkan.</p>}</div></div>
        </div>
      </section>}
      {r.status === "Need Revision" && data.history.filter((entry) => entry.to === "Need Revision").at(-1)?.note && <section className="ga-review-note"><strong>Catatan Revisi</strong><p>{data.history.filter((entry) => entry.to === "Need Revision").at(-1)?.note}</p></section>}
      {reviewerActions && <section className="ga-detail-section ga-review-section">
        <h2>Aksi Review</h2>
        {canStart && <button className="btn primary" disabled={busy} onClick={() => { setNote(""); setAction("start-review"); }}>Start Review</button>}
        {canDecide && <><label className="ga-review-note-field">Catatan Reject / Request Revision<textarea value={note} onChange={(event) => setNote(event.target.value)} placeholder="Wajib diisi untuk Reject atau Request Revision." /></label><div className="ga-review-buttons"><button className="btn primary" disabled={busy} onClick={() => setAction("approve")}>Approve</button><button className="btn" disabled={busy || !note.trim()} onClick={() => setAction("request-revision")}>Request Revision</button><button className="btn danger" disabled={busy || !note.trim()} onClick={() => setAction("reject")}>Reject</button></div></>}
      </section>}
      <section className="ga-detail-section">
        <h2>Timeline</h2>
        <div className="history-list">{data.history.length ? data.history.map((entry, index) => <div key={index}><strong>{readable(entry.to)}</strong><span>{entry.from ? readable(entry.from) + " → " : ""}{readable(entry.to)}</span><small>{entry.actor} · {new Date(entry.createdAt).toLocaleString("id-ID")}</small>{entry.note && <p className="ga-history-note">{entry.note}</p>}</div>) : <p>Riwayat request belum tersedia.</p>}</div>
      </section>
    </div>
    {action && <div className="admin-modal-backdrop" role="presentation" onClick={() => !busy && setAction(null)}><section className="admin-modal manpower-confirm-modal" role="dialog" aria-modal="true" onClick={(event) => event.stopPropagation()}><div className="admin-modal-head"><div><p className="eyebrow">KONFIRMASI AKSI REVIEW</p><h2>{action === "start-review" ? "Mulai Review?" : action === "approve" ? "Approve request?" : action === "reject" ? "Reject request?" : "Request Revision?"}</h2></div><button type="button" className="admin-icon-button" disabled={busy} onClick={() => setAction(null)}>×</button></div><p className="manpower-confirm-description">{action === "start-review" ? "Status request akan berubah menjadi Under Review." : action === "approve" ? "Request akan disetujui dan pemohon akan menerima notifikasi." : action === "reject" ? "Request akan ditolak. Alasan reject dicatat pada detail dan timeline." : "Status berubah menjadi Need Revision dan pemohon akan menerima catatan revisi."}</p><div className="close-position-summary"><p><small>Request</small><strong>{r.requestNumber}</strong></p><p><small>Status saat ini</small><strong>{readable(r.status)}</strong></p>{(action === "reject" || action === "request-revision") && <p><small>Catatan</small><strong>{note}</strong></p>}</div><div className="admin-modal-actions"><button type="button" className="btn" disabled={busy} onClick={() => setAction(null)}>Batal</button><button type="button" className="btn primary" disabled={busy || ((action === "reject" || action === "request-revision") && !note.trim())} onClick={() => void submitAction()}>{busy ? "Memproses…" : "Konfirmasi"}</button></div></section></div>}
    {editOpen && revisionForm && <div className="admin-modal-backdrop" role="presentation" onClick={() => !busy && setEditOpen(false)}><form className="admin-modal" role="dialog" aria-modal="true" onClick={(event) => event.stopPropagation()} onSubmit={submitRevision}><div className="admin-modal-head"><div><p className="eyebrow">PERMINTAAN REVISI</p><h2>Perbaiki Request</h2></div><button type="button" className="admin-icon-button" onClick={() => setEditOpen(false)}>×</button></div><div className="admin-user-form"><label>Urgensi<select value={revisionForm.urgency} onChange={(event) => setRevisionForm({...revisionForm,urgency:event.target.value})}><option>P0</option><option>P1</option><option>P2</option></select></label>{r.requestType === "Goods" ? <><label>Nama Barang<input value={revisionForm.itemName} onChange={(event) => setRevisionForm({...revisionForm,itemName:event.target.value})}/></label><label>Kuantitas<input type="number" min="1" step="1" value={revisionForm.quantity} onChange={(event) => setRevisionForm({...revisionForm,quantity:Number(event.target.value)})}/></label><label>Preferensi Merk<input value={revisionForm.brandPreference} onChange={(event) => setRevisionForm({...revisionForm,brandPreference:event.target.value})}/></label><label>Link Referensi<input value={revisionForm.referenceUrl} onChange={(event) => setRevisionForm({...revisionForm,referenceUrl:event.target.value})}/></label><label>Alasan Permintaan<textarea value={revisionForm.requestReason} onChange={(event) => setRevisionForm({...revisionForm,requestReason:event.target.value})}/></label></> : <><label>Jenis Kerusakan<select value={revisionForm.damageType} onChange={(event) => setRevisionForm({...revisionForm,damageType:event.target.value})}><option value="">Pilih jenis kerusakan</option>{damageTypes.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label><label>Detail Kerusakan<textarea value={revisionForm.description} onChange={(event) => setRevisionForm({...revisionForm,description:event.target.value})}/></label><div className="ga-photo-field"><label htmlFor="ga-revision-photos">Foto Kerusakan <small>Maksimal 3 foto · JPG, PNG, WEBP · maks. 5 MB per foto</small></label><input id="ga-revision-photos" type="file" accept="image/jpeg,image/png,image/webp,.jpg,.jpeg,.png,.webp" multiple disabled={revisionPhotos.length>=3||busy} onChange={(event)=>{addRevisionPhotos(event.target.files);event.currentTarget.value=""}}/><div className="ga-photo-previews">{revisionPhotos.map((photo,index)=><figure key={photo.id||photo.preview}><img src={photo.preview} alt={"Preview "+photo.name}/><figcaption>{photo.name}<button type="button" aria-label={"Hapus "+photo.name} onClick={()=>removeRevisionPhoto(index)}>×</button></figcaption></figure>)}</div></div></>}</div><div className="admin-modal-actions"><button type="button" className="btn" disabled={busy} onClick={() => setEditOpen(false)}>Batal</button><button className="btn primary" disabled={busy}>{busy ? "Mengirim…" : "Kirim Ulang"}</button></div></form></div>}
  </>;
}
