# My Requests & Approvals Contract

Dokumen ini menjadi kontrak lintas modul untuk fitur `My Requests & Approvals`. Fitur final diimplementasikan setelah seluruh modul Employee Services yang menghasilkan request selesai dan status workflow-nya disetujui.

Status: Contract baseline  
Scope: HR002 dan seluruh Employee Services  
Last updated: 2026-12-03

## Tujuan

Employee memiliki satu halaman untuk melihat seluruh request miliknya yang berasal dari Employee Services. Data harus berasal dari backend dan mencerminkan status terbaru dari modul asal.

## Modul yang termasuk

Request yang termasuk dalam daftar gabungan:

- Manpower Request.
- Employee Loan.
- General Affairs Request.
  - Goods Request.
  - Damage Report.
- Individual Development Plan.
- Legal Request.

Referral dan WeGrow tidak otomatis masuk ke daftar ini karena memiliki area khusus:

- My Referrals.
- WeGrow / My Activities.

## Contract item

Setiap request yang dikembalikan oleh endpoint unified list memiliki minimal field berikut:

```json
{
  "id": "opaque-request-id",
  "requestNumber": "MPR-20261203-0001",
  "serviceType": "manpower",
  "serviceLabel": "Manpower Request",
  "ownerId": "user-id",
  "submittedAt": "2026-12-03T08:00:00Z",
  "currentStatus": "Under Review",
  "detailRoute": "/manpower/requests/opaque-request-id"
}
```

Field rules:

- `id` adalah identifier backend dan tidak boleh dapat ditebak sebagai security boundary.
- `requestNumber` adalah nomor yang terlihat oleh user dan unik lintas request.
- `serviceType` memakai key stabil, bukan label terjemahan.
- `serviceLabel` adalah label tampilan.
- `ownerId` selalu ditentukan backend.
- `submittedAt` berasal dari server dan menggunakan RFC3339 UTC.
- `currentStatus` berasal dari status terbaru modul asal.
- `detailRoute` ditentukan backend atau registry route yang tervalidasi, bukan URL bebas dari client.

## Endpoint baseline

```text
GET /v1/my-requests
```

Query yang direncanakan:

```text
page
pageSize
q
serviceType
status
from
to
```

Response collection baseline:

```json
{
  "data": {
    "items": [],
    "meta": {
      "page": 1,
      "pageSize": 25,
      "totalItems": 0,
      "totalPages": 0
    }
  },
  "error": null
}
```

## Visibility and security

- Employee hanya dapat melihat request dengan `ownerId` yang sama dengan user login.
- Owner ID dari query atau body tidak dipercaya untuk menentukan scope.
- Request milik karyawan lain ditolak atau disamarkan sesuai kebijakan private-resource yang disetujui.
- Detail route tetap melakukan authorization ulang pada modul asal.
- Direct API request dengan ID milik user lain tidak boleh membocorkan data.
- Reviewer queue bukan bagian dari daftar employee-owned `My Requests & Approvals` kecuali requirement baru menyatakannya.

## Status behavior

Baseline:

- Request yang sudah disubmit tampil di daftar.
- Draft belum tampil di daftar utama dan tetap dilanjutkan dari modul asal.
- Request Rejected tetap tampil sebagai histori.
- Request Need Revision tetap tampil dengan status terbaru.
- Status harus berubah setelah refresh/re-login jika modul asal mengubahnya.
- Status label yang tampil boleh dilokalkan, tetapi status code backend harus stabil.

Open decisions:

1. Apakah Draft perlu filter atau tab khusus di daftar utama?
2. Apakah Cancelled atau Archived akan menjadi status lintas modul?
3. Apakah filter status bersifat union lintas semua modul atau hanya status umum yang sudah dinormalisasi?
4. Apakah request yang sudah Closed tetap berada di daftar tanpa batas waktu?
5. Apakah user boleh export daftar request miliknya?

## Cross-module registration

Setiap module Employee Services wajib menyediakan mapping berikut sebelum diterima:

| Field | Requirement |
|---|---|
| Service key | Stabil dan unik, misalnya `manpower` |
| Service label | Label tampilan resmi |
| Request ID | ID opaque dari backend |
| Request number | Nomor human-readable unik |
| Owner ID | User pemilik request |
| Submitted timestamp | Timestamp server |
| Current status | Status terbaru modul |
| Detail route | Route detail yang tervalidasi |
| Visibility rule | Owner/reviewer scope modul |

Modul tidak boleh diterima jika hanya memiliki data UI/localStorage tanpa record backend yang dapat diproyeksikan ke kontrak ini.

## Implementation timing

### During each module

- Simpan owner, request ID, request number, submitted time, current status, dan immutable history.
- Pastikan detail endpoint mengizinkan owner membaca request miliknya.
- Catat status code dan label secara terpisah jika lokalisasi diperlukan.
- Tambahkan contract fixture untuk unified list.

### Final integration

Setelah Manpower, Employee Loan, General Affairs, IDP, dan Legal selesai:

1. Buat unified read model atau query union yang tervalidasi.
2. Implement `GET /v1/my-requests`.
3. Implement filter, search, pagination, dan empty/error state.
4. Implement deep link ke detail modul asal.
5. Jalankan owner isolation dan cross-module status tests.
6. Verifikasi refresh, relogin, dan status update dari masing-masing modul.

## Acceptance checklist

- [ ] Employee dapat membuka My Requests & Approvals.
- [ ] Semua request Employee Services milik user tampil.
- [ ] Referral dan WeGrow tidak tercampur tanpa keputusan baru.
- [ ] Setiap item menampilkan nomor, jenis layanan, tanggal, dan status.
- [ ] Klik item membuka detail modul asal.
- [ ] Status yang ditampilkan adalah status terbaru dari backend.
- [ ] Employee A tidak dapat melihat request Employee B melalui UI.
- [ ] Employee A tidak dapat membaca request Employee B melalui direct API.
- [ ] Draft behavior sudah disepakati dan konsisten.
- [ ] Pagination dan filter tidak mengubah owner scope.
- [ ] Data tetap konsisten setelah refresh dan login ulang.
