"use client";

import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { api, type User } from "@/lib/api";
import { PageBanner, PageHeading } from "@/components/workspace";
import { EmptyState, LoadingState } from "@/components/admin-ui";
import { useToast } from "@/components/toast";
import { DetailFields, RequestAttachments, RequestHistory, RequestProgress, RequestStatusBadge } from "@/components/request-detail";
import { StatusKpis } from "@/components/status-kpis";

type Kind = "loan" | "legal" | "referral";
type Case = { id:string; kind:Kind; requestNumber:string; ownerId:string; ownerName:string; title:string; status:string; version:number; details:Record<string,string|number|boolean>; submittedAt:string };
type FileMeta = { id:string;category:string;name:string;size:number };
type Detail = { request:Case; history:{action:string;from:string;to:string;note:string;actor:string;createdAt:string}[];files:FileMeta[];reviewer:boolean;incentive?:{eligibility:string;paymentStatus:string;version:number};incentiveHistory?:{toEligibility:string;toPayment:string;note:string;actor:string;createdAt:string}[] };
const config = {
 loan:{title:"Pinjaman Karyawan",root:"/services/loan",description:"Ajukan dan pantau pinjaman karyawan.",fields:[
  ["name","Nama lengkap","text"],["nik","NIK (16 digit)","text"],["position","Jabatan","text"],["division","Unit kerja / departemen","text"],["hireDate","Tanggal masuk kerja","date"],["monthlySalary","Gaji bulanan (Rp)","number"],["purpose","Tujuan pinjaman","textarea"],["amount","Nilai pinjaman (Rp)","number"],["tenor","Tenor (bulan)","number"]] },
 legal:{title:"Layanan Hukum",root:"/services/legal",description:"Ajukan layanan hukum secara privat.",fields:[
  ["name","Nama","text"],["whatsapp","WhatsApp","text"],["division","Divisi","text"],["email","Email","email"],["subject","Perihal","text"],["requestType","Jenis permintaan","select:Review Kontrak|Pembuatan PKS|Pembuatan Surat|Konsultasi Hukum|Perizinan / Legalitas|Lainnya"],["description","Deskripsi singkat","textarea"],["urgency","Urgensi","select:High|Medium|Low"]] },
 referral:{title:"Referral Saya",root:"/my-referrals",description:"Referensikan kandidat dan pantau prosesnya.",fields:[
  ["candidateName","Nama kandidat","text"],["position","Posisi / role","text"],["contact","Kontak kandidat","text"],["relationship","Hubungan (opsional)","text"]] }
} as const;
const path=(kind:Kind)=>`${kind}/requests`;
const date=(value:string)=>new Date(value).toLocaleDateString("id-ID",{day:"2-digit",month:"short",year:"numeric"});
const isMoneyField=(name:string)=>name==="monthlySalary"||name==="amount";
const formatMoney=(value:unknown)=>String(value??"").replace(/\D/g,"").replace(/\B(?=(\d{3})+(?!\d))/g,".");
const detailLabels:Record<string,string>={paymentPlan:"Rencana pembayaran",tenureMonths:"Masa kerja saat pengajuan (bulan)",incentiveStatus:"Status insentif"};
const detailLabel=(kind:Kind,key:string)=>config[kind].fields.find(([field])=>field===key)?.[1]??detailLabels[key]??key;
function validateLoan(form:Record<string,string|boolean|number>){
 for(const [name,label] of config.loan.fields){if(!String(form[name]??"").trim())return `${label} wajib diisi.`}
 if(!/^\d{16}$/.test(String(form.nik)))return "NIK harus 16 digit angka.";
 const hired=new Date(String(form.hireDate));if(Number.isNaN(hired.getTime())||hired>new Date())return "Tanggal masuk tidak valid.";
 for(const [name,label] of [["monthlySalary","Gaji bulanan"],["amount","Nilai pinjaman"],["tenor","Tenor"]]){
  const value=Number(form[name]);if(!Number.isSafeInteger(value)||value<=0)return `${label} harus bilangan bulat lebih dari 0.`;
 }
 if(form.consent!==true)return "Persetujuan pernyataan pengajuan wajib dicentang.";
 return "";
}
function legalEstimate(value:unknown){if(typeof value!=="string")return "Belum tersedia";const d=new Date(value);if(Number.isNaN(d.getTime()))return "Belum tersedia";let days=0;while(days<3){d.setUTCDate(d.getUTCDate()+1);if(d.getUTCDay()!==0)days++}return date(d.toISOString())}
export function StatusBadge({value}:{value:string}){return <RequestStatusBadge status={value}/> }
function ErrorText({error}:{error:string}){return error?<p className="pc-error" role="alert">{error}</p>:null}

