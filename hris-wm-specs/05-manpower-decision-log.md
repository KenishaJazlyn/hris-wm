# Manpower Request Decision Log

Dokumen ini memisahkan requirement yang sudah tertulis di HR012–HR016 dari keputusan produk yang belum ditentukan. Keputusan yang belum ada di requirement tidak boleh diasumsikan sebagai perilaku produksi; catat dan konfirmasi pada update mingguan.

Status: Draft untuk konfirmasi user  
Scope: HR012–HR016  
Last updated: 2026-12-02

## Confirmed by requirement

### Submission and form

- Entry point adalah Employee Services → Manpower Request → Status Rekrutmen → `+ Man Power Request`.
- Halaman Status Rekrutmen menampilkan Total Request, Open, Hold, dan Closed.
- Filter tersedia untuk Tahun, Bulan, Urgensi, Tahap Rekrutmen, dan Status.
- Tersedia search dan Reset.
- Tidak ada tombol global `+ Man Power Request` pada header CMS.
- Form terdiri dari tiga step: Kebutuhan Posisi, Kualifikasi Kandidat, dan Review & Submit.
- Field Step 1:
  - Hiring Manager
  - Divisi
  - Email
  - Posisi yang Dibutuhkan
  - Cabang
  - Headcount
  - Tipe Pekerjaan
  - Urgensi
  - Alasan Kebutuhan
- Headcount adalah bilangan bulat positif.
- Email divalidasi sebagai email.
- Cabang berasal dari master branch.
- Tipe pekerjaan: Full-time, Part-time, Freelance, Intern.
- Urgensi: P0, P1, P2.
- Alasan: Additional, Replacement.
- Field Step 2:
  - Kualifikasi Wajib, required.
  - Kualifikasi Tambahan, optional.
  - Responsibility, optional.
- Back/Next tidak boleh menghilangkan data.
- Review menampilkan semua field dan mengizinkan edit bagian tertentu.
- Draft dapat disimpan dan dilanjutkan.
- Submit membutuhkan konfirmasi.
- Submit menghasilkan request ID unik dan approval status awal `Submitted`.
- Request masuk ke Status Rekrutmen.
- Double-submit tidak boleh membuat request duplikat.

### Approval and revision

- HR berwenang dapat melihat request yang membutuhkan review.
- Employee hanya dapat melihat data sesuai kepemilikan/aksesnya.
- Action hanya terlihat jika user memiliki permission.
- Review dilakukan di detail request.
- Approval actions: Start Review, Approve, Reject, Request Revision.
- Reject dan Request Revision wajib memiliki catatan.
- Keputusan membutuhkan konfirmasi.
- Request Revision mengubah approval status menjadi `Need Revision`.
- Pemohon menerima notifikasi dan catatan revisi.
- Resubmit menggunakan request ID yang sama.
- History revisi dan keputusan tidak boleh hilang.
- Approve mengubah approval status menjadi `Approved`.
- Reject mengubah approval status menjadi `Rejected`.
- Hanya transisi status yang sah yang boleh diproses.
- Approval status terpisah dari recruitment status/stage.
- Approve tidak otomatis membuat posisi menjadi Hired.
- Decision history menyimpan actor, timestamp, status sebelum/sesudah, dan catatan.

### Recruitment progress

- Stage berurutan:
  1. Sourcing
  2. HR Interview
  3. User Interview
  4. Offering
  5. Hired
- Stage ditampilkan sebagai progress tracker.
- HR hanya dapat maju satu stage berikutnya.
- Tidak boleh memilih stage secara bebas.
- Tidak boleh mundur atau melewati stage.
- Next Stage membutuhkan konfirmasi.
- Next Stage tidak boleh dilakukan ketika status `Hold` atau `Closed`.
- Restriction wajib ditegakkan di backend.
- Setiap perpindahan stage menghasilkan history actor, timestamp, from stage, dan to stage.
- Employee dapat melihat progress tetapi tidak dapat mengubahnya.

### Hold, continue, and close

- Posisi `Open` menyediakan Hold Position.
- Hold membutuhkan konfirmasi.
- Hold mempertahankan recruitment stage terakhir.
- Saat Hold, Next Stage tidak dapat digunakan.
- Posisi `Hold` menyediakan Continue Position.
- Continue membutuhkan konfirmasi.
- Continue mengembalikan status ke `Open` pada stage terakhir.
- Posisi `Closed` tidak dapat di-Hold atau di-Continue.
- Hold dan Continue disimpan sebagai history event terpisah.
- Approval status tidak berubah karena Hold.
- Close membutuhkan konfirmasi dan alasan wajib.
- Closed mengunci recruitment stage.
- Closed menonaktifkan Next Stage, Hold, dan Continue.
- Alasan Closed ditampilkan pada detail.
- Backend menolak perubahan setelah Closed dan menolak penutupan ganda.
- Closed tidak otomatis mengubah approval status.

## Open decisions to confirm

