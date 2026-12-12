# Rencana penyelarasan People Space: V44 dan Attendance

Status: rancangan, 7 Desember 2026. Sumber utama: `WM_Center_People_Space_CMS_V44_Referral_CV_Upload.html`; pembanding implementasi: `hris-wm-be`, `hris-wm-fe`, spesifikasi 01–07. Untuk attendance, referensi UI tambahan adalah `WM_Center_People_Space_CMS_MVP.html` karena V44 **tidak memuat alur attendance operasional**. Jangan menganggap kedua prototype memiliki urutan versi produk yang pasti; putuskan desain attendance yang berlaku sebelum pembangunan.

**Progres implementasi, 8 Desember 2026:** Migrasi `202612070002_attendance` dan `202612080001`–`202612080003`, API, serta halaman `/attendance` kini mencakup lokasi dan QR tetap per cabang, shift harian Draft/Published, impor CSV atomik, clock IN/OUT berbasis GPS, riwayat pribadi, koreksi dan review HR dengan histori event, notifikasi koreksi/publikasi, audit aksi tersebut, rekap bulanan, dan ekspor CSV. Clock In Streak WeGrow dikreditkan otomatis setelah enam hari kerja terjadwal dengan Clock In valid; hari OFF tidak memutus streak, dan blok yang sudah mendapat kredit tidak dihitung ulang. Rate awal mengikuti prototype: 10 Seeds per enam hari. Laporan menghitung Complete/Absent/Missing In/Missing Out/Off/Pending dari shift yang dipublikasi; status telat/pulang awal menunggu kebijakan. Transfer cabang efektif dan jadwal lintas tengah malam belum diterapkan. Seluruh file migrasi up berhasil diproses PostgreSQL 16 sementara dalam mode single-user, lalu data sementaranya dihapus. Migrasi belum diterapkan ke database proyek karena koneksi TCP ditolak sandbox; tes Go dan pemeriksaan TypeScript lulus.

## Peta gap

| Area | Kondisi saat ini | Perubahan yang direncanakan |
|---|---|---|
| Auth, RBAC, branch, user, audit, notification | Sudah ada backend/frontend dan migrasi | Pakai fondasi yang ada; tambah permission attendance dan audit event yang relevan. |
| Manpower, GA, IDP, WeGrow | Sudah ada implementasi modul dan spesifikasi | Audit field, status, dan UX terhadap V44; perbaiki perbedaan terukur tanpa redesign menyeluruh. |
| Loan dan Legal | Sudah ada route dan typed people-case implementation; kontrak 07 mencatat penggunaan JSONB | Rekonsiliasi ERD lama yang masih mengusulkan tabel detail bertipe dengan skema nyata. Validasi constraint, file, dan status yang belum sejalan. |
| Referral dan CV | V44 memperlihatkan CV wajib PDF/DOC/DOCX maks. 5 MiB, preview, simpan demo di IndexedDB, unduh, serta status kandidat dan insentif terpisah. FE/BE referral sudah tersedia | Bandingkan perilaku nyata: validasi server, akses file privat, transisi kandidat, insentif manual, larangan self-review, dan histori. Jangan menyalin IndexedDB/localStorage sebagai arsitektur produksi. |
| Attendance | Tidak ada route, tabel, atau halaman attendance produksi pada FE/BE. MVP HTML memuat QR branch, geofence, clock in/out mobile, request koreksi, shift bulanan, laporan | Modul baru dengan desain domain terpisah dari generic request. Butuh keputusan bisnis dan threat model sebelum migrasi. |

## Urutan kerja

1. **Baseline dan keputusan produk.** Bekukan tabel perbandingan layar/field/transisi V44 vs FE dan kontrak API; tentukan apakah alur attendance dari MVP menjadi target resmi. Catat keputusan yang masih terbuka di bawah.
2. **Rekonsiliasi spesifikasi 01–07.** Perbarui ERD agar mencerminkan tabel yang benar-benar dipakai (terutama `people_cases`), data dictionary, matriks izin, diagram status, dan kontrak API. Sediakan migration plan yang menambah tabel tanpa mengubah data lama secara diam-diam.
3. **Referral delta.** Selesaikan gap CV, akses privat, histori status dan insentif, serta uji employee → HR → employee. Pisahkan implementasi dari kebijakan insentif yang belum disahkan.
4. **Attendance foundation.** Tambah master lokasi/geofence dan QR, aturan shift, assignment dan publikasi jadwal, permission, audit. Seed hanya nilai yang disetujui.
5. **Attendance clocking.** Bangun alur mobile scan → bukti lokasi → validasi server → clock event → proyeksi harian. Server menentukan waktu; retry harus idempotent. Sediakan kondisi GPS/kamera ditolak dan QR kedaluwarsa.
6. **Koreksi, rekap, integrasi.** Request attendance dan review HR, ekspor laporan, lalu integrasi WeGrow hanya setelah aturan streak otomatis disetujui. Tidak langsung menghubungkan payroll.

## ERD target attendance (proposal)