export function CaseList({kind}:{kind:Kind}){
 const reviewView=useSearchParams().get("view")==="review";
 const [items,setItems]=useState<Case[]>([]);
 const [reviewer,setReviewer]=useState(false);
 const [loading,setLoading]=useState(true);
 const [error,setError]=useState("");
 const [query,setQuery]=useState("");
 const [filter,setFilter]=useState("");
 const [page,setPage]=useState(1);
 const [pages,setPages]=useState(1);
 const [total,setTotal]=useState(0);
 const [statusCounts,setStatusCounts]=useState<Record<string,number>>({});
 const c=config[kind];
 const statuses=reviewView?(kind==="loan"?["Submitted","Under Review"]:kind==="legal"?["Submitted","In Review","Dalam Pembuatan"]:["Submitted","Lolos Seleksi Berkas","Hiring in Progress","Hired"]):kind==="loan"?["Submitted","Under Review","Need Revision","Approved","Rejected"]:kind==="legal"?["Submitted","In Review","Menunggu Info","Dalam Pembuatan","Done"]:["Submitted","Lolos Seleksi Berkas","Hiring in Progress","Hired","Not Selected"];
 useEffect(()=>{let active=true;const timer=setTimeout(()=>{
   setLoading(true);
   api<{items:Case[];reviewer:boolean;statusCounts:Record<string,number>;pagination:{totalPages:number;totalItems:number}}>(`${path(kind)}?view=${reviewView?"review":"own"}&page=${page}&q=${encodeURIComponent(query)}&status=${encodeURIComponent(filter)}`)
    .then(x=>{if(active){setItems(x.items);setReviewer(x.reviewer);setStatusCounts(x.statusCounts??{});setPages(Math.max(1,x.pagination.totalPages));setTotal(x.pagination.totalItems);setError("")}})
    .catch(e=>{if(active)setError(e.message)})
    .finally(()=>{if(active)setLoading(false)});
 },200);return()=>{active=false;clearTimeout(timer)}},[kind,query,filter,page,reviewView]);
 const create=<Link className="btn primary" href={`${c.root}/new`}>＋ {kind==="referral"?"Referensikan Kandidat":"Buat Pengajuan"}</Link>;
 return <>
  <PageBanner title={reviewView?`Verifikasi ${c.title}`:c.title} description={reviewView?"Tinjau pengajuan dari karyawan lain.":c.description} action={reviewView?undefined:create}/>
  <StatusKpis counts={statusCounts} statuses={statuses}/>
  <section className="panel pc-list-panel">
   <div className="list-toolbar ga-toolbar">
    <div><h2>{kind==="referral"?"Daftar Referral":`Daftar ${c.title}`}</h2><p>{loading?"Memuat request…":`${total} request ditemukan`}</p></div>
    <div className="manpower-toolbar pc-search-controls">
     <input className="field ga-search" aria-label="Cari request" placeholder="Cari request" value={query} onChange={e=>{setQuery(e.target.value);setPage(1)}}/>
     <select className="field" aria-label="Filter status" value={filter} onChange={e=>{setFilter(e.target.value);setPage(1)}}><option value="">Semua status</option>{statuses.map(x=><option key={x}>{x}</option>)}</select>
     <button className="btn" onClick={()=>{setQuery("");setFilter("");setPage(1)}}>Atur ulang</button>
    </div>
   </div>
   <ErrorText error={error}/>
   {loading?<LoadingState label="Memuat request…"/>:items.length===0?<div className="pc-empty"><EmptyState title={query||filter?"Tidak ada request sesuai filter":reviewView?"Tidak ada pengajuan untuk diverifikasi":"Belum ada request"}>{query||filter?"Ubah pencarian atau filter untuk melihat request.":reviewView?"Pengajuan yang perlu Anda review akan tampil di sini.":"Request Anda akan tampil di sini."}</EmptyState>{!query&&!filter&&!reviewView&&create}</div>:<>
    <div className="table-scroll"><table><thead><tr><th>Nomor</th><th>{kind==="referral"?"Kandidat":"Perihal"}</th>{reviewer&&<th>Pemohon</th>}{kind==="loan"&&<><th>Jumlah</th><th>Tenor</th></>}{kind==="legal"&&<><th>Jenis</th><th>Urgensi</th></>}{kind==="referral"&&<><th>Posisi</th><th>Insentif</th></>}<th>Tanggal</th><th>Status</th><th>Aksi</th></tr></thead><tbody>{items.map(x=><tr key={x.id} className="clickable-row" tabIndex={0} onClick={()=>window.location.assign(`${c.root}/${x.id}${reviewView ? "?view=review" : ""}`)} onKeyDown={e=>{if(e.key==="Enter"||e.key===" "){e.preventDefault();window.location.assign(`${c.root}/${x.id}${reviewView ? "?view=review" : ""}`)}}}><td>{x.requestNumber}</td><td>{x.title}</td>{reviewer&&<td>{x.ownerName}</td>}{kind==="loan"&&<><td>Rp {Number(x.details.amount??0).toLocaleString("id-ID")}</td><td>{String(x.details.tenor??"-")} bulan</td></>}{kind==="legal"&&<><td>{String(x.details.requestType??"-")}</td><td>{String(x.details.urgency??"-")}</td></>}{kind==="referral"&&<><td>{String(x.details.position??"-")}</td><td>{String(x.details.incentiveStatus??"Pending")}</td></>}<td>{date(x.submittedAt)}</td><td><StatusBadge value={x.status}/></td><td><Link className="btn sm" href={`${c.root}/${x.id}${reviewView ? "?view=review" : ""}`} onClick={e=>e.stopPropagation()}>Detail</Link></td></tr>)}</tbody></table></div>
    <div className="admin-pagination"><button className="btn" disabled={page<=1} onClick={()=>setPage(page-1)}>Sebelumnya</button><span>Halaman {page} dari {pages}</span><button className="btn" disabled={page>=pages} onClick={()=>setPage(page+1)}>Berikutnya</button></div>
   </>}
  </section>
 </>
}

