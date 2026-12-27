# PMS Mesvara

Go, Svelte, dan PostgreSQL. Isinya sekarang: login Super Admin (`r00t`), tombol Keluar, dan dashboard dengan tiga menu. "Management Property" berisi daftar property yang tanggal mulai operasionalnya sudah diisi dan halaman konfigurasi tiap property. Yang sudah ada: tab "Profile" (pemilik dan pengelola, data property, rekening pemilik, modal pemilik, listing OTA dengan tujuan cairnya, dan dompet manajemen dan OTA), "Ruangan dan Fasilitas" (ruangan dengan fotonya, dan daftar fasilitas dengan lokasinya), "Pengaturan Harga Sewa" (cara sewa, base price, komisi dan harga per listing OTA, dan riwayatnya), "Tim Pengelola", "Kegiatan dan Maintenance", "Booking" (ringkasan dengan chart, kalender 2 mingguan, kalender tiga bulan, booking tamu dengan asal dari listing OTA, harga dan komisi per booking, dan blokir tanggal), "Intisari" (chart pembagian pendapatan ke OTA, OPEX, pemilik, dan manajemen, tren, malam terisi, kurva balik modal pemilik, dan pembayaran bagi hasil), "Pencatatan Arus Kas" (saldo dompet manajemen dan OTA, tagihan ke pemilik, biaya per transaksi, investasi dan setoran dari pemilik, pencairan OTA, pengeluaran, bagi hasil, titipan, dan ringkasan OPEX per bulan), dan "Kelengkapan Data". "Karyawan" berisi satu daftar orang Mesvara (posisi, status kerja, tanggal masuk dan keluar), property yang timnya belum lengkap, dan halaman tiap orang dengan riwayat penugasannya. Owner Mesvara ada di daftar yang sama supaya bisa ditugaskan, tapi tidak dihitung sebagai karyawan. Sub menu "Rekrutmen" berisi alur calon karyawan dalam 6 tahap (Lamaran Masuk, Interview, Penawaran, Dokumen dan Kontrak, Onboarding, Aktif), dan di tahap 6 calon otomatis masuk daftar karyawan. Sub menu "Setting Posisi Karyawan" berisi daftar posisi yang bisa dipilih. "Manajemen Pengguna" (hanya Super Admin dan Admin) berisi akun login dengan jenis aksesnya, dari pegawai atau pengguna baru. Sub menu "Hak Akses" belum diatur, jadi semua akun bisa membuka semua menu lain. "Konfigurasi" (hanya Super Admin dan Admin) berisi "Data Manajemen": nama, kontak, alamat, lokasi kantor, dan PIC (bisa lebih dari satu), satu data untuk seluruh aplikasi, dan "Rekening Manajemen": bank, nomor, pemilik, penggunaan, dan saldo awal, belum terhubung ke dompet dan arus kas, "Akun Social Media" dengan password yang terenkripsi, serta "Pengaturan Property": lima daftar pilihan yang dipakai form property, dan "Vendor": pihak luar per bidang dengan kontaknya, dipakai untuk provider internet di Profile dan di Kegiatan dan Maintenance. Daftar ini dipakai di tab Tim Pengelola, peserta visit, dan penanggung jawab persiapan. "Pendaftaran Property" berisi daftar property, status bar 6 tahap, serta isian 6 tahap (property yang sudah berjalan boleh menandai data lama "Belum ada"; lokasi, kodepos, alamat, dan link map diisi per property): tahap 1 (Permintaan pengelolaan), tahap 2 (Visit/Negosiasi), tahap 3 (Proposal Modal Awal), tahap 4 (Penandatanganan PKS), tahap 5 (Persiapan Operasional), dan tahap 6 (Pengelolaan) yang berisi tanggal mulai operasional, riwayat dan perpanjangan PKS, ringkasan, dan linimasa. Format Excel tahap 3 ada di `templates`.

## Menyalakan

```bash
brew services run postgresql@18
./jalankan.sh
```

Buka http://localhost:3100. Database `mesvara_pms` dibuat otomatis. Saat pertama kali, Terminal meminta password untuk `r00t`.

## Lupa password r00t

```bash
./jalankan.sh password
```

Semua perangkat yang sedang masuk akan diputus.

## Mengubah tampilan

Kode tampilan ada di `web/src`. Setelah mengubahnya:

```bash
cd web && npm install && npm run build
```

Hasilnya di `web/dist` ikut disimpan, jadi menyalakan aplikasi cukup dengan Go.

## Tes

```bash
TEST_DATABASE_URL="postgres://localhost:5432/mesvara_test?sslmode=disable" go test ./...
```

## Versi online

`Dockerfile` dipakai Render untuk membangun aplikasinya dari GitHub. Isinya mengatur `ONLINE=true`, jadi alamat mengikuti `PORT` dari server dan cookie login hanya lewat HTTPS. Yang wajib diisi di server: `DATABASE_URL`, `FOTO_BUCKET`, `AWS_ENDPOINT_URL_S3`, `AWS_REGION`, `AWS_ACCESS_KEY_ID`, dan `AWS_SECRET_ACCESS_KEY`. Jangan tulis isinya di file mana pun di sini.

`./jalankan.sh salin-foto` menyalin `data/foto` ke penyimpanan online, dengan variabel yang sama.

## Pengaturan

| Variabel | Bawaan |
|---|---|
| `DATABASE_URL` | `postgres://localhost:5432/mesvara_pms?sslmode=disable&connect_timeout=5` |
| `ADDR` | `127.0.0.1:3100` |
| `FOTO_DIR` | `data/foto`, berisi foto dan PDF PKS. Cadangan data harus mencakup folder ini dan database |
| `FOTO_BUCKET` | kosong, artinya foto disimpan di `FOTO_DIR` |
| `SECRET_KEY` | kosong. Di Mac kuncinya dibuat otomatis di `data/kunci-rahasia.txt`, dan kalau hilang semua password akun social media harus diisi ulang. Versi online wajib diisi dengan isi file itu supaya passwordnya bisa dibuka |
| `COOKIE_SECURE` | `false` di Mac, `true` di versi online. Wajib `true` saat memakai HTTPS |
