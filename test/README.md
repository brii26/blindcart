# Panduan Uji Manual U02 (Persistensi Kunci & Sesi)

Panduan ini dipakai untuk memverifikasi skenario **U02** secara manual lewat GUI web (dan untuk demonstrasi video).

## Prasyarat
1. Jalankan server dan client di dua terminal terpisah:
   - Terminal 1: `make run-server`
   - Terminal 2: `make run-client`
2. Buka `http://127.0.0.1:8081` di browser.

## Varian A: Ekspor, Restart, Hapus Keystore, lalu Impor Ulang
1. Buka halaman **Akun**:
   - Buat akun baru (mis. `u02_demo`, pilih profil `P1` atau `P2`) → klik **Generate keys**.
   - Klik **Activate** dan pastikan saldo awal terbaca mendekati `Rp0,00`.
2. Buka halaman **Saldo** → lakukan Topup `100000`.
3. Buka halaman **Belanja** → lakukan 2 transaksi:
   - `P001`, kuantitas `2`, diskon `COMBO` (tagihan acuan `Rp22.000,00`).
   - `P002`, kuantitas `1`, tanpa diskon (tagihan acuan `Rp8.000,00`).
4. Catat saldo akhir (`~Rp70.000,00`) serta isi halaman **Riwayat** (2 transaksi).
5. Kembali ke halaman **Akun** → unduh keempat berkas kunci ke folder terpisah:
   - `params.bin`
   - `secret.key`
   - `public.key`
   - `relin.key`
6. Hentikan proses `server` dan `client` (`Ctrl+C`).
7. Hapus atau pindahkan folder keystore akun `~/.blindcart/keys/u02_demo` (simulasi aplikasi pindah perangkat). Jangan hapus berkas database server (`data/blindcart.db`).
8. Jalankan ulang `server` lalu `client`, buka lagi `http://127.0.0.1:8081`.
9. Pada halaman **Akun** → bagian **Impor**, masukkan `user_id` (`u02_demo`) dan unggah keempat berkas yang tadi diekspor tanpa membangkitkan kunci baru.
10. Buka halaman **Saldo** (`CheckBalance`) dan **Riwayat** (`GetTransact`):
    - Pastikan saldo mendekati `Rp70.000,00` (sama seperti sebelum restart).
    - Pastikan kedua transaksi muncul dengan produk, kuantitas, kode diskon, dan tagihan yang sama.

## Varian B: Restart Tanpa Menghapus Keystore
1. Hentikan `server` dan `client` (`Ctrl+C`) tanpa menghapus `~/.blindcart/keys/`.
2. Jalankan kembali `server` dan `client`.
3. Pilih akun yang sudah ada pada dropdown header → buka **Saldo** dan **Riwayat** dan pastikan data langsung terbaca tanpa impor atau keygen ulang.
