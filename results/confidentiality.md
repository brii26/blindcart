# Audit batas kerahasiaan

**Hasil: LULUS (tidak ada temuan).** Dijalankan 2026-12-01, profil P1.

Dokumen ini dibuat otomatis oleh `test/e2e/confidentiality_test.go`. Ulangi dengan:

```bash
go test -count=1 -tags e2e -run 'Audit|Confidentiality' ./test/e2e/
```

## Metodologi

1. Alur lewat klien lokal: Activate, 3 Topup, 5 Transact, CheckBalance, GetTransact.
2. Seluruh traffic klien ke server direkam proxy (`httputil.ReverseProxy`) ke `results/confidentiality/traffic.jsonl` (tidak di-commit karena besar).
3. Setiap body harus cocok persis dengan kontrak (field tak dikenal ditolak) dan setiap field sensitif harus bisa dimuat sebagai ciphertext.
4. 16 nilai sensitif (topup, tagihan, saldo) dicari dalam 79 bentuk teks, misalnya `149628.15`, `14962815`, `149.628,15`. Jumlah barang terlalu pendek untuk dicari sebagai teks, jadi dijamin oleh pemeriksaan nomor 3.
5. Byte `secret.key` dan setiap potongan 64 byte-nya dicari di traffic (termasuk hasil decode Base64), berkas server, isi database, dan log.
6. Kode server diperiksa: daftar route, interface kripto, dan tidak adanya pemakaian dekripsi atau secret key.
7. `TestAuditScannerDetectsLeaks` membuktikan pemindai menemukan kebocoran yang sengaja ditanam.

Data uji: topup 987654.32, 876543.21, 765432.19; belanja P003 x 7 (HEMAT10), P003 x 13 (COMBO), P003 x 11 (POTONG500), P003 x 17 (SETENGAH), P003 x 9 (tanpa diskon).

## Hasil scan

| Sumber | Yang diperiksa | Plaintext sensitif | Jejak secret key |
| --- | --- | --- | --- |
| Traffic | 18 pasang request dan response | 0 | 0 |
| Database | 1 akun, 5 transaksi | 0 | 0 |
| Berkas server | accounts.db | 0 | 0 |
| Log server | 19 baris request | 0 | 0 |

## Route server

Tidak ada route yang menerima ciphertext lalu mengembalikan plaintext.

| Route | Mengembalikan |
| --- | --- |
| `GET /api/v1/balance/{user_id}` | ciphertext saldo |
| `GET /api/v1/catalog` | katalog publik |
| `GET /api/v1/transactions/{user_id}` | ciphertext tagihan dan metadata |
| `GET /healthz` | status server |
| `POST /api/v1/activate` | status akun dan ciphertext saldo |
| `POST /api/v1/bills/batch` | ciphertext tagihan |
| `POST /api/v1/topup` | ciphertext saldo |
| `POST /api/v1/transact` | ciphertext tagihan dan saldo |

`POST /api/v1/bills/batch` tidak ikut alur traffic audit ini, yang hanya menjalankan lima layanan wajib. Yang diperiksa hanya route dan kodenya.

## Data sensitif dan data terbuka

| Data sensitif | Bentuk di server |
| --- | --- |
| Saldo | ciphertext |
| Nominal topup | ciphertext |
| Jumlah barang | ciphertext |
| Total tagihan | ciphertext |
| Metadata transaksi | ciphertext |
| Secret key | tidak pernah dikirim |

| Data terbuka | Contoh dari traffic |
| --- | --- |
| `user_id` | `audit_user` |
| `product_code` | `P003` |
| `discount_code` | `HEMAT10` |
| `transaction_id` | `da888a29-7e3c-4948-86b0-23b37577aeb9` |
| `created_at` | `2026-12-01T16:55:05.281803253Z` |
| Jumlah transaksi | 5 |
| Waktu akses | `2026-12-01T16:55:05Z` |
| Ukuran pesan | Transact: 2098188 byte dikirim, 699985 byte diterima |

Karena harga dan kode produk terbuka, server tahu barang apa yang dibeli, tetapi tidak tahu jumlah, tagihan, maupun saldo.

## Contoh JSON per layanan

Nilai Base64 dipotong. Berkas yang sama ada di `results/confidentiality/examples/`.

Awalan semua ciphertext sama karena itu header serialisasi Lattigo (metadata seperti scale), bukan nilai yang dienkripsi.

### POST /api/v1/activate

