# Analisis Keamanan

Dokumen ini membahas keamanan rancangan Blindcart. Hasil uji merujuk berkas di folder [`results/`](../results). Pernyataan tanpa rujukan uji berasal dari pembacaan kode atau dari sumber yang disebut. Hal yang belum diuji ditandai **belum diuji**.

| Bagian | Penanggung jawab |
| --- | --- |
| 1 Model ancaman, 3 Kerahasiaan terhadap server, 4 Metadata, 7 Integritas, 8 Replay dan rollback, 9 Validasi format | Brian |
| 2 Pengaruh parameter, 6 Keterbatasan aproksimasi | Frederiko |
| 5 Risiko kunci rahasia | Darrel |
| 10 Rekomendasi | Bersama |

## Sumber bukti

| Kode | Isi | Berkas |
| --- | --- | --- |
| U03 | Isolasi antarpengguna | [`results/security/U03.json`](../results/security/U03.json) |
| U06 | Saldo tidak mencukupi | [`results/security/U06.json`](../results/security/U06.json) |
| U07 | Batas kedalaman perkalian | [`results/security/U07.json`](../results/security/U07.json) |
| U08 | Muatan dan ciphertext tidak valid | [`results/security/U08.json`](../results/security/U08.json) |
| U09 | Relinearization key dari pasangan lain | [`results/security/U09.json`](../results/security/U09.json) |
| SEC | Replay, rollback, klien tidak jujur, origin asing | [`results/security/SEC.json`](../results/security/SEC.json) |
| Audit | Batas kerahasiaan | [`results/confidentiality.md`](../results/confidentiality.md) |
| Akurasi | Galat 5 rangkaian transaksi | [`results/accuracy/summary.csv`](../results/accuracy/summary.csv) |
| Performa | Latensi dan ukuran artefak | [`results/analysis/perf_table.md`](../results/analysis/perf_table.md), [`results/analysis/size_table.md`](../results/analysis/size_table.md) |

Laporan skenario dibuat ulang dengan perintah berikut. Hasilnya tertulis di `results/scenarios/`, dan salinan yang dikutip di sini ada di `results/security/`. Angka acak seperti hasil dekripsi dengan kunci salah akan berbeda di tiap eksekusi.

```bash
go test -count=1 -tags e2e ./test/e2e/...
```

```bash
go run ./cmd/fhelab wrong-rlk
```

```bash
go run ./cmd/fhelab depth
```

## 1. Model ancaman

Server diasumsikan **honest-but-curious**: ia menjalankan perhitungan dengan benar, tetapi boleh mencoba mempelajari data pengguna dari apa yang diterimanya.

| Sifat | Dilindungi? | Keterangan |
| --- | --- | --- |
| Kerahasiaan saldo, nominal topup, kuantitas, tagihan, metadata | Ya, oleh CKKS | Server hanya melihat ciphertext (Audit) |
| Autentikasi pengirim | Tidak | Server tidak meminta bukti identitas, cukup `user_id` |
| Integritas ciphertext | Tidak | U03, U08, SEC |
| Kebenaran perhitungan server | Tidak | Klien tidak bisa membuktikan server menghitung dengan benar |
| Kesegaran data (anti replay dan rollback) | Tidak | SEC |
| Kerahasiaan metadata (produk, diskon, waktu) | Tidak | Lihat bagian 4 |
| Ketersediaan | Di luar cakupan | Tidak ada pembatasan laju request |

Karena server tidak mengautentikasi pengirim, siapa pun yang dapat menjangkau server dan mengetahui `user_id` bisa mengambil ciphertext akun itu dan mengirim Topup. Server berjalan tanpa TLS. Alamat bawaannya `127.0.0.1:8080`, tetapi bisa diubah ke alamat jaringan. Pemakaian di luar satu mesin memerlukan TLS dan autentikasi.

## 2. Pengaruh parameter

