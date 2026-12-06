# PRD implementasi: Loan, Legal, Referral

Sumber: HR017–HR018, HR021–HR025 pada tiket penerimaan; V44 untuk pola visual dan CV; ERD, matriks role, serta workflow di direktori ini. Status: rancangan siap implementasi untuk perilaku yang sudah ditentukan. Aturan yang ditandai **keputusan rilis** memerlukan kebijakan bisnis sebelum fitur terkait dibuka.

## Pola sistem bersama

- Backend Go/Gin `/v1` mengotorisasi setiap list, detail, transisi, dan unduhan; Next.js memakai proxy sesi yang sudah ada. Pemilik melihat miliknya; HR Reviewer melihat antrean dan melakukan aksi. Legal Reviewer perlu grant eksplisit, bukan disimpulkan dari nama role. Superadmin hanya memperoleh akses data sensitif bila grant operasional eksplisit.
- Entitas: `requests` (nomor, jenis, owner, status, submitted_at), tabel detail bertipe (`loan_request_details`, `legal_request_details`), `request_events`, `attachments`, `notifications`; `referrals`, `referral_events`, `referral_incentives`, `referral_incentive_events`. FK, unique request number, optimistic version, dan transaksi untuk update status + event + notifikasi. File privat; metadata dan isi diautorisasi ulang saat download.
- Satu `RequestPageHeader` (judul, deskripsi, tombol tambah), `StatusBadge`, `RequestToolbar` (search, filter status, pagination), `RequestTable`, `DetailHeader`, `EventTimeline`, `AttachmentList`, `DecisionDialog`, `FormField` dan `EmptyState`. Gunakan token warna dan komponen workspace yang sudah ada; jangan membuat gaya per modul sendiri.
- Filter/search dilakukan server-side dan terikat scope aktor. Tabel mobile menjadi kartu dengan field utama dan aksi sama. Semua submit/action memakai loading, error field, toast, konfirmasi aksi reviewer, dan pencegahan double submit melalui idempotency key.

## 1. Employee Loan — HR017–HR018

**Tujuan dan rute.** Employee Services → Employee Loan → `+ Add Request` → formulir → detail; My Requests → detail. HR Reviewer: antrean Loan → detail → review. Employee list hanya miliknya; HR Reviewer melihat seluruh antrean yang diizinkan.

**UI.** Banner `RequestPageHeader` dengan CTA tambah untuk Employee. Tabel Employee: nomor, tanggal, tujuan, jumlah (Rp), tenor, status, aksi Detail. Tabel HR menambah pemohon dan submitted_at; filter status, search nomor/nama, urut antrean tertua. Detail memisahkan data pemohon, pembiayaan, pernyataan, lampiran, dan timeline. Employee mendapat Edit & Resubmit hanya saat Need Revision. Reviewer mendapat Start Review, Approve, Reject, Request Revision sesuai status; dialog menuntut catatan untuk Reject/Revision.

**Data/validasi.** Nama, NIK tepat 16 digit, jabatan, unit/departemen, tanggal masuk, gaji bulanan valid dan positif, masa kerja; tujuan, nilai pinjaman positif, tenor integer positif, rencana pembayaran `Potong Gaji Bulanan`; slot opsional KTP, slip gaji, bukti kebutuhan; checkbox pernyataan wajib dan default kosong. Simpan versi teks pernyataan, actor, timestamp di server. Mask NIK pada list dan tampilan non-esensial. Backend menghitung masa kerja dari tanggal masuk; jangan percaya nilai kiriman klien. Implementasi sementara mengikuti V44: PDF/JPG/PNG, 8 MiB per slot. Format/ukuran final serta nilai maksimum/tenor adalah **keputusan rilis**.