```mermaid
erDiagram
  USERS ||--o{ EMPLOYEE_BRANCH_ASSIGNMENTS : assigned
  BRANCHES ||--o{ EMPLOYEE_BRANCH_ASSIGNMENTS : destination
  BRANCHES ||--o{ ATTENDANCE_LOCATIONS : has
  ATTENDANCE_LOCATIONS ||--o{ QR_CREDENTIALS : issues
  USERS ||--o{ SHIFT_ASSIGNMENTS : scheduled
  SHIFT_TEMPLATES ||--o{ SHIFT_ASSIGNMENTS : uses
  SHIFT_PERIODS ||--o{ SHIFT_ASSIGNMENTS : contains
  USERS ||--o{ ATTENDANCE_EVENTS : clocks
  ATTENDANCE_LOCATIONS ||--o{ ATTENDANCE_EVENTS : verified_at
  SHIFT_ASSIGNMENTS ||--o{ ATTENDANCE_DAYS : expected_by
  USERS ||--o{ ATTENDANCE_DAYS : has
  ATTENDANCE_DAYS ||--o{ ATTENDANCE_EVENTS : sourced_from
  USERS ||--o{ ATTENDANCE_CORRECTION_REQUESTS : requests
  ATTENDANCE_CORRECTION_REQUESTS ||--o{ ATTENDANCE_CORRECTION_EVENTS : changes
  ATTENDANCE_DAYS ||--o{ ATTENDANCE_CORRECTION_REQUESTS : adjusts
```

- `attendance_locations`: branch, nama, latitude/longitude, radius meter, aktif, versi konfigurasi. Riwayat konfigurasi diperlukan agar validasi lama dapat diaudit.
- `qr_credentials`: lokasi, token identifier/secret hash, valid_from/to, revoked_at. Prototype menyebut QR tetap per branch; produksi perlu model token dan mitigasi foto/replay yang diputuskan eksplisit.
- `shift_templates`: kode, jam mulai/selesai, zona waktu, lintas tengah malam, toleransi, hari efektif. `shift_periods`: bulan, status Draft/Published, published_by/at, version. `shift_assignments`: employee, tanggal, template atau OFF, branch efektif, sumber manual/import, version; unique employee+tanggal+versi publikasi yang relevan.
- `attendance_events`: employee, jenis IN/OUT, waktu server UTC, waktu lokal, lokasi, hasil geofence, akurasi GPS, QR credential, device/request id, sumber, created_at; append-only. Simpan koordinat hanya sesuai kebijakan privasi/retensi.
- `attendance_days`: proyeksi per employee + tanggal kerja berdasarkan shift, status, in/out efektif, keterlambatan/early leave, source/version. Ini hasil kalkulasi yang bisa dibangun ulang dari event, shift, dan koreksi.
- `attendance_correction_requests`: employee, hari, jenis Missing IN/OUT atau koreksi waktu, waktu yang diajukan, alasan, status, version; `attendance_correction_events` append-only menyimpan reviewer, keputusan, alasan, timestamp. Approval menghasilkan effective attendance yang dapat ditelusuri, tanpa menimpa raw clock event.
- `employee_branch_assignments` menyimpan effective date perpindahan cabang; jangan mengandalkan `users.branch_id` terkini untuk validasi/laporan hari lampau.

## Flow dan aturan inti attendance

```mermaid
flowchart TD
  A[HR siapkan lokasi, QR, shift] --> B[Publish jadwal bulanan]
  B --> C[Employee buka attendance di mobile]
  C --> D[Scan QR dan ambil GPS]
  D --> E{Validasi server: user, shift, QR, lokasi, urutan, waktu}
  E -- gagal --> F[Tampilkan sebab dan opsi Request Attendance]
  E -- lolos --> G[Simpan raw IN/OUT idempotent]
  G --> H[Hitung ulang attendance day dan riwayat]
  F --> I[Employee ajukan koreksi + alasan]
  I --> J[HR review; cegah self-approval]
  J -- approve --> K[Simpan event keputusan dan hitung ulang hari]
  J -- reject --> L[Simpan alasan dan notifikasi]
  H --> M[Laporan bulanan]
  K --> M
```

Status shift period: Draft → Published; perubahan jadwal yang sudah published harus membuat versi dan notifikasi, bukan mengganti histori. Status koreksi: Pending → Approved/Rejected; pembatalan, revisi, dan reopen masih perlu kebijakan. Status harian adalah hasil perhitungan (Scheduled, Off, Complete, Missing In/Out, Absent, Late, Early Leave, Unscheduled), bukan satu state machine request. Shift lintas tengah malam harus memakai `work_date` agar OUT esok hari tetap masuk hari kerja yang tepat.

## Kontrak API awal (proposal)

Semua path di bawah `/v1`, lewat proxy sesi FE yang ada. List/detail di-scope server-side; aksi memakai idempotency key dan optimistic version.