| ID | Area | Question for user | Safe implementation default | Status |
|---|---|---|---|---|
| MP-001 | Submitter | Apakah semua Employee dapat submit, atau hanya user yang ditandai sebagai Hiring Manager/berpermission tertentu? | Gunakan permission `manpower.create`; owner selalu user login. | Open |
| MP-002 | Hiring Manager | Apakah Hiring Manager dipilih dari direktori user atau otomatis dari akun login? | Pilih dari pencarian user aktif; request owner tetap akun submitter yang login. | Confirmed: user search |
| MP-003 | Division | Apakah Divisi memakai master data seperti Branch? Siapa yang mengelola? | Gunakan master Division dengan status Active/Inactive. | Open |
| MP-004 | Position | Apakah Posisi memakai master data atau input bebas? | Input text terlebih dahulu; jangan buat position master sebelum dikonfirmasi. | Open |
| MP-005 | Branch | Apakah branch wajib dipilih dan apakah hanya branch aktif yang boleh dipakai? | Required dan hanya branch Active. | Open |
| MP-006 | Draft | Apakah draft memiliki request ID/nomor sendiri, atau baru dibuat saat submit? | Buat opaque draft ID; request number resmi saat submit. | Open |
| MP-007 | Draft | Apakah draft bisa dihapus atau hanya dilanjutkan? | Tidak ada hard delete; sediakan discard hanya setelah aturan disetujui. | Open |
| MP-008 | Approval | Apakah Start Review wajib sebelum Approve/Reject/Request Revision? | Wajib: Submitted → Under Review → decision. | Open |
| MP-009 | Approval | Siapa tepatnya yang memiliki permission HR Review? Semua HR Staff atau akun tertentu? | Permission-based `manpower.review`; grant eksplisit. | Open |
| MP-010 | Approval | Apakah Reject bersifat final dan tidak dapat dibuka kembali? | Reject final; request baru diperlukan untuk pengajuan ulang. | Open |
| MP-011 | Revision | Field mana saja yang boleh diedit saat Need Revision? | Semua field submission boleh diedit oleh owner sebelum resubmit. | Open |
| MP-012 | Revision | Apakah catatan revisi wajib saat pemohon resubmit? | Wajibkan catatan opsional kecuali user menetapkan lain. | Open |
| MP-013 | Recruitment | Apakah recruitment stage dapat dimulai sebelum approval `Approved`? | Stage actions hanya tersedia setelah Approved. | Open |
| MP-014 | Recruitment | Siapa yang melakukan User Interview dan apakah perlu dicatat? | Simpan hanya stage transition; detail interviewer ditunda. | Open |
| MP-015 | Recruitment | Apakah Hired membutuhkan tanggal/status kandidat tambahan? | Hired hanya stage; data kandidat bukan bagian HR012–HR016. | Open |
| MP-016 | Hold | Apakah Hold hanya boleh untuk approval Approved atau boleh sejak Submitted/Under Review? | Hanya setelah Approved dan status Open. | Open |
| MP-017 | Close | Apakah Close boleh dari semua stage aktif termasuk Sourcing dan Hired? | Boleh dari Open pada stage apa pun; wajib reason. | Open |
| MP-018 | Notifications | Notifikasi dikirim in-app saja atau juga email? | In-app notification; email ditunda. | Open |
| MP-019 | Queue | Apakah queue diurutkan P0 → P1 → P2 atau FIFO? | P0, P1, P2 lalu oldest submitted first. | Open |
| MP-020 | Request number | Format request ID/nomor yang terlihat user seperti apa? | Opaque internal ID + human-readable number format pending. | Open |
| MP-021 | Dashboard | Definisi `Open` pada indikator dashboard mengikuti status posisi atau approval status? | Hitung berdasarkan recruitment status. | Open |
| MP-022 | History | Apakah semua event termasuk save draft dicatat di history atau hanya submit/action? | Catat submit, review action, stage, hold, continue, close; save draft tidak perlu event bisnis. | Open |
| MP-023 | Concurrency | Bagaimana menangani dua HR reviewer melakukan action bersamaan? | Gunakan optimistic version/expectedVersion dan balas conflict. | Open |

## Recommended implementation boundary

### Slice A — Employee submission

- Status Rekrutmen untuk request milik user.
- Dashboard counts, filter, search, reset.
- Three-step form, draft, review, submit.
- Request detail dan history dasar.
- Idempotent submit.

### Slice B — HR approval

- HR review queue.
- Detail request dengan permission check.
- Start Review, Approve, Reject, Request Revision.
- Notification dan decision history.
- Same-ID resubmit setelah Need Revision.

### Slice C — Recruitment progress

- Progress tracker.
- Next Stage sequential.
- Hold/Continue.
- Close dengan reason.
- Backend transition guards, version check, dan dashboard count refresh.

Setiap slice berhenti di review gate API/Postman dan browser E2E sebelum slice berikutnya dimulai.

## Weekly confirmation checklist

## Implementation decisions used

- Step 2 and Step 3 are implemented as an in-modal wizard with preserved client state.
- Draft receives an opaque request ID but is excluded from the submitted Status Rekrutmen list.
- Submit confirmation uses an in-app confirmation dialog before the backend submit command.
- Resubmit after `Need Revision` keeps the same request ID and returns to `Submitted`.
- Next Stage, Hold, Continue, and Close use an in-app confirmation dialog.
- Close is available from `Open` or `Hold`; Close requires a non-empty reason and locks recruitment actions.
- Close reason is entered by the user, never hardcoded by the UI.
- Double-click prevention is implemented at the UI boundary with a busy lock; backend idempotency remains a follow-up hardening item.
- Notifications and backend notification persistence remain pending because the notification contract is not yet implemented.

- [ ] Konfirmasi MP-001 sampai MP-006 sebelum schema/API submission.
- [ ] Konfirmasi MP-008 sampai MP-012 sebelum approval UI/API.
- [ ] Konfirmasi MP-013 sampai MP-017 sebelum recruitment progress.
- [ ] Konfirmasi MP-018 sampai MP-023 sebelum release acceptance.
- [ ] Update status Open menjadi Confirmed atau Rejected setelah ada jawaban user.