function initial(kind:Kind):Record<string,string|boolean>{return kind==="loan"?{paymentPlan:"Potong Gaji Bulanan",consent:false}:{} }
export function CaseForm({kind}:{kind:Kind}){
 const toast=useToast();
 const router=useRouter(),c=config[kind];const [form,setForm]=useState<Record<string,string|boolean>>(initial(kind)),[files,setFiles]=useState<Record<string,File|null>>({}),[legalFiles,setLegalFiles]=useState<File[]>([]),[error,setError]=useState(""),[busy,setBusy]=useState(false);const [key]=useState(()=>crypto.randomUUID());
 const categories=kind==="loan"?[["ktp","KTP"],["salary","Slip gaji"],["need","Bukti kebutuhan"]]:kind==="referral"?[["cv","CV kandidat"]]:[["attachment","Lampiran (maks. 5 file, 25 MiB total)"]];
 async function submit(e:React.FormEvent){e.preventDefault();setError("");if(kind==="loan"){const message=validateLoan(form);if(message){toast(message);return}}setBusy(true);try{
  const details:Record<string,string|boolean|number>={...form};if(kind==="loan"){for(const k of ["monthlySalary","amount","tenor"])details[k]=Number(form[k]);details.paymentPlan="Potong Gaji Bulanan"}
  const body=new FormData();body.set("details",JSON.stringify(details));body.set("idempotencyKey",key);
  for(const [category] of categories){const file=files[category];if(file)body.append(`files_${category}`,file)}
  if(kind==="legal")for(const file of legalFiles)body.append("files_attachment",file);
  const response=await api<Detail>(path(kind),"POST",body);router.push(`${c.root}/${response.request.id}`);
 }catch(e){toast(e instanceof Error?e.message:"Submit gagal.")}finally{setBusy(false)}}
 return <>
  <PageHeading eyebrow={c.title.toUpperCase()} title={kind==="referral"?"Refer a Candidate":"Add Request"} description={c.description}/>
  <form className="pc-panel pc-form" onSubmit={submit} noValidate={kind==="loan"}>
   <ErrorText error={error}/>
   {c.fields.map(([name,label,type])=><label key={name}>
    <span className="pc-field-label">{label}{name!=="relationship"&&<b className="pc-required" aria-hidden="true">*</b>}</span>
    {type==="textarea"?<textarea required value={String(form[name]??"")} onChange={e=>setForm({...form,[name]:e.target.value})}/>:type.startsWith("select:")?<select required value={String(form[name]??"")} onChange={e=>setForm({...form,[name]:e.target.value})}><option value="">Pilih</option>{type.slice(7).split("|").map(v=><option key={v}>{v}</option>)}</select>:<input required={name!=="relationship"} type={isMoneyField(name)?"text":type} inputMode={isMoneyField(name)?"numeric":undefined} min={type==="number"&&!isMoneyField(name)?1:undefined} step={type==="number"&&!isMoneyField(name)?1:undefined} value={isMoneyField(name)?formatMoney(form[name]):String(form[name]??"")} onChange={e=>setForm({...form,[name]:isMoneyField(name)?e.target.value.replace(/\D/g,""):e.target.value})}/>}
   </label>)}
   {kind==="loan"&&<>
    <p>Rencana pembayaran: Potong Gaji Bulanan. Pengajuan tidak memicu pemotongan gaji otomatis.</p>
    <p className="pc-consent-statement">Saya yang bertanda tangan di bawah ini menyatakan bahwa data yang saya berikan adalah benar dan saya bersedia mengikuti seluruh ketentuan program Employee Loan WM Center. Apabila pengajuan ini disetujui, saya memberikan izin kepada perusahaan untuk melakukan pemotongan gaji bulanan sesuai jadwal cicilan yang telah ditetapkan.</p>
    <label className="pc-consent-row"><input type="checkbox" required checked={Boolean(form.consent)} onChange={e=>setForm({...form,consent:e.target.checked})}/><span>Saya menyetujui pernyataan pengajuan pinjaman.<b className="pc-required" aria-hidden="true">*</b></span></label>
   </>}
   {kind==="referral"&&<p>CV kandidat hanya dapat diakses oleh Anda dan reviewer berwenang.</p>}
   {categories.map(([category,label])=><label key={category}>
    <span className="pc-field-label">{label}{kind==="referral"&&<b className="pc-required" aria-hidden="true">*</b>}</span>
    <input type="file" accept={kind==="legal"?".pdf,.doc,.docx,.xls,.xlsx":kind==="loan"?".pdf,.jpg,.jpeg,.png":".pdf,.doc,.docx"} required={kind==="referral"} multiple={kind==="legal"} onChange={e=>kind==="legal"?setLegalFiles(Array.from(e.target.files??[])):setFiles({...files,[category]:e.target.files?.[0]??null})}/>
    {files[category]&&<small>{files[category]?.name} ({Math.ceil((files[category]?.size??0)/1024)} KB)</small>}
   </label>)}
   <div className="pc-actions"><button className="pc-primary" disabled={busy}>{busy?"Mengirim…":"Submit"}</button><Link href={c.root}>Batal</Link></div>
  </form>
 </>
}

