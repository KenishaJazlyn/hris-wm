"use client";

import { FormEvent, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, type User } from "@/lib/api";
import { WMBrand } from "@/components/wm-brand";

function PasswordField({label,name,busy,minLength}:{label:string;name:string;busy:boolean;minLength?:number}){
  const [visible,setVisible]=useState(false);
  return <label>{label}<span className="admin-password"><input type={visible?"text":"password"} name={name} autoComplete={name==="currentPassword"?"current-password":"new-password"} minLength={minLength} maxLength={72} required disabled={busy}/><button type="button" disabled={busy} aria-label={`${visible?"Sembunyikan":"Tampilkan"} ${label.toLowerCase()}`} aria-pressed={visible} onClick={()=>setVisible(value=>!value)}>{visible?"Sembunyikan":"Tampilkan"}</button></span></label>;
}

export default function SetPasswordPage(){
  const router=useRouter();const [ready,setReady]=useState(false);const [busy,setBusy]=useState(false);const [error,setError]=useState("");
  useEffect(()=>{api<User>("auth/session").then(user=>{if(!user.mustChangePassword)router.replace("/home");else setReady(true)}).catch(()=>router.replace("/login"))},[router]);
  async function submit(event:FormEvent<HTMLFormElement>){event.preventDefault();const data=new FormData(event.currentTarget);const currentPassword=String(data.get("currentPassword")||"");const newPassword=String(data.get("newPassword")||"");const confirmation=String(data.get("confirmation")||"");if(newPassword!==confirmation){setError("Konfirmasi password baru tidak cocok.");return}setBusy(true);setError("");try{await api("auth/change-password","POST",{currentPassword,newPassword});router.replace("/login?password-changed=1")}catch(cause){setError((cause as Error).message);setBusy(false)}}
  if(!ready)return <main className="admin admin-ui login hris-login"><p>Memeriksa akun…</p></main>;
  return <main className="admin admin-ui login hris-login"><section className="admin-login-intro" aria-label="People Space"><WMBrand /><div><h2>Amankan akun<br/>People Space Anda.</h2><p>Buat password pribadi sebelum menggunakan aplikasi.</p></div><span>People Space · WM Center</span></section><div className="admin-login-form"><form className="panel stack" onSubmit={submit}><WMBrand /><div className="stack admin-login-heading"><h1>Buat password baru</h1><p className="muted">Masukkan password sementara dari email, lalu buat password baru. Setelah tersimpan, masuk kembali.</p></div><PasswordField label="Password sementara" name="currentPassword" busy={busy}/><PasswordField label="Password baru" name="newPassword" minLength={12} busy={busy}/><PasswordField label="Ulangi password baru" name="confirmation" minLength={12} busy={busy}/>{error&&<p className="form-error" role="alert">{error}</p>}<button className="btn primary" type="submit" disabled={busy}>{busy?"Menyimpan…":"Simpan dan login ulang"}</button></form></div></main>;
}
