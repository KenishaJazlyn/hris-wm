"use client";

import { FormEvent, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, type User } from "@/lib/api";
import { WMBrand } from "@/components/wm-brand";

export default function SetPasswordPage(){
  const router=useRouter();const [ready,setReady]=useState(false);const [busy,setBusy]=useState(false);const [error,setError]=useState("");
  useEffect(()=>{api<User>("auth/session").then(user=>{if(!user.mustChangePassword)router.replace("/home");else setReady(true)}).catch(()=>router.replace("/login"))},[router]);
  async function submit(event:FormEvent<HTMLFormElement>){event.preventDefault();const data=new FormData(event.currentTarget);const currentPassword=String(data.get("currentPassword")||"");const newPassword=String(data.get("newPassword")||"");const confirmation=String(data.get("confirmation")||"");if(newPassword!==confirmation){setError("Konfirmasi password baru tidak cocok.");return}setBusy(true);setError("");try{await api("auth/change-password","POST",{currentPassword,newPassword});router.replace("/login?password-changed=1")}catch(cause){setError((cause as Error).message);setBusy(false)}}
  if(!ready)return <main className="admin admin-ui login hris-login"><p>Memeriksa akun…</p></main>;
  return <main className="admin admin-ui login hris-login"><section className="admin-login-intro" aria-label="People Space"><WMBrand /><div><h2>Amankan akun<br/>People Space Anda.</h2><p>Buat password pribadi sebelum menggunakan aplikasi.</p></div><span>People Space · WM Center</span></section><div className="admin-login-form"><form className="panel stack" onSubmit={submit}><WMBrand /><div className="stack admin-login-heading"><h1>Buat password baru</h1><p className="muted">Masukkan password sementara dari email, lalu buat password baru. Setelah tersimpan, masuk kembali.</p></div><label>Password sementara<input type="password" name="currentPassword" autoComplete="current-password" required disabled={busy}/></label><label>Password baru<input type="password" name="newPassword" autoComplete="new-password" minLength={12} maxLength={72} required disabled={busy}/></label><label>Ulangi password baru<input type="password" name="confirmation" autoComplete="new-password" minLength={12} maxLength={72} required disabled={busy}/></label>{error&&<p className="form-error" role="alert">{error}</p>}<button className="btn primary" type="submit" disabled={busy}>{busy?"Menyimpan…":"Simpan dan login ulang"}</button></form></div></main>;
}