| Parameter | P1 | P2 |
| --- | --- | --- |
| Derajat polinomial `N` | 16384 | 32768 |
| `log_q` | 60, 42, 42 | 60, 42, 42, 42 |
| `log_p` | 60 | 60, 60 |
| `log(QP)` | 204 | 306 |
| Batas `log(QP)` untuk 128 bit | 438 | 881 |
| Skala `Δ` | 2^36 | 2^36 |
| Kedalaman perkalian | 2 | 3 |

Batas 128 bit klasik diambil dari *Homomorphic Encryption Standard* v1.1 (Albrecht dkk.) untuk kunci ternary:

| `N` | 4096 | 8192 | 16384 | 32768 |
| --- | --- | --- | --- | --- |
| `log(QP)` maksimum | 109 | 218 | 438 | 881 |

Distribusi kunci rahasia (ternary) dan galat (Gaussian, σ = 3,2) memakai bawaan Lattigo. Keamanan bersandar pada kesulitan masalah **Ring Learning With Errors (RLWE)**: untuk `N` tetap, `QP` yang lebih besar menurunkan keamanan, dan `N` yang lebih besar menaikkannya. Kedua profil berada jauh di bawah batas. Estimasi dengan *lattice estimator* **belum dilakukan**.

**Latensi (median 30 run) dan ukuran**

Diukur pada Intel Core i5-10500T, Linux, Go 1.27.4, Lattigo v6.2.0 ([`results/bench/env.json`](../results/bench/env.json)).

| Metrik | P1 | P2 |
| --- | --- | --- |
| Pembangkitan kunci | 19,5 ms | 46,0 ms |
| Evaluasi Transact di server | 35,7 ms | 95,1 ms |
| Transact end-to-end | 117,1 ms | 338,4 ms |
| Topup end-to-end | 63,8 ms | 155,1 ms |
| Public key | 1.024 KiB | 3.072 KiB |
| Relinearization key | 3.072 KiB | 6.144 KiB |
| Ciphertext baru | 768 KiB | 2.048 KiB |
| Ciphertext tagihan | 256 KiB | 1.024 KiB |
| Request Transact (JSON) | 2.049 KiB | 5.462 KiB |

**Presisi (galat absolut terbesar)**

| Rangkaian | P1 | P2 |
| --- | --- | --- |
| S1 | 8,4×10⁻⁸ | 1,4×10⁻⁷ |
| S2 | 1,4×10⁻⁷ | 8,4×10⁻⁷ |
| S3 | 0,0021 | 0,0043 |
| S4 | 0,0200 | 0,0851 |
| S5 | 0,0079 | 0,0089 |

Pengaruh yang terlihat:

- **Derajat polinomial.** Menggandakan `N` membuat latensi dan ukuran naik sekitar 2 sampai 4 kali. Pada data kita P2 tidak lebih presisi daripada P1. Noise CKKS memang cenderung naik bersama `N`, tetapi penyebab selisih ini **belum diuji** terpisah.
- **Rantai modulus.** Menentukan kedalaman perkalian. U07: P1 bisa dua kali rescale dan gagal pada yang ketiga, P2 tiga kali dan gagal pada yang keempat. Tanpa rescale, skala terus membesar sampai hasil rusak (P1 pada langkah 4, P2 pada langkah 5).
- **Skala.** Skala yang lebih besar menambah presisi, tetapi memerlukan prima yang lebih besar sehingga `log(QP)` naik. Kedua profil memakai `Δ` yang sama, jadi pengaruh skala **belum diuji** secara empiris.

## 3. Mengapa server tidak bisa membaca nilai

Server hanya menyimpan parameter, public key, relinearization key, dan ciphertext. Tidak satu pun bisa mendekripsi. Memulihkan kunci rahasia atau isi ciphertext dari artefak itu berarti memecahkan RLWE. Relinearization key diturunkan dari kunci rahasia dan dienkripsi di bawah kunci itu sendiri, sehingga keamanannya juga bersandar pada asumsi *circular security*.

Bukti dari Audit:

- 18 pasang request dan response, database, berkas server, dan 19 baris log diperiksa. Tidak ditemukan nilai sensitif dalam bentuk plaintext maupun potongan `secret.key`.
- Server tidak punya route yang menerima ciphertext lalu mengembalikan plaintext.