export function CaseDetail({kind}:{kind:Kind}){
 const toast=useToast();
 const reviewView=useSearchParams().get("view")==="review";
 const params=useParams(),id=String(params.id),c=config[kind];const [data,setData]=useState<Detail|null>(null),[error,setError]=useState(""),[busy,setBusy]=useState(false),[note,setNote]=useState(""),[incentiveNote,setIncentiveNote]=useState(""),[incentiveConfirmOpen,setIncentiveConfirmOpen]=useState(false),[edit,setEdit]=useState<Record<string,string>>({}),[revisionOpen,setRevisionOpen]=useState(false),[completeOpen,setCompleteOpen]=useState(false),[doneOpen,setDoneOpen]=useState(false),[doneNote,setDoneNote]=useState(""),[doneFile,setDoneFile]=useState<File|null>(null),[upload,setUpload]=useState<File|null>(null),[eligibility,setEligibility]=useState("Pending"),[payment,setPayment]=useState("Not Paid"),[confirmAction,setConfirmAction]=useState<{value:string;label:string}|null>(null);
 const refresh=()=>api<Detail>(`${path(kind)}/${id}`).then(setData).catch(e=>setError(e.message));useEffect(()=>{refresh()},[id,kind]);
 async function action(value:string){if(!data)return;const details={...data.request.details,...edit};if(kind==="loan"&&value==="resubmit"){const message=validateLoan(details);if(message){toast(message);return}}setBusy(true);setError("");try{for(const k of ["monthlySalary","amount","tenor"])if(k in details)details[k]=Number(details[k]);await api(`${path(kind)}/${id}/actions/${value}`,"POST",{note,version:data.request.version,details});setConfirmAction(null);if(value==="resubmit"){setRevisionOpen(false);setEdit({})}setNote("");await refresh();toast("Status request berhasil diperbarui.","success")}catch(e){toast(e instanceof Error?e.message:"Aksi gagal.")}finally{setBusy(false)}}
 async function addFile(){if(!upload)return;setBusy(true);setError("");try{const body=new FormData();body.set("file",upload);await api(`${path(kind)}/${id}/files`,"POST",body);setUpload(null);await refresh()}catch(e){setError(e instanceof Error?e.message:"Upload gagal.")}finally{setBusy(false)}}
 async function completeLegal(){if(!data||!note.trim())return;setBusy(true);setError("");try{if(upload){const body=new FormData();body.set("file",upload);await api(`${path(kind)}/${id}/files`,"POST",body)}await api(`${path(kind)}/${id}/actions/respond`,"POST",{note:note.trim(),version:data.request.version,details:data.request.details});setCompleteOpen(false);setUpload(null);setNote("");await refresh();toast("Informasi tambahan berhasil dikirim.","success")}catch(e){setError(e instanceof Error?e.message:"Informasi tambahan gagal dikirim.")}finally{setBusy(false)}}
 async function finishLegal(){if(!data||!doneNote.trim())return;setBusy(true);setError("");try{if(doneFile){const body=new FormData();body.set("file",doneFile);await api(`${path(kind)}/${id}/files`,"POST",body)}await api(`${path(kind)}/${id}/actions/done`,"POST",{note:doneNote.trim(),version:data.request.version,details:data.request.details});setDoneOpen(false);setDoneFile(null);setDoneNote("");await refresh();toast("Request Legal selesai.","success")}catch(e){setError(e instanceof Error?e.message:"Request Legal gagal diselesaikan.")}finally{setBusy(false)}}
 async function saveIncentive(){if(!data?.incentive||!incentiveNote.trim())return;setBusy(true);setError("");try{await api(`${path(kind)}/${id}/incentive`,"POST",{eligibility,paymentStatus:payment,version:data.incentive.version,note:incentiveNote.trim()});setIncentiveConfirmOpen(false);setIncentiveNote("");await refresh();toast("Status insentif berhasil diperbarui.","success")}catch(e){setError(e instanceof Error?e.message:"Status insentif gagal diperbarui.")}finally{setBusy(false)}}

 if(!data)return <><PageHeading eyebrow={c.title.toUpperCase()} title="Detail request" description="Memuat…"/><ErrorText error={error}/></>;
 const x=data.request;const actions:Record<Kind,Record<string,[string,string][]>>={loan:{Submitted:[["start-review","Start Review"]],"Under Review":[["approve","Approve"],["reject","Reject"],["request-revision","Request Revision"]]},legal:{Submitted:[["start-review","Start Review"]],"In Review":[["request-info","Minta Info"],["start-production","Dalam Pembuatan"]],"Dalam Pembuatan":[["done","Done"]]},referral:{Submitted:[["screened","Lolos Seleksi Berkas"],["not-selected","Not Selected"]],"Lolos Seleksi Berkas":[["hiring","Hiring in Progress"],["not-selected","Not Selected"]],"Hiring in Progress":[["hired","Hired"],["not-selected","Not Selected"]]}};
 return <>
  <PageHeading eyebrow={c.title.toUpperCase()} title={x.requestNumber} description={`${x.title} · ${x.ownerName}`} action={<Link className="btn" href={reviewView?kind==="referral"?"/referrals?view=review":`${c.root}?view=review`:c.root}>Kembali</Link>}/>
  <div className="panel manpower-review request-detail-panel">
   <DetailFields title="Informasi Request" items={[["Nomor Request",x.requestNumber],["Pemohon",x.ownerName],["Tanggal Pengajuan",date(x.submittedAt)]]}/>
   <DetailFields title={kind==="loan"?"Detail Pinjaman":kind==="legal"?"Detail Permintaan Legal":"Detail Referral"} items={Object.entries(x.details).filter(([key])=>!key.startsWith("consent")&&key!=="nik"&&key!=="completeInfoAt").map(([key,value])=>[detailLabel(kind,key),kind==="loan"&&isMoneyField(key)?`Rp ${formatMoney(value)}`:String(value)])}/>
   {kind==="loan"&&<section><h3>Identitas</h3><p>NIK: ••••••••••••{String(x.details.nik??"").slice(-4)}</p></section>}
   {kind==="legal"&&<section><h3>Estimasi Layanan</h3><p>Target SLA: {legalEstimate(x.details.completeInfoAt)} (3 hari Senin–Sabtu sejak informasi lengkap; hari libur belum dihitung).</p></section>}
   <section><h3>Status Request</h3><p>Status saat ini: <StatusBadge value={x.status}/></p></section>
   {kind==="loan"&&x.status==="Need Revision"&&!data.reviewer&&<section><h3>Revisi Pengajuan</h3><button className="btn primary" type="button" onClick={()=>setRevisionOpen(true)}>Perbaiki &amp; Kirim Ulang</button></section>}
   {kind==="referral"&&<RequestProgress title="Status & Progress Rekrutmen" stages={["Submitted","Lolos Seleksi Berkas","Hiring in Progress","Hired"]} current={x.status} closed={x.status==="Not Selected"}/>}
   {reviewView&&data.reviewer&&(actions[kind][x.status]??[]).length>0&&<section><h3>Tinjau Pengajuan</h3>{(x.status!=="Submitted"||kind==="referral")&&!(kind==="legal"&&x.status==="Dalam Pembuatan")&&<label>Catatan keputusan<textarea placeholder="Catatan keputusan atau revisi" value={note} onChange={e=>setNote(e.target.value)}/></label>}<div className="row">{(actions[kind][x.status]??[]).map(([value,label])=><button className={`btn ${value==="approve"||value==="start-review"||value==="hired"?"primary":value==="reject"||value==="not-selected"?"danger":""}`} key={value} disabled={busy||(["reject","request-revision","request-info","not-selected"].includes(value)&&!note.trim())} onClick={()=>kind==="legal"&&value==="done"?setDoneOpen(true):setConfirmAction({value,label})}>{label}</button>)}</div></section>}
   {!data.reviewer&&kind==="legal"&&x.status==="Menunggu Info"&&<section><h3>Informasi Tambahan</h3><button className="btn primary" type="button" onClick={()=>setCompleteOpen(true)}>Lengkapi</button></section>}
   <RequestAttachments>{data.files.some(f=>f.category!=="result")?data.files.filter(f=>f.category!=="result").map(f=><a className="btn" key={f.id} href={`/api/hris/${path(kind)}/${id}/files/${f.id}`} download={f.name}>{f.name} ({Math.ceil(f.size/1024)} KB) ↓</a>):<p>Tidak ada lampiran.</p>}</RequestAttachments>
   {kind==="legal"&&<section><h3>Dokumen Hasil Review</h3><div className="request-attachments">{data.files.some(f=>f.category==="result")?data.files.filter(f=>f.category==="result").map(f=><a className="btn" key={f.id} href={`/api/hris/${path(kind)}/${id}/files/${f.id}`} download={f.name}>{f.name} ({Math.ceil(f.size/1024)} KB) ↓</a>):<p>Belum ada dokumen hasil review.</p>}</div></section>}
   {((kind==="loan"&&x.status==="Need Revision"&&!data.reviewer))&&<section><h3>Tambah Lampiran</h3><input type="file" accept={kind==="loan"?".pdf,.jpg,.jpeg,.png":".pdf,.doc,.docx,.xls,.xlsx"} onChange={e=>setUpload(e.target.files?.[0]??null)}/><button className="btn" disabled={!upload||busy} onClick={addFile}>Upload File</button></section>}
   {kind==="referral"&&<section><h3>Insentif</h3><p>{data.incentive?.eligibility} · {data.incentive?.paymentStatus}</p><small>Perubahan insentif mengikuti kebijakan resmi dan dicatat manual oleh HR.</small>{data.reviewer&&x.status==="Hired"&&<><select value={eligibility} onChange={e=>setEligibility(e.target.value)}><option>Pending</option><option>Eligible</option><option>Ineligible</option></select><select value={payment} onChange={e=>setPayment(e.target.value)}><option>Not Paid</option><option>Paid</option></select><label>Catatan keputusan insentif<textarea value={incentiveNote} onChange={e=>setIncentiveNote(e.target.value)} placeholder="Jelaskan dasar keputusan insentif"/></label><button className="btn primary" disabled={busy||!incentiveNote.trim()} onClick={()=>{setError("");setIncentiveConfirmOpen(true)}}>Simpan Status Manual</button></>}</section>}
   <RequestHistory items={data.history}/>
   {error&&<ErrorText error={error}/>}
  </div>
  {revisionOpen&&kind==="loan"&&x.status==="Need Revision"&&<div className="admin-modal-backdrop manpower-confirm-backdrop" role="presentation" onClick={()=>!busy&&setRevisionOpen(false)}><section className="admin-modal pc-revision-modal" role="dialog" aria-modal="true" aria-labelledby="revision-title" onClick={e=>e.stopPropagation()}><div className="admin-modal-head"><div><p className="eyebrow">EMPLOYEE LOAN</p><h2 id="revision-title">Perbaiki Data</h2></div><button type="button" className="admin-icon-button" aria-label="Tutup form perbaikan" disabled={busy} onClick={()=>setRevisionOpen(false)}>×</button></div><p>Perbarui data sesuai catatan reviewer, lalu kirim ulang request {x.requestNumber}.</p><form onSubmit={e=>{e.preventDefault();void action("resubmit")}}><div className="request-revision-grid">{config.loan.fields.map(([field,label,type])=><label key={field}>{label}{type==="textarea"?<textarea required value={edit[field]??String(x.details[field]??"")} onChange={e=>setEdit({...edit,[field]:e.target.value})}/>:<input required type={type==="number"&&!isMoneyField(field)?"number":type==="date"?"date":"text"} inputMode={isMoneyField(field)?"numeric":undefined} value={isMoneyField(field)?formatMoney(edit[field]??x.details[field]):edit[field]??String(x.details[field]??"")} onChange={e=>setEdit({...edit,[field]:isMoneyField(field)?e.target.value.replace(/\D/g,""):e.target.value})}/>}</label>)}</div><div className="admin-modal-actions"><button type="button" className="btn" disabled={busy} onClick={()=>setRevisionOpen(false)}>Batal</button><button type="submit" className="btn primary" disabled={busy}>{busy?"Mengirim…":"Simpan & Kirim Ulang"}</button></div></form></section></div>}
  {completeOpen&&kind==="legal"&&x.status==="Menunggu Info"&&<div className="admin-modal-backdrop manpower-confirm-backdrop" role="presentation" onClick={()=>!busy&&setCompleteOpen(false)}><section className="admin-modal manpower-confirm-modal" role="dialog" aria-modal="true" aria-labelledby="legal-complete-title" onClick={e=>e.stopPropagation()}><div className="admin-modal-head"><div><p className="eyebrow">LEGAL REQUEST</p><h2 id="legal-complete-title">Lengkapi Informasi</h2></div><button type="button" className="admin-icon-button" aria-label="Tutup dialog" disabled={busy} onClick={()=>setCompleteOpen(false)}>×</button></div><form onSubmit={e=>{e.preventDefault();void completeLegal()}}><label>Informasi Tambahan<textarea required value={note} onChange={e=>setNote(e.target.value)} placeholder="Tulis informasi yang diminta reviewer"/></label><label>Lampiran (opsional)<input type="file" accept=".pdf,.doc,.docx,.xls,.xlsx" onChange={e=>setUpload(e.target.files?.[0]??null)}/></label>{error&&<ErrorText error={error}/>}<div className="admin-modal-actions"><button type="button" className="btn" disabled={busy} onClick={()=>setCompleteOpen(false)}>Batal</button><button type="submit" className="btn primary" disabled={busy||!note.trim()}>{busy?"Mengirim…":"Kirim Informasi"}</button></div></form></section></div>}
  {doneOpen&&kind==="legal"&&x.status==="Dalam Pembuatan"&&<div className="admin-modal-backdrop manpower-confirm-backdrop" role="presentation" onClick={()=>!busy&&setDoneOpen(false)}><section className="admin-modal manpower-confirm-modal" role="dialog" aria-modal="true" aria-labelledby="legal-done-title" onClick={e=>e.stopPropagation()}><div className="admin-modal-head"><div><p className="eyebrow">LEGAL REVIEW</p><h2 id="legal-done-title">Selesaikan Request</h2></div><button type="button" className="admin-icon-button" aria-label="Tutup dialog" disabled={busy} onClick={()=>setDoneOpen(false)}>×</button></div><p className="manpower-confirm-description">Dokumen dan catatan keputusan akan disimpan bersama status Done.</p><form onSubmit={e=>{e.preventDefault();void finishLegal()}}><label>Dokumen hasil (jika tersedia)<input type="file" accept=".pdf,.doc,.docx,.xls,.xlsx" onChange={e=>setDoneFile(e.target.files?.[0]??null)}/></label><label>Catatan keputusan<textarea required value={doneNote} onChange={e=>setDoneNote(e.target.value)} placeholder="Tulis catatan keputusan"/></label>{error&&<ErrorText error={error}/>}<div className="admin-modal-actions"><button type="button" className="btn" disabled={busy} onClick={()=>setDoneOpen(false)}>Batal</button><button type="submit" className="btn primary" disabled={busy||!doneNote.trim()}>{busy?"Memproses…":"Submit & Done"}</button></div></form></section></div>}
  {incentiveConfirmOpen&&kind==="referral"&&x.status==="Hired"&&<div className="admin-modal-backdrop manpower-confirm-backdrop" role="presentation" onClick={()=>!busy&&setIncentiveConfirmOpen(false)}><section className="admin-modal manpower-confirm-modal" role="dialog" aria-modal="true" aria-labelledby="incentive-confirm-title" onClick={e=>e.stopPropagation()}><div className="admin-modal-head"><div><p className="eyebrow">KONFIRMASI INSENTIF</p><h2 id="incentive-confirm-title">Simpan status insentif?</h2></div><button type="button" className="admin-icon-button" aria-label="Tutup dialog" disabled={busy} onClick={()=>setIncentiveConfirmOpen(false)}>×</button></div><p className="manpower-confirm-description">Perubahan status akan dicatat dan pemohon akan diberi notifikasi.</p><div className="close-position-summary"><p><small>Referral</small><strong>{x.requestNumber}</strong></p><p><small>Eligibility</small><strong>{eligibility}</strong></p><p><small>Pembayaran</small><strong>{payment}</strong></p><p><small>Catatan keputusan</small><strong>{incentiveNote}</strong></p></div>{error&&<ErrorText error={error}/>}<div className="admin-modal-actions"><button type="button" className="btn" disabled={busy} onClick={()=>setIncentiveConfirmOpen(false)}>Batal</button><button type="button" className="btn primary" disabled={busy} onClick={()=>void saveIncentive()}>{busy?"Menyimpan…":"Konfirmasi"}</button></div></section></div>}
  {confirmAction&&<div className="admin-modal-backdrop manpower-confirm-backdrop" role="presentation" onClick={()=>!busy&&setConfirmAction(null)}><section className="admin-modal manpower-confirm-modal" role="dialog" aria-modal="true" aria-labelledby="case-confirm-title" onClick={e=>e.stopPropagation()}><div className="admin-modal-head"><div><p className="eyebrow">KONFIRMASI AKSI</p><h2 id="case-confirm-title">{confirmAction.label} request?</h2></div><button type="button" className="admin-icon-button" aria-label="Tutup dialog" disabled={busy} onClick={()=>setConfirmAction(null)}>×</button></div><p className="manpower-confirm-description">Status request akan diperbarui dan dicatat pada riwayat.</p><div className="close-position-summary"><p><small>Request</small><strong>{x.requestNumber}</strong></p><p><small>{kind==="loan"?"Tujuan Peminjaman":kind==="legal"?"Perihal":"Kandidat"}</small><strong>{x.title}</strong></p>{note&&<p><small>Catatan</small><strong>{note}</strong></p>}</div><div className="admin-modal-actions"><button className="btn" disabled={busy} onClick={()=>setConfirmAction(null)}>Batal</button><button className="btn primary" disabled={busy} onClick={()=>void action(confirmAction.value)}>{busy?"Memproses…":"Konfirmasi"}</button></div></section></div>}
 </>
}