```json
{
  "method": "POST",
  "path": "/api/v1/activate",
  "request": {
    "balance": "AXsiUGxhaW50ZXh0TWV0YURhdGEiOnsiU2NhbGUiOnsiVmFsdWUiOiI2Ljg3MTk0NzY3MzYwMDAwMDAw...",
    "format_version": 1,
    "params": "eyJMb2dOIjoxNCwiTG9nTnRoUm9vdCI6MTUsIlEiOlsxMTUyOTIxNTA0NjA2NzQ4NjczLDQzOTgwNDYx...",
    "public_key": "AgAAAAAAAAADAAAAAAAAAABAAAAAAAAAuuihnp20tQDiTr/1Lux7ACiNBeSp3EUJ+gwSA8FBCAPT2o21...",
    "relin_key": "AAAAAAAAAAADAAAAAAAAAAEAAAAAAAAAAgAAAAAAAAADAAAAAAAAAABAAAAAAAAAIVo8Jc9LcQwWSD7O...",
    "user_id": "audit_user"
  },
  "response": {
    "balance": "AXsiUGxhaW50ZXh0TWV0YURhdGEiOnsiU2NhbGUiOnsiVmFsdWUiOiI2Ljg3MTk0NzY3MzYwMDAwMDAw...",
    "status": "ACTIVE",
    "user_id": "audit_user"
  },
  "status": 201
}
```

### POST /api/v1/topup

```json
{
  "method": "POST",
  "path": "/api/v1/topup",
  "request": {
    "amount": "AXsiUGxhaW50ZXh0TWV0YURhdGEiOnsiU2NhbGUiOnsiVmFsdWUiOiI2Ljg3MTk0NzY3MzYwMDAwMDAw...",
    "user_id": "audit_user"
  },
  "response": {
    "balance": "AXsiUGxhaW50ZXh0TWV0YURhdGEiOnsiU2NhbGUiOnsiVmFsdWUiOiI2Ljg3MTk0NzY3MzYwMDAwMDAw...",
    "user_id": "audit_user"
  },
  "status": 200
}
```

### POST /api/v1/transact

```json
{
  "method": "POST",
  "path": "/api/v1/transact",
  "request": {
    "discount_code": "HEMAT10",
    "metadata": "AXsiUGxhaW50ZXh0TWV0YURhdGEiOnsiU2NhbGUiOnsiVmFsdWUiOiI2Ljg3MTk0NzY3MzYwMDAwMDAw...",
    "product_code": "P003",
    "quantity": "AXsiUGxhaW50ZXh0TWV0YURhdGEiOnsiU2NhbGUiOnsiVmFsdWUiOiI2Ljg3MTk0NzY3MzYwMDAwMDAw...",
    "user_id": "audit_user"
  },
  "response": {
    "balance": "AXsiUGxhaW50ZXh0TWV0YURhdGEiOnsiU2NhbGUiOnsiVmFsdWUiOiI2Ljg3MTk0NzY3MzYwMDAwMDAw...",
    "bill": "AXsiUGxhaW50ZXh0TWV0YURhdGEiOnsiU2NhbGUiOnsiVmFsdWUiOiI2Ljg3MTk0NzY3MzYwMDAwMDAw...",
    "transaction_id": "da888a29-7e3c-4948-86b0-23b37577aeb9"
  },
  "status": 201
}
```

### GET /api/v1/balance

```json
{
  "method": "GET",
  "path": "/api/v1/balance/audit_user",
  "response": {
    "balance": "AXsiUGxhaW50ZXh0TWV0YURhdGEiOnsiU2NhbGUiOnsiVmFsdWUiOiI2Ljg3MTk0NzY3MzYwMDAwMDAw...",
    "user_id": "audit_user"
  },
  "status": 200
}
```

### GET /api/v1/transactions

```json
{
  "method": "GET",
  "path": "/api/v1/transactions/audit_user",
  "response": {
    "transactions": [
      {
        "bill": "AXsiUGxhaW50ZXh0TWV0YURhdGEiOnsiU2NhbGUiOnsiVmFsdWUiOiI2Ljg3MTk0NzY3MzYwMDAwMDAw...",
        "created_at": "2026-12-01T16:55:05.281803253Z",
        "metadata": "AXsiUGxhaW50ZXh0TWV0YURhdGEiOnsiU2NhbGUiOnsiVmFsdWUiOiI2Ljg3MTk0NzY3MzYwMDAwMDAw...",
        "transaction_id": "da888a29-7e3c-4948-86b0-23b37577aeb9"
      }
    ],
    "user_id": "audit_user"
  },
  "status": 200
}
```