| Operasi | Endpoint | Izin |
|---|---|---|
| Lokasi dan QR | `GET/POST/PATCH /attendance/locations`; `POST /attendance/locations/{id}/qr-credentials` | HR konfigurasi, audit |
| Shift | `GET/POST /attendance/shift-periods`; `PUT /attendance/shift-periods/{id}/assignments`; `POST .../{id}/publish` | HR shift manage/import |
| Jadwal sendiri | `GET /attendance/my-shifts?month=` | employee sendiri |
| Clock | `POST /attendance/clock-events` | employee aktif, mobile, validasi server |
| Riwayat | `GET /attendance/my-days?month=`; `GET /attendance/days?month=&branch=` | owner / HR berizin |
| Koreksi | `POST/GET /attendance/corrections`; `GET /attendance/corrections/{id}`; `POST .../{id}/decisions` | owner / HR reviewer |
| Laporan | `GET /attendance/reports/monthly?month=&branch=`; `GET .../export` | HR report |

## Keputusan yang harus disahkan sebelum implementasi attendance

1. Apakah MVP HTML menjadi referensi attendance resmi, dan fitur mana yang masuk rilis pertama: QR+GPS, shift, koreksi, laporan?
2. Aturan QR: tetap per cabang seperti prototype atau token berumur pendek; batas geofence, akurasi GPS minimum, cabang lain, lokasi palsu, kamera tanpa izin, dan fallback.
3. Aturan jam: timezone WIB atau per cabang, batas clock in/out, toleransi telat/pulang awal, shift lintas hari, hari libur, jadwal belum dipublish, dan double clock.
4. Koreksi: jenis bukti/alasan, rentang tanggal yang boleh diajukan, reviewer, SLA, self-approval, cancel/reopen, serta dampak pada laporan.
5. Perubahan jadwal/transfer cabang yang retroaktif, impor CSV, audit dan notifikasi, retensi koordinat, serta akses ekspor.
6. **Diputuskan 8 Desember 2026:** Clock In Streak otomatis berasal dari attendance; enam hari kerja terjadwal berturut-turut dengan Clock In valid, hari OFF tidak memutus streak. Koreksi Clock In yang disetujui dapat memicu kredit. Hari tanpa shift terpublikasi memutus streak; cuti belum memiliki entitas tersendiri.

## Verifikasi per fase

- Migrasi up/down pada DB kosong dan berisi data, constraint unique dan FK, serta rollback.
- API RBAC untuk owner, employee lain, HR reviewer, Superadmin; file/CV dan lokasi tidak bocor melalui URL langsung.
- Clock in/out lintas hari, GPS di luar radius, QR invalid/replay, retry jaringan, perangkat ganda, shift berubah setelah publish, dan concurrent decision.
- E2E mobile employee → HR correction → employee → report; desktop HR shift/import/report; ekspor harus sama dengan tampilan pada filter yang sama.
- Review privacy dan operasi: log tidak memuat koordinat/token mentah; event, audit, dan notifikasi konsisten setelah transaksi gagal.

## Kontrak yang sudah diimplementasikan

Semua endpoint berada di `/v1` dan lewat `/api/hris/` pada frontend.

| Operasi | Endpoint | Permission |
|---|---|---|
| Jadwal, event dan koreksi sendiri | `GET /attendance/me?month=YYYY-MM` | `attendance.read_own` |
| Daftar karyawan untuk shift | `GET /attendance/employees` | `attendance.manage` |
| Shift HR | `GET /attendance/shifts?month=YYYY-MM`; `PUT /attendance/shifts` | `attendance.review` / `attendance.manage` |
| Import shift | `POST /attendance/shifts/import` dengan `{branchId,month,entries[]}` | `attendance.manage` |
| Periode | `GET /attendance/periods?month=YYYY-MM`; `POST /attendance/periods/{id}/publish` dengan `{version}` | `attendance.review` / `attendance.manage` |
| Lokasi dan QR | `GET /attendance/locations`; `PUT /attendance/locations/{branch}`; `GET /attendance/locations/{branch}/qr` | `attendance.review` / `attendance.manage` |
| Clock | `POST /attendance/clock` dengan `{type,qrValue,latitude,longitude,accuracyM,requestKey}` | `attendance.clock` |
| Koreksi | `GET/POST /attendance/corrections`; `POST /attendance/corrections/{id}/decision`; `GET /attendance/corrections/{id}/events` | `attendance.review` / `attendance.correct` / owner |
| Rekap | `GET /attendance/report?month=YYYY-MM&branch=` | `attendance.review` |

CSV import berheader `employeeId,workDate,start,end,off`, maksimal 500 baris per file, satu cabang dan satu bulan. Baris duplikat atau bertabrakan dengan shift lama membatalkan seluruh import. Publikasi mengunci periode dan memberi notifikasi kepada karyawan yang memiliki shift. Saat ini syarat publikasi hanya minimal satu shift; kelengkapan seluruh karyawan/hari masih memerlukan aturan bisnis.

Clock In Streak memakai aktivitas `wg-clock-in-streak` dan rule version pertama 10 Seeds. Migrasi mencoba mengisi aktivitas ketika Superadmin sudah ada; `bootstrap` mengisinya setelah migrasi untuk instalasi baru, dan `seed-dev` mengisinya untuk database pengembangan. Kredit Approved, event, ledger Seeds, provenance streak, dan notifikasi ditulis pada transaksi clock/koreksi yang sama. Tidak ada klaim manual untuk aktivitas Automatic.