```mermaid
sequenceDiagram
  Employee->>UI: Isi form, file, setuju pernyataan
  UI->>API: Submit + idempotency key
  API->>DB: Validasi, simpan request/file/event/notifikasi secara atomik
  API-->>UI: ID, Submitted
  HR Reviewer->>API: Start Review lalu keputusan
  API->>DB: Cek permission, version, transisi; tulis event + notifikasi
  API-->>Employee: Status dan catatan
  Employee->>API: Edit dan resubmit ID sama jika Need Revision
```

**Status.** Submitted → Under Review → Approved / Rejected / Need Revision; Need Revision → Submitted lewat resubmit ID yang sama. Rejected final. Approval tidak mencairkan pinjaman atau memotong gaji.

**Acceptance criteria.** Employee lain mendapat 403/404 untuk list, detail, dan file; HR Reviewer berizin dapat review; semua field dan persetujuan tervalidasi server; file privat tersimpan dan dapat diunduh setelah login ulang; double submit satu request; keputusan dan revisi tercatat dengan actor/waktu/catatan; pemohon menerima notifikasi; resubmit mempertahankan ID dan history; keputusan ilegal ditolak tanpa perubahan parsial.

## 2. Legal Request — HR021–HR022

**Tujuan dan rute.** Employee Services → Legal Request → `+ Add Request` → detail; My Requests → detail. Legal Reviewer: antrean Legal → detail → update status/upload hasil. Grant reviewer Legal harus didefinisikan dalam permission catalog.

**UI.** Banner CTA tambah. Tabel Employee: ID, perihal, jenis, urgensi, tanggal, status, estimasi SLA, aksi Detail. Tabel reviewer menambah pemohon dan aksi Review. Toolbar search perihal/ID; filter status, urgensi, jenis; urut High → Medium → Low lalu tertua. Detail berisi data pemohon, ringkasan, lampiran, status/SLA, tanya jawab informasi, hasil, timeline. Badge status mengikuti palet bersama; urgensi memiliki badge tersendiri. Reviewer hanya melihat aksi transisi sah; Employee melihat `Lengkapi Informasi` saat Menunggu Info.

**Data/validasi.** Nama, WhatsApp, divisi, email, perihal, jenis (`Review Kontrak`, `Pembuatan PKS`, `Pembuatan Surat`, `Konsultasi Hukum`, `Perizinan / Legalitas`, `Lainnya`), deskripsi, urgensi (`High`, `Medium`, `Low`) wajib. Email dan kontak divalidasi. Lampiran PDF/DOC/DOCX/XLS/XLSX, paling banyak 5, masing-masing ≤10 MiB, total ≤25 MiB; cek ekstensi, MIME terdeteksi, ukuran, dan akses download. Gagal upload membatalkan submit. Catatan permintaan info wajib. SLA target 3 hari Senin–Sabtu sejak informasi lengkap; kalender libur, pause/resume, dan batas jam adalah **keputusan rilis**; tampilkan target sebagai estimasi dengan aturan yang disetujui, jangan mengklaim tepat waktu sebelum aturan lengkap.

```mermaid
sequenceDiagram
  Employee->>API: Submit data dan lampiran
  API->>DB: Simpan atomik Submitted + event + notifikasi
  Legal Reviewer->>API: Start Review
  Legal Reviewer->>API: Minta info + catatan
  API-->>Employee: Menunggu Info + notifikasi
  Employee->>API: Tambah jawaban/lampiran
  API->>DB: Simpan jawaban/event; kembali In Review
  Legal Reviewer->>API: Dalam Pembuatan lalu Done + hasil bila ada
  API-->>Employee: Notifikasi; hasil privat tersedia
```

**Status.** Submitted → In Review → Menunggu Info → In Review → Dalam Pembuatan → Done; In Review juga dapat langsung ke Dalam Pembuatan. Done bukan approval formal. Tidak ada Reject/Cancel tanpa aturan baru.

