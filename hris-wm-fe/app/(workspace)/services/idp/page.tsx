"use client";
import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { RequestStatusBadge } from "@/components/request-detail";
import { StatusKpis } from "@/components/status-kpis";
import { api, type User } from "@/lib/api";
import { PageHeading } from "@/components/workspace";
import { useToast } from "@/components/toast";
import { blankIDPForm,IDPFormFields,toIDPPayload,validateIDPForm,type IDPForm } from "./idp-form";

type Item = { id: string; requestNumber: string; ownerName: string; title: string; totalCost: number; status: string; phone:string;email:string;position:string;division:string;provider:string;trainingDate:string;trainingUrl:string;purpose:string;transportCost:number;accommodationCost:number;trainingCost:number };
const blank=blankIDPForm;
const costs = ["transportCost", "accommodationCost", "trainingCost"] as const;
const statusLabels:Record<string,string> = {Draft:"Draf",Submitted:"Diajukan","Under Review":"Dalam Peninjauan","Need Revision":"Perlu Revisi",Approved:"Disetujui",Rejected:"Ditolak"};
function amount(value: string) { return Number(value.replace(/\D/g, "")) || 0; }
function rupiah(value: string) { return amount(value).toLocaleString("id-ID"); }

export default function IDPPage() {
  const toast = useToast();
  const router=useRouter();
  const reviewView=useSearchParams().get("view")==="review";
  const [items, setItems] = useState<Item[]>([]);
  const [reviewer, setReviewer] = useState(false);
  const [profile, setProfile] = useState<User | null>(null);
  const [open, setOpen] = useState(false);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState("");
  const [page,setPage]=useState(1);
  const pageSize=10;
  const [form, setForm] = useState<IDPForm>(blank);
  const [draftId,setDraftId]=useState("");
  const [draftCount,setDraftCount]=useState(0);
  async function load() {
    try {
      const [r, u] = await Promise.all([api<{ items: Item[]; reviewer: boolean }>(`idp/requests?view=${reviewView?"review":"own"}`), api<User>("me")]);
      setItems(r.items); setReviewer(r.reviewer); setProfile(u);
      const drafts=await api<{items:Item[]}>("idp/drafts");setDraftCount(drafts.items.length);
      const requested=new URLSearchParams(window.location.search).get("draft");const draft=drafts.items.find(x=>x.id===requested);
      if(draft)continueDraft(draft);
    } catch (e) { toast((e as Error).message); }
    finally { setLoading(false); }
  }
  useEffect(() => { void load(); }, [reviewView]);
  const shown = items.filter(x => (!status || x.status === status) && `${x.title} ${x.requestNumber} ${x.ownerName}`.toLowerCase().includes(query.toLowerCase()));
  const totalPages=Math.max(1,Math.ceil(shown.length/pageSize));
  const pageItems=shown.slice((page-1)*pageSize,page*pageSize);
  const total = costs.reduce((sum, key) => sum + amount(form[key]), 0);
  async function submit(e: React.FormEvent) {
    e.preventDefault();const error=validateIDPForm(form);if(error){toast(error,"error");return}setBusy(true);
    try {
      const payload={ ...form, trainingCost: amount(form.trainingCost), transportCost: amount(form.transportCost), accommodationCost: amount(form.accommodationCost), idempotencyKey: crypto.randomUUID() };
      if(draftId){await api(`idp/requests/${draftId}`,"PATCH",payload);await api(`idp/requests/${draftId}/submit`,"POST",{});}else await api("idp/requests", "POST", payload);
      toast("IDP berhasil diajukan.", "success"); setOpen(false); setDraftId("");setForm(blank); await load();
    } catch (e) { toast((e as Error).message); }
    finally { setBusy(false); }
  }
  async function saveDraft(){setBusy(true);try{const payload={...form,trainingCost:amount(form.trainingCost),transportCost:amount(form.transportCost),accommodationCost:amount(form.accommodationCost)};if(draftId)await api(`idp/requests/${draftId}`,"PATCH",payload);else await api("idp/drafts","POST",payload);toast("Draft IDP tersimpan.","success");setOpen(false);setDraftId("");await load()}catch(e){toast((e as Error).message)}finally{setBusy(false)}}
  function continueDraft(x:Item){setDraftId(x.id);setForm({phone:x.phone,email:x.email,position:x.position,division:x.division,title:x.title,provider:x.provider,trainingDate:x.trainingDate,trainingUrl:x.trainingUrl,purpose:x.purpose,trainingCost:String(x.trainingCost),transportCost:String(x.transportCost),accommodationCost:String(x.accommodationCost)});setOpen(true)}
  return <>
    <PageHeading eyebrow="LAYANAN KARYAWAN" title={reviewView ? "Verifikasi IDP" : "Rencana Pengembangan Individu"} description={reviewView ? "Tinjau rencana pengembangan dari karyawan lain." : "Ajukan pelatihan dan pantau keputusan HR."} action={!reviewView ? <button className="btn primary" onClick={() => { setDraftId("");setForm({ ...blank, email: profile?.email ?? "" }); setOpen(true); }}>＋ Buat Pengajuan</button> : undefined} />
    <StatusKpis items={items} statuses={reviewView ? ["Submitted","Under Review"] : ["Draft","Submitted","Under Review","Need Revision","Approved","Rejected"]} />
    {draftCount>0&&<aside className="idp-draft-notice" role="status"><span>Kamu memiliki <strong>{draftCount} draft</strong> IDP.</span><Link href="/services/idp/drafts">Lanjutkan →</Link></aside>}
    <section className="panel"><div className="list-toolbar"><div><h2>{reviewer ? "Antrean Peninjauan IDP" : "Pengajuan Saya"}</h2><p>{shown.length} pengajuan ditemukan</p></div><div className="manpower-toolbar"><input aria-label="Cari IDP" placeholder="Cari pengajuan" value={query} onChange={e => {setQuery(e.target.value);setPage(1)}} /><select aria-label="Filter status" value={status} onChange={e => {setStatus(e.target.value);setPage(1)}}><option value="">Semua status</option>{(reviewView ? ["Submitted", "Under Review"] : ["Draft", "Submitted", "Under Review", "Need Revision", "Approved", "Rejected"]).map(x => <option key={x} value={x}>{statusLabels[x]}</option>)}</select><button className="btn" onClick={() => { setQuery(""); setStatus(""); setPage(1); }}>Atur ulang</button></div></div>
      {loading ? <div className="table-skeleton" /> : shown.length === 0 ? <div className="empty-state"><h3>Belum ada pengajuan IDP</h3><p>Pengajuan sesuai filter akan tampil di sini.</p></div> : <div className="table-scroll"><table><thead><tr><th>Nomor</th><th>Pemohon</th><th>Pelatihan</th><th>Total</th><th>Status</th><th>Aksi</th></tr></thead><tbody>{pageItems.map(x => <tr key={x.id} className="clickable-row" tabIndex={0} onClick={()=>router.push(`/services/idp/${x.id}${reviewView ? "?view=review" : ""}`)} onKeyDown={e=>{if(e.key==="Enter"||e.key===" "){e.preventDefault();router.push(`/services/idp/${x.id}${reviewView ? "?view=review" : ""}`)}}}><td><Link href={`/services/idp/${x.id}${reviewView ? "?view=review" : ""}`} onClick={e=>e.stopPropagation()}>{x.requestNumber}</Link></td><td>{x.ownerName}</td><td>{x.title}</td><td>Rp {x.totalCost.toLocaleString("id-ID")}</td><td><RequestStatusBadge status={x.status}/></td><td><Link className="btn sm" href={`/services/idp/${x.id}${reviewView ? "?view=review" : ""}`} onClick={e=>e.stopPropagation()}>Detail</Link></td></tr>)}</tbody></table></div>}{shown.length>0&&<div className="admin-pagination"><button className="btn" disabled={page<=1} onClick={()=>setPage(page-1)}>Sebelumnya</button><span>Halaman {page} dari {totalPages}</span><button className="btn" disabled={page>=totalPages} onClick={()=>setPage(page+1)}>Berikutnya</button></div>}
    </section>
    {open && <div className="modal-bg" onClick={() => !busy && setOpen(false)}><form className="modal ga-modal" onClick={e => e.stopPropagation()} onSubmit={submit}><div className="modal-head"><h2>Pengajuan IDP</h2><button type="button" className="close" onClick={() => setOpen(false)}>×</button></div><div className="modal-body"><IDPFormFields form={form} setForm={setForm} name={profile?.name??""}/></div><div className="modal-foot"><button type="button" className="btn" onClick={() => setOpen(false)}>Batal</button><button type="button" className="btn" disabled={busy} onClick={()=>void saveDraft()}>Simpan Draft</button><button className="btn primary" disabled={busy}>{busy ? "Mengirim…" : "Submit Request"}</button></div></form></div>}
  </>;
}