Batasnya: CKKS di Lattigo hanya menjamin keamanan **IND-CPA**, yaitu terhadap lawan pasif. Jika hasil dekripsi CKKS diberikan kembali kepada lawan, kunci rahasia bisa dipulihkan (serangan Li dan Micciancio, dibahas di `SECURITY.md` milik Lattigo). Karena itu nilai `decrypted_raw` tidak boleh dikirim ke server. Aplikasi tidak mengirimnya, tetapi juga **tidak** menambahkan *noise flooding*.

## 4. Metadata yang masih terlihat

| Terlihat oleh server | Dari mana |
| --- | --- |
| `user_id` | Semua request |
| `product_code`, `discount_code` | Transact dan batch |
| Harga dasar dan aturan diskon | Katalog milik server |
| `transaction_id`, waktu, jumlah transaksi | Database |
| Waktu dan frekuensi topup serta cek saldo | Request yang diterima |
| Jumlah item dalam satu batch | Request batch |
| Profil parameter | `params` saat Activate dan ukuran ciphertext |
| Ukuran pesan | Contoh Audit P1: Transact mengirim 2.098.188 byte |

Contoh kesimpulan yang bisa ditarik server:

- Produk dan diskon diketahui, jadi harga satuan setelah diskon diketahui. Yang tidak diketahui hanya jumlah barang, tagihan, dan saldo.
- Pola waktu belanja dan kebiasaan memilih diskon bisa dipetakan per `user_id`.
- Frekuensi topup terlihat, walaupun nominalnya tidak.
- Ukuran ciphertext tetap untuk satu profil, sehingga tidak membocorkan nilai, tetapi menunjukkan profil yang dipakai.

Mengenkripsi ID produk di dalam `metadata` tidak menyembunyikannya dari server, karena kode yang sama juga dikirim terbuka untuk mencari harga.

## 5. Risiko kunci rahasia

**Mitigasi yang diterapkan**

| Mitigasi | Bukti |
| --- | --- |
| `secret.key` disimpan dengan izin `0600`, folder akun `0700` | `internal/keystore` |
| Klien lokal menolak alamat selain loopback | `internal/client/net.go` |
| Tidak ada field kunci rahasia di kontrak API server | `internal/wire` |
| Tidak ada jejak `secret.key` di traffic, database, dan log | Audit |
| Kunci diserialisasi terpisah, jadi `params`, `pk`, dan `rk` tidak memuat `sk` | `internal/fhe/serial.go` |
| Server hanya menerima parameter dari daftar profil | U08 kasus A15 |
| Profil yang melewati batas `log(QP)` ditolak saat start | `TestRejectInvalidProfiles` |
| `*.key` diabaikan Git, kecuali kunci uji | `.gitignore` |

**Risiko yang tersisa**

- **Klien lokal tidak memeriksa `Host` dan `Origin`, dan tidak punya autentikasi.** Pada SEC, request dengan `Host` dan `Origin` asing tetap mendapat isi `secret.key` (524.336 byte pada P1, 1.572.928 byte pada P2). Impor dengan `Origin` asing dan `overwrite=true` juga diterima (201) dan mengganti kunci akun. Response tidak memuat header `Access-Control-Allow-Origin`. Uji ini memakai klien HTTP buatan sendiri. Apakah browser tertentu bisa dipakai untuk memanfaatkannya **belum diuji**.
- Endpoint ekspor memberikan `secret.key` kepada proses apa pun di mesin yang bisa mengakses port klien, sehingga izin berkas `0600` tidak melindungi dari jalur ini.
- `secret.key` tidak dienkripsi dengan kata sandi. Siapa pun yang menyalin berkasnya bisa mendekripsi semua data akun.
- Perilaku izin berkas di Windows **belum diuji**.
- Kunci di `test/fixtures/` bersifat publik dan hanya untuk pengujian.

**Pengiriman konteks berisi kunci rahasia.** Beberapa pustaka menggabungkan semua kunci dalam satu objek konteks, sehingga bisa terkirim tanpa sengaja. Lattigo memisahkannya, dan klien hanya mengirim `params`, `pk`, `rk`, dan ciphertext.

