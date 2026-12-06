# API Loan, Legal, Referral

Semua path berawalan `/v1`, membutuhkan access token, dan mengembalikan envelope `{status,message,data,error}`. Browser mengaksesnya melalui `/api/hris/` dengan sesi cookie dan pemeriksaan Origin untuk mutasi.

| Operasi | Path | Akses |
|---|---|---|
| Daftar | `GET /{loan\|legal\|referral}/requests` | pemilik: miliknya; reviewer berizin: antrean |
| Submit | `POST /{kind}/requests` multipart | `kind.create` |
| Detail | `GET /{kind}/requests/{id}` | owner atau `kind.read_queue` |
| Unduh | `GET /{kind}/requests/{id}/files/{fileId}` | owner atau `kind.read_queue` |
| Tambah file | `POST /{kind}/requests/{id}/files` multipart | owner Loan Need Revision/Legal Menunggu Info; reviewer Legal Dalam Pembuatan |
| Transisi | `POST /{kind}/requests/{id}/actions/{action}` | reviewer `kind.review`, kecuali owner `resubmit`/`respond` |
| Insentif | `POST /referral/requests/{id}/incentive` | `referral.review`, kandidat Hired |

Submit multipart: `details` berupa JSON dengan field sesuai PRD, `idempotencyKey` string, dan file part `files_ktp`, `files_salary`, `files_need` untuk Loan; `files_attachment` berulang untuk Legal; `files_cv` untuk Referral. Loan menyimpan versi persetujuan `loan-v1`. Status awal semua `Submitted`.

Transisi mengirim JSON `{ "version": 1, "note": "...", "details": {...} }`. `details` wajib dan tervalidasi ulang pada resubmit Loan. Version yang sudah berubah menghasilkan HTTP 409. Action Loan: `start-review`, `approve`, `reject`, `request-revision`, `resubmit`. Legal: `start-review`, `request-info`, `respond`, `start-production`, `done`. Referral: `screened`, `hiring`, `hired`, `not-selected`.

Upload tambahan memakai part `file`. Semua file disimpan sebagai `bytea` privat pada database development saat ini; endpoint download memeriksa otorisasi tiap permintaan. Deployment dengan volume dokumen besar sebaiknya memindahkan isi file ke private object storage dengan metadata tetap di DB.

Implementasi memakai `people_cases` untuk metadata bersama dan `details` JSONB yang divalidasi menurut `kind` di backend; ini berbeda dari usulan tabel detail bertipe pada ERD. Sebelum skala produksi, pindahkan field Loan/Legal/Referral yang sering difilter atau diberi constraint ke tabel bertipe agar integritas data tidak hanya bergantung pada validasi API.

Insentif menerima `{ "eligibility": "Pending|Eligible|Ineligible", "paymentStatus": "Not Paid|Paid", "version": 1, "note": "dasar keputusan" }`. Hired wajib; Paid mensyaratkan Eligible sudah tercatat sebelumnya. Endpoint hanya mencatat keputusan HR secara manual dan tidak mengeksekusi pembayaran. Kriteria eligible, nominal, dan kebijakan duplicate candidate masih memerlukan keputusan bisnis.

List mendukung `page` (20 baris), `q`, dan `status` melalui query parameter; pencarian dan pagination tetap dibatasi scope owner/reviewer di backend. Reviewer Legal diurutkan High → Medium → Low lalu paling lama; reviewer Loan/Referral paling lama.

**Batas implementasi yang harus ditutup sebelum rilis:** format/ukuran Loan saat ini mengikuti prototipe V44 (PDF/JPG/PNG 8 MiB, tiga slot opsional); estimasi SLA Legal menghitung tiga hari Senin–Sabtu dari informasi lengkap, belum memasukkan hari libur dan jam cutoff; kebijakan eligibility/payment Referral belum dikodekan sebagai kalkulasi otomatis.
