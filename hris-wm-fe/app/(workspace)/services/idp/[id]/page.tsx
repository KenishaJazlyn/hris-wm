"use client";
import { useEffect,useState } from "react";
import Link from "next/link";
import { useParams, useSearchParams } from "next/navigation";
import { PageHeading } from "@/components/workspace";
import { DetailFields, RequestHistory, RequestStatusBadge } from "@/components/request-detail";
import { useToast } from "@/components/toast";
import { api,type User } from "@/lib/api";
import { RevisionModal,type IDPForm,toIDPPayload,validateIDPForm } from "../idp-form";

type Request={id:string;requestNumber:string;ownerId:string;ownerName:string;phone:string;email:string;position:string;division:string;title:string;provider:string;trainingDate:string;trainingUrl:string;purpose:string;trainingCost:number;transportCost:number;accommodationCost:number;totalCost:number;status:string;note:string};
type Event={action:string;from:string;to:string;actor:string;note:string;createdAt:string};
type Decision={action:"start-review"|"approve"|"reject"|"request-revision";title:string;description:string;note:string};
const money=(value:number)=>`Rp ${value.toLocaleString("id-ID")}`;
export default function IDPDetail(){
 const {id}=useParams<{id:string}>(),toast=useToast();
 const reviewView=useSearchParams().get("view")==="review";
 const [data,setData]=useState<{request:Request;history:Event[]}|null>(null),[me,setMe]=useState<User|null>(null),[error,setError]=useState(""),[busy,setBusy]=useState(false),[note,setNote]=useState(""),[decision,setDecision]=useState<Decision|null>(null),[editOpen,setEditOpen]=useState(false),[form,setForm]=useState<IDPForm|null>(null);
 async function refresh(){setData(await api<{request:Request;history:Event[]}>(`idp/requests/${id}`))}
 useEffect(()=>{Promise.all([refresh(),api<User>("auth/session").then(setMe)]).catch(e=>setError((e as Error).message))},[id]);
 async function act(){if(!decision)return;setBusy(true);setError("");try{await api(`idp/requests/${id}/${decision.action}`,"POST",{note:decision.note});toast("Status IDP berhasil diperbarui.","success");setDecision(null);setNote("");await refresh()}catch(e){setError((e as Error).message);toast((e as Error).message)}finally{setBusy(false)}}
 function ask(action:Decision["action"],title:string,description:string){setDecision({action,title,description,note})}
 function openRevision(){if(!data)return;const x=data.request;setForm({phone:x.phone,email:x.email,position:x.position,division:x.division,title:x.title,provider:x.provider,trainingDate:x.trainingDate,trainingUrl:x.trainingUrl,purpose:x.purpose,trainingCost:String(x.trainingCost),transportCost:String(x.transportCost),accommodationCost:String(x.accommodationCost)});setEditOpen(true)}
 async function submitRevisionValues(updated:IDPForm){const validation=validateIDPForm(updated);if(validation){toast(validation,"error");return}setBusy(true);try{await api(`idp/requests/${id}`,"PATCH",toIDPPayload(updated));await api(`idp/requests/${id}/resubmit`,"POST",{});toast("Perbaikan IDP berhasil dikirim ulang.","success");setEditOpen(false);setForm(null);await refresh()}catch(e){toast((e as Error).message)}finally{setBusy(false)}}
 if(error&&!data)return <div className="state-panel error-panel"><strong>Detail tidak dapat dimuat</strong><p>{error}</p></div>;
 if(!data||!me)return <div className="table-skeleton"/>;
 const r=data.request,owner=r.ownerId===me.id,review=(me.permissions??[]).includes("idp.review")&&!owner;
 const group=(title:string,entries:[string,string][]) => <DetailFields title={title} items={entries}/>;
 return <><PageHeading eyebrow="EMPLOYEE SERVICES / IDP" title={r.requestNumber} description={`${r.title||"Draft IDP"} · ${r.status}`} action={<Link className="btn" href={reviewView ? "/services/idp?view=review" : "/services/idp"}>Kembali</Link>}/>{error&&<div className="state-panel error-panel"><strong>Aksi gagal</strong><p>{error}</p></div>}
 <div className="panel manpower-review">
  {group("Informasi Pemohon",[["Nama",r.ownerName],["Nomor Telepon",r.phone],["Email Aktif",r.email],["Posisi",r.position],["Divisi",r.division]])}
  {group("Informasi Training",[["Training yang Diajukan",r.title],["Penyelenggara",r.provider],["Tanggal Training",r.trainingDate],["Link Postingan Training",r.trainingUrl],["Tujuan Pengembangan",r.purpose]])}
  <section><h3>Estimasi Biaya</h3><div className="manpower-review-grid"><div><small>Transportasi</small><strong>{money(r.transportCost)}</strong></div><div><small>Akomodasi</small><strong>{money(r.accommodationCost)}</strong></div><div><small>Pelatihan</small><strong>{money(r.trainingCost)}</strong></div></div><div className="notice idp-total"><span>Total Estimasi Biaya</span><strong>{money(r.totalCost)}</strong></div></section>
  <section><h3>Status Request</h3><p>Status saat ini: <RequestStatusBadge status={r.status}/></p>{r.status==="Need Revision"&&<><p className="revision-note"><strong>Catatan revisi:</strong> {r.note}</p>{owner&&<button className="btn primary" onClick={openRevision}>Perbaiki &amp; Kirim Ulang</button>}</>}{owner&&r.status==="Draft"&&<Link className="btn primary" href={`/services/idp?draft=${encodeURIComponent(r.id)}`}>Lanjutkan Draft</Link>}</section>
  {review&&(r.status==="Submitted"||r.status==="Under Review")&&<section><h3>Tinjau Pengajuan</h3>{r.status==="Submitted"?<button className="btn primary" disabled={busy} onClick={()=>ask("start-review","Mulai review IDP?","Status request akan berubah menjadi Under Review.")}>Mulai Peninjauan</button>:<><label>Catatan untuk Reject / Request Revision<textarea value={note} onChange={e=>setNote(e.target.value)}/></label><div className="row"><button className="btn primary" disabled={busy} onClick={()=>ask("approve","Approve IDP?","Pengajuan training akan disetujui.")}>Setujui</button><button className="btn" disabled={busy||!note.trim()} onClick={()=>ask("reject","Reject IDP?","Keputusan reject bersifat final.")}>Tolak</button><button className="btn" disabled={busy||!note.trim()} onClick={()=>ask("request-revision","Request revision?","Pemohon akan menerima catatan revisi.")}>Minta Revisi</button></div></>}</section>}
  <RequestHistory items={data.history}/>
 </div>
 {decision&&<div className="admin-modal-backdrop manpower-confirm-backdrop" onClick={()=>!busy&&setDecision(null)}><section className="admin-modal manpower-confirm-modal" role="dialog" aria-modal="true" aria-labelledby="idp-confirm-title" onClick={e=>e.stopPropagation()}><div className="admin-modal-head"><div><p className="eyebrow">KONFIRMASI AKSI</p><h2 id="idp-confirm-title">{decision.title}</h2></div><button type="button" className="admin-icon-button" aria-label="Tutup dialog" disabled={busy} onClick={()=>setDecision(null)}>×</button></div><p className="manpower-confirm-description">{decision.description}</p><div className="close-position-summary"><p><small>Request</small><strong>{r.requestNumber}</strong></p><p><small>Pelatihan</small><strong>{r.title}</strong></p>{decision.note&&<p><small>Catatan</small><strong>{decision.note}</strong></p>}</div><div className="admin-modal-actions"><button className="btn" disabled={busy} onClick={()=>setDecision(null)}>Batal</button><button className="btn primary" disabled={busy} onClick={()=>void act()}>{busy?"Memproses…":"Konfirmasi"}</button></div></section></div>}
 {editOpen&&form&&<RevisionModal initial={form} name={r.ownerName} note={r.note} busy={busy} onClose={()=>setEditOpen(false)} onSubmit={submitRevisionValues}/>}
 </>;
}