**Parameter di luar rekomendasi.** Lattigo menyerahkan pemilihan parameter yang aman kepada pengembang. Parameter yang terlalu lemah membuat RLWE bisa dipecahkan dan seluruh data terbuka. Karena itu pemeriksaan `log(QP)` dilakukan oleh aplikasi sendiri.

## 6. Keterbatasan aproksimasi

**Nilai uang.** CKKS menghasilkan nilai hampiran. Batas yang dipakai pengujian adalah `max(0,01, 10⁻⁶ × |acuan|)`.

- Pada S4, 9 saldo di tiap profil berselisih lebih dari 0,01, dengan galat terbesar 0,085 (P2). Selisih itu muncul setelah transaksi bernilai jutaan dan terbawa ke saldo berikutnya.
- Tampilan dibulatkan ke 2 desimal. Dibandingkan dengan acuan, 78 dari 160 saldo P1 dan 41 dari 160 saldo P2 berbeda pada angka sen (dihitung dari kolom `ref_balance` dan `dec_balance_raw` di `results/accuracy/`).
- Ambang saldo negatif di klien adalah -0,01, lebih kecil daripada galat terbesar yang terukur. Perilaku untuk saldo yang tepat nol setelah transaksi besar **belum diuji**.
- Karena itu CKKS tidak cocok sebagai satu-satunya pencatatan uang yang harus eksak.

**ID numerik.** ID produk, kuantitas, dan ID diskon dipulihkan dengan pembulatan, dan hanya diterima jika `|x − round(x)| ≤ 0,01`. Nilai di luar toleransi ditampilkan sebagai tidak valid. `metadata` tidak pernah dihitung ulang oleh server, jadi hanya membawa noise enkripsi. Galat `metadata` tidak diukur tersendiri.

**Batas nilai.** Setiap masukan dibatasi `max_abs_value` 8.000.000 oleh klien. Server tidak bisa memeriksa saldo hasil penjumlahan karena terenkripsi. Batas atas saldo kumulatif **belum diuji**.

**Saldo tidak dijamin cukup.** Server tidak bisa membandingkan saldo dengan tagihan, karena perbandingan bukan operasi dasar CKKS dan hampiran polinomialnya membutuhkan kedalaman yang jauh lebih besar. U06: topup 10.000 lalu belanja 25.000 tetap diterima, saldo menjadi sekitar -15.000, dan baru ditandai negatif oleh klien setelah dekripsi.

## 7. Kerahasiaan dan integritas

Kerahasiaan berarti server tidak bisa membaca nilai. Integritas berarti perubahan nilai bisa dideteksi. CKKS hanya memberi yang pertama. Ciphertext memang dirancang agar bisa diubah lewat operasi aritmetika, dan tidak membawa tanda autentikasi.

| Percobaan | Hasil | Bukti |
| --- | --- | --- |
| Ubah 4 byte ciphertext topup | Diterima (200), saldo berubah menjadi sekitar 1,1×10³⁴ | U08 bagian B |
| Kirim ciphertext saldo lama sebagai nominal topup | Diterima, saldo 100.000 menjadi 200.000 | U08 bagian B |
| Topup dengan ciphertext dari public key akun lain | Diterima (200), saldo rusak | U03 langkah 7 |
| Dekripsi saldo dengan kunci rahasia akun lain | Tanpa error, menghasilkan angka acak | U03 |
| Evaluasi dengan relinearization key pasangan lain | Tanpa error, tagihan rusak (acuan 22.000) | U09 |
| Kuantitas `-2`, metadata menyatakan 5 | Diterima (201), saldo naik 25.000, riwayat menampilkan 5 | SEC |
| Kuantitas `0` dengan `POTONG500` | Diterima (201), saldo naik 500 | SEC |

Kesimpulannya:

