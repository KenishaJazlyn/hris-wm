"use client";

import Link from "next/link";
import { FormEvent, useEffect, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import { EmptyState, LoadingState, PendingButton } from "@/components/admin-ui";
import { PageBanner } from "@/components/workspace";
import { api } from "@/lib/api";
import { useToast } from "@/components/toast";

type Employee={id:string;employeeCode:string;fullName:string;email:string;department:string;branchId:string|null;branchName:string;position:string;employmentType:string;employmentStatus:string;joinDate:string|null;contractEnd:string|null;managerId:string|null;personal?:Record<string,unknown>;identity?:Record<string,unknown>;payroll?:Record<string,unknown>;version:number;resignDate?:string|null;resignReason?:string|null;deletedAt?:string|null;history?:{action:string;details:unknown;createdAt:string;actor:string}[];branchTransfers?:{from:string;to:string;effectiveDate:string;reason:string;status:string;createdAt:string}[]};
type Branch={id:string;name:string;status:string};
type Action="transfer"|"resign"|null;
const pretty=(key:string)=>key.replace(/([A-Z])/g," $1").replace(/^./,s=>s.toUpperCase());
const historyLabels:Record<string,string>={"employee.created":"Employee dibuat","employee.updated":"Data employee diperbarui","employee.branch_transfer_scheduled":"Transfer cabang dijadwalkan","employee.branch_transfer_effective":"Transfer cabang berlaku","employee.resignation_scheduled":"Resign dijadwalkan","employee.resigned":"Employee resign","employee.deleted":"Employee dihapus dari direktori"};
function historySummary(details:unknown){
  if(!details)return "";
  let value:unknown=details;
  if(typeof details==="string"){try{value=JSON.parse(details)}catch{return details}}
  if(typeof value!=="object"||Array.isArray(value)||value===null)return String(value);
  const labels:Record<string,string>={fullName:"Nama",employeeCode:"Employee ID",fromBranchId:"Dari cabang",toBranchId:"Ke cabang",destination:"Cabang tujuan",effectiveDate:"Tanggal efektif",reason:"Alasan",source:"Sumber"};
  return Object.entries(value as Record<string,unknown>).map(([key,item])=>`${labels[key]??pretty(key)}: ${String(item??"—")}`).join(" · ");
}

export default function EmployeeDetailPage(){
  const {id}=useParams<{id:string}>();const router=useRouter();const toast=useToast();
  const [employee,setEmployee]=useState<Employee|null>(null);const [branches,setBranches]=useState<Branch[]>([]);const [permissions,setPermissions]=useState<string[]>([]);const [loading,setLoading]=useState(true);const [busy,setBusy]=useState(false);const [action,setAction]=useState<Action>(null);
  const allowed=(permission:string)=>permissions.includes("user.manage")||permissions.includes(`directory.employees.${permission}`);
  async function refresh(){const e=await api<Employee>(`directory/employees/${encodeURIComponent(id)}`);setEmployee(e)}
  useEffect(()=>{let cancelled=false;Promise.all([api<Employee>(`directory/employees/${encodeURIComponent(id)}`),api<Branch[]>("branches"),api<{permissions:string[]}>("auth/session")]).then(([e,b,s])=>{if(cancelled)return;setEmployee(e);setBranches(b);setPermissions(s.permissions)}).catch(error=>{if(!cancelled)toast((error as Error).message)}).finally(()=>{if(!cancelled)setLoading(false)});return()=>{cancelled=true}},[id,toast]);
  async function submitAction(event:FormEvent<HTMLFormElement>){event.preventDefault();if(!employee)return;const form=new FormData(event.currentTarget);const payload=action==="transfer"?{destinationBranchId:String(form.get("destinationBranchId")||""),effectiveDate:String(form.get("effectiveDate")||""),reason:String(form.get("reason")||"").trim()}:{effectiveDate:String(form.get("effectiveDate")||""),reason:String(form.get("reason")||"").trim()};setBusy(true);try{await api(`directory/employees/${encodeURIComponent(employee.id)}/${action}`,"POST",payload);setAction(null);await refresh();toast(action==="transfer"?"Transfer cabang tersimpan.":"Resign tersimpan.","success")}catch(error){toast((error as Error).message)}finally{setBusy(false)}}
  async function softDelete(){if(!employee||!window.confirm(`Hapus ${employee.fullName} dari direktori? Riwayat tetap disimpan.`))return;try{await api(`directory/employees/${encodeURIComponent(employee.id)}`,"DELETE");toast("Karyawan disembunyikan dari direktori.","success");router.push("/directory")}catch(error){toast((error as Error).message)}}
  if(loading)return <LoadingState label="Memuat profil karyawan…"/>;
  if(!employee)return <EmptyState title="Profil tidak tersedia">Karyawan tidak ditemukan atau akses profil tidak diizinkan.</EmptyState>;
  const profile=(title:string,values?:Record<string,unknown>)=>values&&Object.keys(values).length>0&&<section className="panel employee-detail-section"><h2>{title}</h2><div className="employee-detail-grid">{Object.entries(values).map(([key,value])=><div key={key}><small>{pretty(key)}</small><strong>{String(value??"—")||"—"}</strong></div>)}</div></section>;
  const active=employee.employmentStatus==="Active"&&!employee.deletedAt;
  const pendingTransfer=employee.branchTransfers?.some(transfer=>transfer.status==="Scheduled")??false;
  const transfers=employee.branchTransfers??[];
  const history=employee.history??[];
  return <div className="employee-detail-page">
    <PageBanner eyebrow="EMPLOYEE PROFILE" title={employee.fullName} description={`${employee.employeeCode} · ${employee.email||"Email belum diisi"}`} action={<div className="employee-detail-actions"><Link className="btn" href="/directory">Kembali ke direktori</Link>{allowed("edit")&&<Link className="btn primary" href={`/directory/${employee.id}/edit`}>Edit Employee</Link>}{active&&!pendingTransfer&&allowed("transfer_branch")&&<button className="btn" type="button" onClick={()=>setAction("transfer")}>Transfer Branch</button>}{active&&!employee.resignDate&&allowed("resign")&&<button className="btn danger" type="button" onClick={()=>setAction("resign")}>Resign</button>}{employee.employmentStatus==="Resigned"&&allowed("delete")&&<button className="btn danger" type="button" onClick={()=>void softDelete()}>Hapus dari direktori</button>}</div>}/>
    <section className="panel employee-detail-section"><div className="employee-detail-title"><h2>Info Pekerjaan</h2><span className={`chip ${active?"active":"inactive"}`}>{employee.employmentStatus}</span></div><div className="employee-detail-grid"><div><small>Employee ID</small><strong>{employee.employeeCode}</strong></div><div><small>Email Perusahaan</small><strong>{employee.email||"—"}</strong></div><div><small>Posisi</small><strong>{employee.position||"—"}</strong></div><div><small>Divisi</small><strong>{employee.department||"—"}</strong></div><div><small>Cabang</small><strong>{employee.branchName||"—"}</strong></div><div><small>Tipe pekerjaan</small><strong>{employee.employmentType}</strong></div><div><small>Tanggal bergabung</small><strong>{employee.joinDate||"—"}</strong></div><div><small>Akhir kontrak</small><strong>{employee.contractEnd||"—"}</strong></div>{employee.resignDate&&<div><small>Tanggal resign</small><strong>{employee.resignDate}</strong></div>}{employee.resignReason&&<div><small>Alasan resign</small><strong>{employee.resignReason}</strong></div>}</div></section>
    {profile("Data Personal",employee.personal)}{profile("Identitas & Alamat",employee.identity)}{profile("Info Payroll",employee.payroll)}
    {transfers.length>0&&<section className="panel employee-detail-section"><h2>Riwayat Transfer Cabang</h2><div className="employee-lifecycle-list">{transfers.map((transfer,index)=><article key={`${transfer.createdAt}-${index}`}><strong>{transfer.from} → {transfer.to}</strong><span>{transfer.effectiveDate} · {transfer.status}</span><small>{transfer.reason}</small></article>)}</div></section>}
    {history.length>0&&<section className="panel employee-detail-section"><h2>Riwayat Perubahan</h2><div className="history-list employee-change-history">{history.map((item,index)=><div key={`${item.createdAt}-${index}`}><strong>{historyLabels[item.action]??pretty(item.action.replace(/^employee\./,""))}</strong><span>{historySummary(item.details)||"Tidak ada rincian perubahan."}</span><small>Diubah oleh <b>{item.actor||"Sistem"}</b> · {item.createdAt?new Date(item.createdAt).toLocaleString("id-ID"):"—"}</small></div>)}</div></section>}
    {action&&<section className="panel employee-action-panel"><header><div><p className="eyebrow">EMPLOYEE LIFECYCLE</p><h2>{action==="transfer"?"Transfer Branch":"Resign Employee"}</h2><p>{employee.fullName} · {employee.employeeCode}</p></div><button className="btn" type="button" onClick={()=>setAction(null)}>Batal</button></header><form className="employee-action-form" onSubmit={submitAction}>
      {action==="transfer"&&<label className="employee-form-field"><span>Cabang Tujuan <b className="employee-required">*</b></span><select required name="destinationBranchId" defaultValue=""><option value="">Pilih cabang aktif</option>{branches.filter(b=>b.status==="Active"&&b.id!==employee.branchId).map(b=><option key={b.id} value={b.id}>{b.name}</option>)}</select></label>}
      <label className="employee-form-field"><span>{action==="transfer"?"Tanggal Efektif":"Tanggal Resign"} <b className="employee-required">*</b></span><input name="effectiveDate" type="date" min={action==="transfer"?new Date().toISOString().slice(0,10):employee.joinDate||undefined} defaultValue={new Date().toISOString().slice(0,10)} required/></label>
      <label className="employee-form-field employee-form-wide"><span>Alasan <b className="employee-required">*</b></span><textarea name="reason" rows={3} required maxLength={1000}/></label>
      {action==="transfer"&&<p className="employee-action-note">Employee ID tetap. Histori presensi dan Seeds masa lalu dipertahankan. Jadwal cabang tujuan perlu disiapkan untuk tanggal efektif.</p>}
      {action==="resign"&&<p className="employee-action-note">Akun login dinonaktifkan pada tanggal efektif. Riwayat employee dan attendance tetap tersimpan.</p>}
      <div className="employee-action-footer"><button className="btn" type="button" onClick={()=>setAction(null)}>Batal</button><PendingButton className={`btn ${action==="resign"?"danger":"primary"}`} type="submit" busy={busy}>{action==="transfer"?"Simpan Transfer":"Konfirmasi Resign"}</PendingButton></div>
    </form></section>}
  </div>;
}
