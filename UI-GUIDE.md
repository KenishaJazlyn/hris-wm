# Panduan UI Modul HRIS

Halaman detail IDP (`/services/idp/[id]`) menjadi acuan visual untuk request. Gunakan komponen di `hris-wm-fe/components/request-detail.tsx` agar perubahan gaya berlaku ke semua modul.

## Halaman detail

- Banner: eyebrow menunjukkan nama layanan; judul utama adalah nomor request; deskripsi memuat subjek yang relevan dan ringkasan status. Contoh subjek: training IDP, posisi Manpower, tujuan pinjaman Loan, barang atau jenis kerusakan GA, perihal Legal, nama kandidat Referral.
- Isi: satu panel utama dengan section berjudul, garis pemisah, dan pasangan label–nilai dua kolom. Pakai `DetailFields`; urutkan informasi pemohon, isi request, biaya bila ada, status, aksi, lampiran bila ada, dan riwayat.
- Status: pakai `RequestStatusBadge`, termasuk di tabel. Proses rekrutmen tetap memakai stepper Manpower untuk menampilkan tahap yang berurutan. Modul lain yang memiliki tahapan serupa dapat memakai pola ini.
- Aksi: tombol utama memakai `btn primary`; aksi lain memakai `btn`; aksi berisiko memakai `btn danger` jika tersedia. Kelompokkan dalam section **Review Request** atau **Aksi Posisi**, dan minta konfirmasi dengan dialog yang memuat nomor request, subjek, serta dampak perubahan.
- Lampiran: pakai `RequestAttachments`; tampilkan nama file atau pratinjau foto yang dapat dibuka. Jika kosong, tampilkan pesan singkat.
- Riwayat: pakai `RequestHistory` dan judul **Riwayat**. Setiap entri menampilkan perubahan status, aktor, waktu format `id-ID`, dan catatan bila ada.

## Tabel daftar request

- Gunakan istilah Indonesia: **Nomor**, **Pemohon**, subjek khusus modul, **Status**, **Tanggal**, **Aksi**. Kolom Aksi hanya perlu muncul bila ada tombol aksi baris.
- Nomor request adalah tautan ke detail. Seluruh baris harus dapat diklik dengan mouse, Enter, dan Space (`tabIndex=0`), serta memiliki tombol **Detail** pada kolom **Aksi**.
- Status selalu memakai `RequestStatusBadge` berbentuk pill: netral untuk Draft, biru untuk menunggu/diproses, kuning untuk revisi/tertahan, hijau untuk disetujui/selesai, merah untuk ditolak/ditutup. Teks status tetap sesuai nilai modul. Berlaku juga untuk submission WeGrow. Format uang `Rp` dan pemisah ribuan titik; tanggal memakai locale `id-ID`.
- Pencarian memperbarui hasil saat mengetik; untuk request ke API gunakan jeda singkat (sekitar 200–300 ms). Filter pilihan berlaku langsung setelah dipilih. Tombol **Reset** menghapus pencarian dan filter. Jika hanya ada satu jenis filter, letakkan dropdown di samping pencarian dan Reset. Jika ada lebih dari satu jenis filter, gunakan tombol Filter yang membuka sidebar seperti Manpower.
- Tampilkan loading, keadaan kosong, dan error yang jelas. Hasil kosong karena filter harus dibedakan dari belum ada data.

- Semua tabel daftar memakai pagination, termasuk WeGrow, GA, daftar admin, dan draft. Tampilkan **Sebelumnya**, **Halaman n dari m**, **Berikutnya**; nonaktifkan tombol pada batas halaman. Gunakan 10 baris per halaman untuk daftar yang dipaginasi di sisi klien. Saat pencarian, filter, atau tab berubah, kembali ke halaman pertama.
- Bila detail ditampilkan lewat dialog (misalnya WeGrow atau Audit Trail), klik baris dan tombol **Detail** membuka dialog yang sama. Tombol aksi lain dalam baris tidak boleh ikut memicu navigasi/detail.