- **Server** bisa mengubah atau menukar ciphertext tanpa terdeteksi oleh CKKS. Klien akan mendekripsi apa pun yang bisa dimuat dengan parameter akun. Perubahan byte menghasilkan angka yang jelas janggal, tetapi penukaran dengan ciphertext sah lain milik akun yang sama menghasilkan angka yang tampak wajar.
- **Server** tidak bisa membuktikan bahwa relinearization key berasal dari pasangan kunci yang sama dengan public key. Key dari profil lain ditolak saat dimuat karena ukurannya berbeda (U09).
- **Klien jahat** bisa mengirim kuantitas negatif atau nol dan metadata yang tidak sesuai. Batas kuantitas 1 sampai 1000 hanya diperiksa di klien lokal, yang bisa dilewati dengan memanggil server langsung.

## 8. Replay dan rollback

**Rancangan ini tidak tahan terhadap replay maupun rollback.**

| Serangan | Cara | Hasil |
| --- | --- | --- |
| Replay Topup | Request yang sama persis dikirim dua kali | Keduanya 200, saldo 2.000 padahal niatnya 1.000 (SEC) |
| Rollback saldo | Server mengembalikan ciphertext saldo sebelum belanja | Klien menampilkan 100.000, bukan 75.000, tanpa peringatan, sementara riwayat tetap mencatat 1 transaksi (SEC) |

Replay Transact **belum diuji**, tetapi kontraknya sama: tidak ada pengenal request. Activate ulang untuk `user_id` yang sudah ada ditolak dengan 409.

Informasi tambahan yang dibutuhkan:

- **ID request atau nonce** yang unik, disimpan server, supaya request yang sama ditolak.
- **Nomor urut per akun** yang naik tiap perubahan saldo, supaya urutan lama ditolak.
- **Status tepercaya di klien**, misalnya hash ciphertext saldo terakhir, nomor urut terakhir, dan jumlah riwayat. Ini yang diperlukan untuk mendeteksi rollback oleh server.
- **Tanda tangan atau MAC di luar CKKS** atas request berikut nonce dan nomor urutnya.

Nonce dan tanda tangan yang diperiksa server melindungi dari pihak ketiga, tetapi tidak dari server itu sendiri. Terhadap server, klien harus menyimpan dan memeriksa statusnya sendiri. Status itu bisa mendeteksi saldo lama dikembalikan, tetapi tidak membuktikan perhitungan server benar.

## 9. Validasi format dan deteksi manipulasi

**Yang diperiksa server:** JSON ketat, Base64 standar, parameter termasuk profil yang diizinkan, ukuran dan struktur objek, derajat ciphertext, derajat polinomial, level, dan skala.

U08 bagian A: 18 kasus muatan rusak ditolak (17 dengan 400, 1 dengan 413), dan database tidak berubah pada semua kasus.

**Yang tidak diperiksa:** siapa pembuat ciphertext, dengan kunci apa dibuat, nilai di dalamnya, dan apakah isinya pernah diubah.

Ciphertext yang formatnya benar akan diterima walaupun isinya sudah dimanipulasi (U08 bagian B, U03). Lolos validasi format hanya berarti objek itu bisa diproses, bukan berarti asli.

## 10. Rekomendasi pengembangan

| Prioritas | Rekomendasi | Menjawab |
| --- | --- | --- |
| 1 | Klien lokal memeriksa `Host` dan `Origin`, dan memakai token sesi | Bagian 5 |
| 2 | TLS dan autentikasi pengguna di server | Bagian 1 |
| 3 | ID request, nomor urut, dan status tepercaya di klien | Bagian 8 |
| 4 | Tanda tangan atas request, serta pemeriksaan integritas data tersimpan | Bagian 7 |
| 5 | Enkripsi `secret.key` dengan kata sandi | Bagian 5 |
| 6 | Bukti zero-knowledge untuk rentang kuantitas, atau pemeriksaan di pihak tepercaya | Bagian 7 |
| 7 | Pencatatan uang eksak, misalnya skema BFV atau BGV untuk nilai dalam satuan sen | Bagian 6 |
| 8 | Verifikasi relinearization key di klien dengan satu perkalian uji saat impor | Bagian 7 |
| 9 | Verifikasi parameter dengan *lattice estimator* | Bagian 2 |
