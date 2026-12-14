"use client";

import { FormEvent, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { api } from "@/lib/api";
import { EmptyState, LoadingState, PendingButton } from "@/components/admin-ui";
import { PageBanner } from "@/components/workspace";
import { useToast } from "@/components/toast";
import regions from "@/lib/indonesia-regions.json";

type Employee = { id:string; employeeCode:string; fullName:string; email:string; department:string; branchId:string|null; branchName:string; position:string; employmentType:string; employmentStatus:string; joinDate:string|null; contractEnd:string|null; managerId:string|null; personal?:Record<string,unknown>; identity?:Record<string,unknown>; payroll?:Record<string,unknown>; version:number };
type Branch = { id:string; code:string; name:string; status:string };
type Division = { id:string; name:string; status:string };
type FormState = Record<string,string>;
type RecordKey="family"|"emergency"|"formal"|"informal"|"experience"|"additional";
type ProfileRow=Record<string,string>;
const employeeRecordFields:Record<RecordKey,{title:string;fields:{key:string;label:string;type?:string;required?:boolean}[]}>= {
  family:{title:"Family Members",fields:[{key:"name",label:"Full Name",required:true},{key:"relationship",label:"Relationship"},{key:"birth",label:"Birthdate",type:"date"},{key:"gender",label:"Gender"},{key:"occupation",label:"Occupation"},{key:"phone",label:"Phone Number",type:"tel"}]},
  emergency:{title:"Emergency Contact",fields:[{key:"name",label:"Contact Name",required:true},{key:"relationship",label:"Relationship"},{key:"phone",label:"Phone Number",type:"tel",required:true},{key:"alternate",label:"Alternative Phone Number",type:"tel"}]},
  formal:{title:"Formal Education",fields:[{key:"institution",label:"Institution Name",required:true},{key:"degree",label:"Degree"},{key:"study",label:"Field of Study"},{key:"period",label:"Period"},{key:"grade",label:"Grade"}]},
  informal:{title:"Informal Education",fields:[{key:"name",label:"Training Name",required:true},{key:"organizer",label:"Organizer"},{key:"date",label:"Date",type:"date"},{key:"certificate",label:"Certificate / Reference"}]},
  experience:{title:"Working Experience",fields:[{key:"company",label:"Company",required:true},{key:"position",label:"Job Position"},{key:"start",label:"Start Date",type:"date"},{key:"end",label:"End Date",type:"date"},{key:"description",label:"Description"}]},
  additional:{title:"Additional Info",fields:[{key:"label",label:"Information Name",required:true},{key:"value",label:"Information Value",required:true}]},
};
const personalFields:[string,string,string?][] = [
  ["firstName","Nama Depan","text"],["lastName","Nama Belakang","text"],["phone","No. Handphone","tel"],["personalEmail","Email Pribadi","email"],["alternatePhone","No. Handphone Cadangan","tel"],["birthPlace","Tempat Lahir","text"],["birthday","Tanggal Lahir","date"],["gender","Jenis Kelamin"],["maritalStatus","Status Pernikahan"],["bloodType","Golongan Darah"],["religion","Agama"],
];
const identityFields:[string,string,string?][] = [
  ["nik","NIK","text"],["passportNumber","Nomor Paspor","text"],["passportExpiry","Tanggal Masa Berlaku Paspor","date"],
  ["ktpProvince","Provinsi KTP"],["ktpRegency","Kabupaten / Kota KTP"],["ktpDistrict","Kecamatan KTP"],["ktpVillage","Kelurahan / Desa KTP"],["ktpStreet","Nama Jalan, No. Rumah, RT/RW"],["ktpPostal","Kode Pos KTP"],
  ["domicileProvince","Provinsi Domisili"],["domicileRegency","Kabupaten / Kota Domisili"],["domicileDistrict","Kecamatan Domisili"],["domicileVillage","Kelurahan / Desa Domisili"],["domicileStreet","Nama Jalan, No. Rumah, RT/RW Domisili"],["domicilePostal","Kode Pos Domisili"],
];
const payrollFields:[string,string,string?][] = [["bank","Bank"],["bankAccount","Nomor Rekening"],["payrollStatus","Status Payroll"],["bpjsTk","BPJS Ketenagakerjaan (TK)"],["bpjsHealth","BPJS Kesehatan"]];
const blank:FormState = { employeeCode:"",firstName:"",lastName:"",phone:"",personalEmail:"",alternatePhone:"",birthPlace:"",birthday:"",gender:"",maritalStatus:"",bloodType:"",religion:"",nik:"",passportNumber:"",passportExpiry:"",ktpProvince:"",ktpRegency:"",ktpDistrict:"",ktpVillage:"",ktpStreet:"",ktpPostal:"",domicileSame:"false",domicileProvince:"",domicileRegency:"",domicileDistrict:"",domicileVillage:"",domicileStreet:"",domicilePostal:"",email:"",department:"",position:"",level:"",branchId:"",employmentType:"Permanent",joinDate:"",contractEnd:"",managerId:"",bank:"",bankAccount:"",payrollStatus:"",bpjsTk:"",bpjsHealth:"",employmentStatus:"Active" };
const val=(source:Record<string,unknown>|undefined,key:string)=>String(source?.[key]??"");

export default function DirectoryEmployeeForm({ employeeId }: { employeeId?:string }) {
  const router=useRouter(); const toast=useToast();
  const [form,setForm]=useState<FormState>(blank); const [branches,setBranches]=useState<Branch[]>([]); const [divisions,setDivisions]=useState<Division[]>([]); const [employees,setEmployees]=useState<Employee[]>([]); const [permissions,setPermissions]=useState<string[]>([]); const [loading,setLoading]=useState(true); const [busy,setBusy]=useState(false); const [version,setVersion]=useState(1); const [dirty,setDirty]=useState(false);
  const [profileExtra,setProfileExtra]=useState<Partial<Record<RecordKey,ProfileRow[]>>>({}); const [previewCode,setPreviewCode]=useState(""); const [previewLoading,setPreviewLoading]=useState(false); const [confirmOpen,setConfirmOpen]=useState(false); const [confirmPreparing,setConfirmPreparing]=useState(false);
  const allowed=(key:string)=>permissions.includes("user.manage")||permissions.includes(`directory.employees.${key}`);
  const canEdit=allowed(employeeId?"edit":"create");
  const privateReady=allowed("view_personal")&&allowed("view_identity")&&allowed("view_payroll");

  useEffect(()=>{
    let cancelled=false;
    Promise.all([api<Branch[]>("branches"),api<{permissions:string[] }>("auth/session"),api<{items:Employee[]}>("directory/employees?status=Active&limit=250"),api<Division[]>("divisions")])
      .then(async([b,s,list,d])=>{
        if(cancelled)return; setBranches(b); setDivisions(d); setPermissions(s.permissions); setEmployees(list.items);
        if(employeeId){const e=await api<Employee>(`directory/employees/${encodeURIComponent(employeeId)}`);if(cancelled)return;const p=e.personal||{},i=e.identity||{},pay=e.payroll||{};const name=e.fullName.trim().split(/\s+/);setVersion(e.version);setProfileExtra((p.profileExtra as Partial<Record<RecordKey,ProfileRow[]>>)||{});setForm({...blank,employeeCode:e.employeeCode,firstName:val(p,"firstName")||name[0]||"",lastName:val(p,"lastName")||name.slice(1).join(" "),phone:val(p,"phone"),personalEmail:val(p,"personalEmail"),alternatePhone:val(p,"alternatePhone"),birthPlace:val(p,"birthPlace"),birthday:val(p,"birthday"),gender:val(p,"gender"),maritalStatus:val(p,"maritalStatus"),bloodType:val(p,"bloodType"),religion:val(p,"religion"),nik:val(i,"nik"),passportNumber:val(i,"passportNumber"),passportExpiry:val(i,"passportExpiry"),ktpProvince:val(i,"ktpProvince"),ktpRegency:val(i,"ktpRegency"),ktpDistrict:val(i,"ktpDistrict"),ktpVillage:val(i,"ktpVillage"),ktpStreet:val(i,"ktpStreet"),ktpPostal:val(i,"ktpPostal"),domicileSame:String(i.domicileSame??false),domicileProvince:val(i,"domicileProvince"),domicileRegency:val(i,"domicileRegency"),domicileDistrict:val(i,"domicileDistrict"),domicileVillage:val(i,"domicileVillage"),domicileStreet:val(i,"domicileStreet"),domicilePostal:val(i,"domicilePostal"),email:e.email,department:e.department,position:e.position,level:val(p,"level"),branchId:e.branchId||"",employmentType:e.employmentType,joinDate:e.joinDate||"",contractEnd:e.contractEnd||"",managerId:e.managerId||"",employmentStatus:e.employmentStatus,bank:val(pay,"bank"),bankAccount:val(pay,"bankAccount"),payrollStatus:val(pay,"payrollStatus"),bpjsTk:val(pay,"bpjsTk"),bpjsHealth:val(pay,"bpjsHealth")} );}
      }).catch(error=>{if(!cancelled)toast((error as Error).message);}).finally(()=>{if(!cancelled)setLoading(false);});
    return()=>{cancelled=true};
  },[employeeId,toast]);

  useEffect(()=>{
    if(employeeId){setPreviewCode(form.employeeCode);return}
    if(!form.branchId||!form.position.trim()){setPreviewCode("");setPreviewLoading(false);return}
    let cancelled=false;setPreviewLoading(true);
    const timer=setTimeout(()=>{const params=new URLSearchParams({branchId:form.branchId,position:form.position.trim()});api<{employeeCode:string}>(`directory/employees/code-preview?${params}`).then(result=>{if(!cancelled)setPreviewCode(result.employeeCode)}).catch(()=>{if(!cancelled)setPreviewCode("")}).finally(()=>{if(!cancelled)setPreviewLoading(false)});},220);
    return()=>{cancelled=true;clearTimeout(timer)};
  },[employeeId,form.branchId,form.position,form.employeeCode]);

  useEffect(()=>{if(!dirty)return;const warn=(event:BeforeUnloadEvent)=>{event.preventDefault();event.returnValue=""};window.addEventListener("beforeunload",warn);return()=>window.removeEventListener("beforeunload",warn)},[dirty]);
  function change(key:string,value:string){setForm(current=>({...current,[key]:value}));setDirty(true)}
  function addRecord(key:RecordKey){setProfileExtra(current=>({...current,[key]:[...(current[key]??[]),Object.fromEntries(employeeRecordFields[key].fields.map(field=>[field.key,""]))]}));setDirty(true)}
  function changeRecord(key:RecordKey,index:number,fieldKey:string,value:string){setProfileExtra(current=>({...current,[key]:(current[key]??[]).map((row,rowIndex)=>rowIndex===index?{...row,[fieldKey]:value}:row)}));setDirty(true)}
  function removeRecord(key:RecordKey,index:number){setProfileExtra(current=>({...current,[key]:(current[key]??[]).filter((_,rowIndex)=>rowIndex!==index)}));setDirty(true)}
  function recordSection(key:RecordKey){const config=employeeRecordFields[key],rows=profileExtra[key]??[];return <section className="panel employee-form-section"><header className="employee-form-record-header"><div><h2>{config.title}</h2><p>Dapat ditambah sekarang dan diperbarui dari profil employee.</p></div><button className="btn sm" type="button" onClick={()=>addRecord(key)}>+ Tambah</button></header><div className="table-scroll employee-form-record-scroll"><table className="employee-form-record-table"><thead><tr>{config.fields.map(field=><th key={field.key}>{field.label}</th>)}<th>Aksi</th></tr></thead><tbody>{rows.length?rows.map((row,index)=><tr key={`${key}-${index}`}>{config.fields.map(field=><td key={field.key}><input aria-label={`${config.title} ${index+1} ${field.label}`} type={field.type??"text"} value={row[field.key]??""} required={field.required} onChange={event=>changeRecord(key,index,field.key,event.target.value)}/></td>)}<td><button className="btn sm danger" type="button" onClick={()=>removeRecord(key,index)}>Hapus</button></td></tr>):<tr><td className="employee-form-record-empty" colSpan={config.fields.length+1}>Belum ada data.</td></tr>}</tbody></table></div></section>}
  function toggleSameAddress(checked:boolean){setForm(current=>({...current,domicileSame:String(checked),...(checked?{domicileProvince:current.ktpProvince,domicileRegency:current.ktpRegency,domicileDistrict:current.ktpDistrict,domicileVillage:current.ktpVillage,domicileStreet:current.ktpStreet,domicilePostal:current.ktpPostal}:{})}));setDirty(true)}
  function leave(){if(dirty&&!window.confirm("Buang perubahan Employee yang belum disimpan?"))return;router.push(employeeId?`/directory/${employeeId}`:"/directory")}
  function field(key:string,label:string,type="text",required=false,options?:string[],note?:string){
    const disabled=key.startsWith("domicile")&&form.domicileSame==="true"; const value=disabled?form[`ktp${key.slice("domicile".length)}`]??"":form[key]??"";
    return <label className="employee-form-field" key={key}><span>{label}{required&&<b className="employee-required"> *</b>}</span>{options?<select name={key} required={required} value={value} onChange={e=>change(key,e.target.value)}><option value="">Pilih {label.toLowerCase()}</option>{options.map(option=><option key={option}>{option}</option>)}</select>:<input name={key} type={type} required={required} disabled={disabled} readOnly={key==="employeeCode"} value={value} onChange={e=>change(key,e.target.value)} />}{note&&<small>{note}</small>}</label>
  }
  function addressFields(prefix:"ktp"|"domicile"){
    const province=regions.provinces.find(item=>item.name===form[`${prefix}Province`]);
    const regency=province?.regencies.find(item=>item.name===form[`${prefix}Regency`]);
    const district=regency?.districts.find(item=>item.name===form[`${prefix}District`]);
    const levels:["Province"|"Regency"|"District"|"Village",string,string[]][]=[
      ["Province","Provinsi",regions.provinces.map(item=>item.name)],
      ["Regency","Kabupaten / Kota",province?.regencies.map(item=>item.name)??[]],
      ["District","Kecamatan",regency?.districts.map(item=>item.name)??[]],
      ["Village","Kelurahan / Desa",district?.villages.map(item=>item.name)??[]]
    ];
    const choose=(level:typeof levels[number][0],value:string)=>{
      setForm(current=>{const next={...current,[`${prefix}${level}`]:value};
        if(level==="Province"){next[`${prefix}Regency`]="";next[`${prefix}District`]="";next[`${prefix}Village`]="";next[`${prefix}Postal`]=""}
        if(level==="Regency"){next[`${prefix}District`]="";next[`${prefix}Village`]="";next[`${prefix}Postal`]=""}
        if(level==="District"){next[`${prefix}Village`]="";next[`${prefix}Postal`]=""}
        if(level==="Village")next[`${prefix}Postal`]=district?.villages.find(item=>item.name===value)?.postalCode??"";
        return next});setDirty(true);
    };
    return <>{levels.map(([level,label,options])=><label className="employee-form-field" key={`${prefix}${level}`}><span>{label} <b className="employee-required">*</b></span><select required value={form[`${prefix}${level}`]??""} disabled={level!=="Province"&&options.length===0} onChange={event=>choose(level,event.target.value)}><option value="">Pilih {label.toLowerCase()}</option>{options.map(option=><option key={option} value={option}>{option}</option>)}</select></label>)}{field(`${prefix}Street`,"Nama Jalan, No. Rumah, RT/RW","text",true)}<label className="employee-form-field"><span>Kode Pos <b className="employee-required">*</b></span><input required inputMode="numeric" pattern="[0-9]{5}" maxLength={5} value={form[`${prefix}Postal`]??""} onChange={event=>change(`${prefix}Postal`,event.target.value.replace(/\D/g,""))}/><small>Terisi otomatis dari kelurahan/desa; dapat dikoreksi bila perlu.</small></label></>;
  }
  function validateForm(){if(form.nik&&!/^\d{16}$/.test(form.nik)){toast("NIK harus berisi 16 digit.");return false}if([form.passportNumber,form.passportExpiry].some(Boolean)&&!(form.passportNumber&&form.passportExpiry)){toast("Nomor paspor dan masa berlaku harus diisi bersama.");return false}if(["Contract","Intern"].includes(form.employmentType)&&(!form.contractEnd||form.contractEnd<form.joinDate)){toast("Tanggal akhir kontrak wajib dan tidak boleh sebelum tanggal bergabung.");return false}return true}
  async function prepareSave(event:FormEvent<HTMLFormElement>){event.preventDefault();if(busy||confirmPreparing||!validateForm())return;if(employeeId){await saveEmployee();return}setConfirmPreparing(true);try{const params=new URLSearchParams({branchId:form.branchId,position:form.position.trim()});const result=await api<{employeeCode:string}>(`directory/employees/code-preview?${params}`);setPreviewCode(result.employeeCode);setConfirmOpen(true)}catch(error){toast((error as Error).message)}finally{setConfirmPreparing(false)}}
  async function saveEmployee(){if(busy)return;const fullName=`${form.firstName.trim()} ${form.lastName.trim()}`.trim();
    const body:Employee={id:employeeId||"",employeeCode:employeeId?form.employeeCode:"",fullName,email:form.email.trim(),department:form.department.trim(),branchId:form.branchId||null,branchName:"",position:form.position.trim(),employmentType:form.employmentType,employmentStatus:form.employmentStatus,joinDate:form.joinDate||null,contractEnd:form.contractEnd||null,managerId:form.managerId||null,version,personal:{firstName:form.firstName.trim(),lastName:form.lastName.trim(),phone:form.phone,personalEmail:form.personalEmail,alternatePhone:form.alternatePhone,birthPlace:form.birthPlace,birthday:form.birthday,gender:form.gender,maritalStatus:form.maritalStatus,bloodType:form.bloodType,religion:form.religion,level:form.level,profileExtra},identity:{nik:form.nik,passportNumber:form.passportNumber,passportExpiry:form.passportExpiry,ktpProvince:form.ktpProvince,ktpRegency:form.ktpRegency,ktpDistrict:form.ktpDistrict,ktpVillage:form.ktpVillage,ktpStreet:form.ktpStreet,ktpPostal:form.ktpPostal,domicileSame:form.domicileSame==="true",domicileProvince:form.domicileSame==="true"?form.ktpProvince:form.domicileProvince,domicileRegency:form.domicileSame==="true"?form.ktpRegency:form.domicileRegency,domicileDistrict:form.domicileSame==="true"?form.ktpDistrict:form.domicileDistrict,domicileVillage:form.domicileSame==="true"?form.ktpVillage:form.domicileVillage,domicileStreet:form.domicileSame==="true"?form.ktpStreet:form.domicileStreet,domicilePostal:form.domicileSame==="true"?form.ktpPostal:form.domicilePostal},payroll:{bank:form.bank,bankAccount:form.bankAccount,npwp:form.nik,payrollStatus:form.payrollStatus,bpjsTk:form.bpjsTk,bpjsHealth:form.bpjsHealth}};
    setBusy(true);try{const saved=await api<Employee>(employeeId?`directory/employees/${encodeURIComponent(employeeId)}`:"directory/employees",employeeId?"PATCH":"POST",body);setDirty(false);setConfirmOpen(false);toast(employeeId?"Data karyawan tersimpan.":`Karyawan tersimpan · Employee ID ${saved.employeeCode}.`,"success");router.push(`/directory/${saved.id}`)}catch(error){toast((error as Error).message)}finally{setBusy(false)}
  }
  if(loading)return <LoadingState label="Memuat form karyawan…"/>;
  if(!canEdit||!privateReady)return <EmptyState title="Akses form belum tersedia">Form master membutuhkan izin create/edit serta akses Personal, Identity, dan Payroll.</EmptyState>;
  const employeeCode=employeeId?form.employeeCode:previewLoading?"Memuat preview…":previewCode||"Pilih cabang dan posisi untuk melihat preview";
  return <div className="employee-form-page">
    <button className="btn employee-back" type="button" onClick={leave}>← {employeeId?"Kembali ke detail":"Kembali ke Employee Directory"}</button>
    <PageBanner eyebrow="EMPLOYEE DIRECTORY · MASTER DATA" title={employeeId?"Edit Employee":"Tambah karyawan"} description={employeeId?"Perbarui data karyawan. Employee ID tetap setelah dibuat.":"Isi data personal, kontak darurat, pendidikan/record, pekerjaan, identitas, dan payroll. Akun CMS dibuat terpisah."} />
    <div className="employee-form-intro"><span className="chip active">Employee ID · {employeeCode}</span><span><b className="employee-required">*</b> Field wajib · Data personal dan payroll hanya untuk HR / Admin berwenang</span></div>
    <form id="employee-form" onSubmit={prepareSave}>
      <section className="panel employee-form-section"><header><h2>Data Personal</h2><p>Data personal tidak ditampilkan pada Employee Directory publik.</p></header><div className="employee-form-grid">
        {field("firstName","Nama Depan","text",true)}{field("lastName","Nama Belakang","text",true)}{field("phone","No. Handphone","tel",true)}{field("personalEmail","Email Pribadi","email",true)}{field("alternatePhone","No. Handphone Cadangan")}{field("birthPlace","Tempat Lahir","text",true)}{field("birthday","Tanggal Lahir","date",true)}{field("gender","Jenis Kelamin","text",true,["Laki-laki","Perempuan"])}{field("maritalStatus","Status Pernikahan","text",false,["Belum Menikah","Menikah","Cerai Hidup","Cerai Mati"])}{field("bloodType","Golongan Darah","text",false,["A","B","AB","O","Tidak Diketahui"])}{field("religion","Agama","text",false,["Islam","Kristen","Katolik","Hindu","Buddha","Konghucu","Lainnya"])}
      </div></section>
      <section className="panel employee-form-section"><header><h2>Identitas & Alamat</h2><p>Alamat dipisahkan sesuai alamat KTP dan domisili.</p></header><div className="employee-form-grid">
        {field("nik","NIK","text",true,undefined,"NPWP menggunakan NIK yang tercatat di sini.")}{field("passportNumber","Nomor Paspor")}{field("passportExpiry","Tanggal Masa Berlaku Paspor","date")}
        <div className="employee-form-subtitle">Alamat KTP</div>{addressFields("ktp")}
        <label className="employee-copy-address"><input type="checkbox" checked={form.domicileSame==="true"} onChange={e=>toggleSameAddress(e.target.checked)}/> Alamat domisili sama dengan alamat KTP</label>
        {form.domicileSame!=="true"&&<><div className="employee-form-subtitle">Alamat Domisili</div>{addressFields("domicile")}</>}
      </div></section>
      <section className="panel employee-form-section"><header><h2>Info Pekerjaan</h2><p>User Account serta permission dikelola terpisah.</p></header><div className="employee-form-grid">
        <label className="employee-form-field"><span>Employee ID · Otomatis</span><input readOnly value={employeeCode}/><small>Nomor tetap setelah karyawan dibuat.</small></label>
        {field("department","Divisi","text",true,divisions.filter(d=>d.status==="Active"||d.name===form.department).map(d=>d.name))}{field("position","Pekerjaan / Role","text",true)}{field("level","Level")}
        <label className="employee-form-field"><span>Cabang <b className="employee-required">*</b></span><select required disabled={Boolean(employeeId)} value={form.branchId} onChange={e=>change("branchId",e.target.value)}><option value="">Pilih cabang</option>{branches.filter(b=>b.status==="Active").map(b=><option key={b.id} value={b.id}>{b.name}</option>)}</select>{employeeId&&<small>Gunakan aksi Transfer Branch untuk memindahkan karyawan.</small>}</label>
        {field("employmentType","Status Pekerjaan","text",true,["Permanent","Contract","Intern"])}{field("joinDate","Tanggal Bergabung","date",true)}{["Contract","Intern"].includes(form.employmentType)&&field("contractEnd","Tanggal Akhir Kontrak","date",true)}
        <label className="employee-form-field"><span>Masa Kerja · Otomatis</span><input readOnly value={form.joinDate?`${Math.max(0,Math.floor((Date.now()-new Date(`${form.joinDate}T00:00:00`).getTime())/86400000)+1)} hari`:"—"}/><small>Hari bergabung dihitung sebagai hari pertama.</small></label>
        <label className="employee-form-field"><span>Jalur Persetujuan (Direct Report)</span><select value={form.managerId} onChange={e=>change("managerId",e.target.value)}><option value="">Belum ditentukan</option>{employees.filter(e=>e.id!==employeeId).map(e=><option key={e.id} value={e.id}>{e.fullName} · {e.position}</option>)}</select></label>
        {field("email","Email Perusahaan / Login CMS","email",true)}<label className="employee-form-field"><span>Status Kepegawaian</span><input readOnly value={form.employmentStatus}/><small>Aktif/nonaktif/resigned dikelola melalui aksi pada detail karyawan.</small></label>
      </div></section>
      <section className="panel employee-form-section"><header><h2>Info Payroll</h2><p>Informasi payroll dan BPJS dibatasi untuk HR / Admin berwenang.</p></header><div className="employee-form-grid">
        {field("bank","Bank")}{field("bankAccount","Nomor Rekening")}<label className="employee-form-field"><span>NPWP (menggunakan NIK)</span><input readOnly value={form.nik}/><small>Terisi otomatis dari NIK.</small></label>{field("payrollStatus","Status Payroll")}<div className="employee-form-subtitle">Informasi BPJS</div>{field("bpjsTk","BPJS Ketenagakerjaan (TK)")}{field("bpjsHealth","BPJS Kesehatan")}
      </div></section>
      {recordSection("family")}{recordSection("emergency")}
      <div className="employee-form-record-group-heading"><h2>Education / Employee Record</h2><p>Riwayat pendidikan dan pengalaman dapat ditambahkan sekarang atau diperbarui dari profil employee.</p></div>
      {recordSection("formal")}{recordSection("informal")}{recordSection("experience")}
      {recordSection("additional")}
      <aside className="employee-next-step"><strong>Selanjutnya: User Account</strong><p>Setelah Employee disimpan, buat akun terpisah dari Account Access. Employee ID menjadi identitas kepegawaian yang tetap.</p></aside>
      <footer className="employee-form-footer"><span>Semua bagian tersimpan sebagai satu master Employee.</span><div><button className="btn" type="button" onClick={leave}>Batal</button><PendingButton className="btn primary" type="submit" busy={busy||confirmPreparing} pending={confirmPreparing?"Menyiapkan ID…":"Menyimpan…"}>{employeeId?"Simpan Perubahan":"Simpan Karyawan"}</PendingButton></div></footer>
    </form>
    {confirmOpen&&<div className="admin-modal-backdrop" role="presentation" onClick={()=>!busy&&setConfirmOpen(false)}><section className="admin-modal employee-create-confirm-modal" role="dialog" aria-modal="true" aria-labelledby="employee-create-confirm-title" onClick={event=>event.stopPropagation()}><div className="admin-modal-head"><div><p className="eyebrow">KONFIRMASI EMPLOYEE</p><h2 id="employee-create-confirm-title">Simpan karyawan baru?</h2></div><button className="admin-icon-button" type="button" aria-label="Tutup konfirmasi" disabled={busy} onClick={()=>setConfirmOpen(false)}>×</button></div><p className="employee-create-confirm-copy">Periksa Employee ID preview sebelum membuat data karyawan.</p><div className="employee-create-confirm-id"><small>Preview Employee ID</small><strong>{previewCode}</strong></div><p className="employee-create-confirm-note">Backend akan menetapkan Employee ID final yang unik saat penyimpanan.</p><div className="admin-modal-actions"><button className="btn" type="button" disabled={busy} onClick={()=>setConfirmOpen(false)}>Kembali</button><PendingButton className="btn primary" type="button" busy={busy} onClick={()=>void saveEmployee()}>Konfirmasi &amp; Simpan</PendingButton></div></section></div>}
  </div>;
}