**Acceptance criteria.** Scope data dan file diuji melalui URL/API langsung; validasi seluruh field/lampiran di backend; status transisi ilegal dan konflik versi ditolak; Menunggu Info mensyaratkan catatan; jawaban employee tidak menghapus history; hasil hanya diunduh owner/reviewer; notifikasi tiap handoff; estimasi SLA memakai kalender yang disepakati dan terlacak dari waktu informasi lengkap.

## 3. Employee Referral — HR023–HR025

**Tujuan dan rute.** My Workspace → My Referrals → `Refer a Candidate` → detail. HR Management → Referral Management → detail kandidat → status rekrutmen dan insentif. Employee hanya melihat referral sendiri.

**UI.** Banner referral dengan CTA. Tabel Employee: ID, kandidat, posisi, tanggal submit, status kandidat, status insentif, aksi Detail. Tabel HR menambah referrer dan kontak; search kandidat/posisi/ID, filter status, tanggal, pagination. Detail berisi data kandidat, CV download privat, status rekrutmen, panel insentif terpisah, dua timeline terpisah. Reviewer mendapat dialog `Update Recruitment Status` dan `Update Incentive`; Employee hanya membaca. CV picker menampilkan nama/ukuran dan aksi ganti sebelum submit.

**Data/validasi.** Nama kandidat, posisi/role, kontak, CV wajib; relationship opsional. CV PDF/DOC/DOCX ≤5 MiB; cek isi/MIME, ukuran, nama aman, dan otorisasi download. Tanggal dan ID dibuat server. Tampilkan disclosure privasi. Kebijakan duplikasi kandidat adalah **keputusan rilis**.

```mermaid
sequenceDiagram
  Employee->>API: Submit kandidat + CV
  API->>DB: Simpan referral Submitted + file + event + notifikasi HR
  HR Reviewer->>API: Ubah status kandidat
  API->>DB: Validasi transisi; simpan event + notifikasi owner
  HR Reviewer->>API: Setelah Hired, ubah eligibility/status insentif
  API->>DB: Cek kebijakan dan version; simpan event terpisah
  API-->>Employee: Dua status dan history dapat dibaca
```

**Status kandidat.** Submitted → Lolos Seleksi Berkas → Hiring in Progress → Hired; masing-masing tahap aktif dapat menuju Not Selected. Hired dan Not Selected final. Lompatan, mundur, dan reopen ditolak sampai ada kebijakan. **Insentif terpisah:** sebelum Hired hanya `Belum Diproses`; sesudah Hired reviewer dapat mencatat hasil kelayakan dan penyaluran menurut kebijakan resmi. Nominal, syarat, dan status akhir eligibility/payment adalah **keputusan rilis**; jangan sediakan aksi Paid sebelum kebijakan tersedia. Tidak ada posting payroll/pembayaran otomatis.

**Acceptance criteria.** Submit tanpa CV/format/ukuran salah ditolak; referral dan CV persisten; owner/reviewer saja dapat baca file/detail; HR saja dapat mengubah status; transisi ilegal ditolak; status dan catatan tiap perubahan historis serta memicu notifikasi; Hired adalah prasyarat keras insentif; insentif tidak mengubah status kandidat; employee hanya membaca status insentif.

## Definition of Done per modul

1. Migrasi up/down dan constraint database lolos pada database kosong dan data existing; tidak ada data sensitif di log atau URL publik.
2. API create/list/detail/action/download, permission, validasi, idempotency, transaksi, dan optimistic concurrency diuji untuk owner, employee lain, reviewer, dan akun tanpa grant.
3. FE desktop/mobile memakai komponen bersama; seluruh state loading, kosong, error, sukses, validasi field, dan keyboard/focus dialog bekerja.
4. E2E employee → reviewer → employee mencakup revisi, notifikasi, history, dan file setelah login ulang; jalur gagal upload dan transisi ilegal diuji.
5. Kontrak API/Postman dan dokumentasi operasi diperbarui; QA dan pemilik produk menyetujui acceptance criteria. Keputusan rilis di atas ditutup sebelum fitur yang bergantung padanya diaktifkan.
