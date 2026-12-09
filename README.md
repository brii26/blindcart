<div align="center">
   <img width="100%" src="https://capsule-render.vercel.app/api?type=waving&height=260&color=0:1F6FEB,100:0B2A5B&text=blindcart&fontColor=FFFFFF&fontSize=62&desc=IF4020%20Cryptography&descAlignY=76&descSize=17&descColor=C9D8F5" />
</div>

<div align="center">
   <br/>
   <img src="https://img.shields.io/badge/Go-1.27.4-00ADD8?style=for-the-badge&logo=go&logoColor=white" />
   <img src="https://img.shields.io/badge/Lattigo-6.2.0-181717?style=for-the-badge" />
   <img src="https://img.shields.io/badge/SQLite-embedded-003B57?style=for-the-badge&logo=sqlite&logoColor=white" />
   <img src="https://img.shields.io/badge/React-19-61DAFB?style=for-the-badge&logo=react&logoColor=black" />
   <img src="https://img.shields.io/badge/TypeScript-7-3178C6?style=for-the-badge&logo=typescript&logoColor=white" />
</div>

---

## About

`blindcart` is an online shop that computes bills and balances directly on data encrypted with the CKKS fully homomorphic encryption scheme. A local client creates the keys, encrypts requests, and decrypts responses. The server stores and evaluates ciphertexts and never decrypts them.

Encryption hides the values from the server. It does not authenticate users or ciphertexts, and it does not prevent replay or rollback, see [`docs/security.md`](docs/security.md).

Main features:

- **Five encrypted services**
  Activate, CheckBalance, Topup, Transact, and GetTransact over REST. Balances, topup amounts, quantities, bills, and metadata travel only as ciphertexts.
- **Local client and web GUI**
  The client keeps the secret key on the user's device and serves a web GUI that shows both the ciphertext and the decrypted value.
- **Two parameter profiles**
  `P1` and `P2`, both within the 128 bit limit, selectable without a rebuild.
- **Batch bills with SIMD (bonus)**
  Many bills are computed in one ciphertext, one slot per item.
- **API documentation (bonus)**
  OpenAPI definitions hosted with Swagger UI on GitHub Pages: https://brii26.github.io/blindcart/
- **Demo video (bonus)**
  Walkthrough of the program, CKKS parameters, the five services and the main test results: https://www.youtube.com/watch?v=s-xxzQgric4

---

## Tech Stack

| Layer | Technology |
|:---|:---|
| Language | Go 1.27.4 |
| Homomorphic encryption | CKKS from Lattigo v6.2.0 |
| Server and local client | Go `net/http` |
| Database | SQLite through `modernc.org/sqlite` (no CGO) |
| Web GUI | React 19, React Router 7, TypeScript 7, Vite 8, Tailwind CSS 4, Node 26 |
| API docs | OpenAPI 3.1, Swagger UI 5.36.0, GitHub Pages |
| Analysis | Python with pandas 3.1.2 and matplotlib 3.11.2 |
| CI/CD | GitHub Actions |

## Dependencies

| Component | Version | Used for | Documentation |
|:---|:---|:---|:---|
| Lattigo | v6.2.0 | CKKS keys, encryption, evaluation | https://pkg.go.dev/github.com/tuneinsight/lattigo/v6@v6.2.0 |
| modernc.org/sqlite | v1.63.0 | Server storage | https://pkg.go.dev/modernc.org/sqlite |
| google/uuid | v1.6.0 | Transaction IDs | https://pkg.go.dev/github.com/google/uuid |
| joho/godotenv | v1.5.1 | Reading `.env` | https://pkg.go.dev/github.com/joho/godotenv |
| gopkg.in/yaml.v3 | v3.0.1 | Reading the profiles file | https://pkg.go.dev/gopkg.in/yaml.v3 |
| React, React Router | 19, 7 | Web GUI | https://react.dev, https://reactrouter.com |
| Vite, Tailwind CSS | 8, 4 | GUI build and styling | https://vite.dev, https://tailwindcss.com |

Exact versions are locked in [`go.mod`](go.mod) and [`web/package-lock.json`](web/package-lock.json). Go downloads its modules on the first build, and `make web` runs `npm ci`.

---

## CKKS Parameters

Lattigo is used with the standard ring, its default secret and error distributions, and its built-in NTT. The profiles live in [`config/profiles.yaml`](config/profiles.yaml).

| Parameter | `P1` (default) | `P2` |
|:---|:---|:---|
| `log_n` (`N`) | 14 (16384) | 15 (32768) |
| Slots | 8,192 | 16,384 |
| `log_q` | 60, 42, 42 | 60, 42, 42, 42 |
| `log_p` | 60 | 60, 60 |
| `log2(QP)`, approx. | 204 | 306 |
| 128 bit `log2(QP)` cap | 438 | 881 |
| Scale | 2^36 | 2^36 |
| Multiplicative depth | 2 | 3 |
| Largest supported value | 8,000,000 | 8,000,000 |

The caps come from the [Homomorphic Encryption Standard v1.1](https://homomorphicencryption.org/wp-content/uploads/2024/08/Homomorphic-Encryption-Standard-v1.1.pdf) for uniform ternary secrets, and the server checks them at startup. `BLINDCART_PROFILE=P2` selects P2 without a rebuild. The design is described in [`docs/ckks.md`](docs/ckks.md).

---

## Architecture

```mermaid
flowchart LR
  subgraph DEV["User device"]
    GUI["Web GUI"] -- "/local/..." --> CLI["Local client<br/>127.0.0.1:8081"]
    KEYS[("Keystore<br/>secret.key")] --- CLI
  end

  subgraph SRV["Server, 127.0.0.1:8080"]
    API["REST API<br/>evaluates ciphertexts"] --> DB[("SQLite")]
  end

  CLI -- "/api/v1/... with ciphertexts" --> API
  API -- "ciphertexts" --> CLI
```

| Data | What the server sees |
|:---|:---|
| Secret key | Never sent |
| Parameters, public key, relinearization key | Stored |
| Balance, topup amount, quantity, bill, metadata | Ciphertext only |
| User ID, product code, discount code, catalog, time | Plaintext |

The bill is `price × quantity × (1 − percent) − fixed`, and the new balance is the old balance minus the bill, both computed on ciphertexts.

---

## Running

The server listens on `127.0.0.1:8080` and the local client on `127.0.0.1:8081`. Open <http://127.0.0.1:8081> in a browser.

### From a release archive

No Go or Node is needed. Pushing a `v*` tag publishes `blindcart_<version>_linux_amd64.zip` and `blindcart_<version>_windows_amd64.zip` to [GitHub Releases](https://github.com/brii26/blindcart/releases). The archives can also be built locally with `make web dist`, which writes them to `dist/`.

Unzip an archive, open a terminal in that folder, and start the server:

```sh
./server
```

In a second terminal in the same folder, start the client:

```sh
./client
```

On Windows, run these in PowerShell instead:

```powershell
.\server.exe
```

```powershell
.\client.exe
```

The Windows binaries are cross compiled and have not been run on Windows.

### From source

Prerequisites: Go 1.27.4, Node 26, and `make`.

```sh
git clone https://github.com/brii26/blindcart.git
cd blindcart
make web build
```

Terminal 1:

```sh
make run-server
```

Terminal 2:

```sh
make run-client
```

### From source on Windows without WSL

These PowerShell commands replace `make`. They have not been run on Windows. WSL is the alternative if you want to use `make`.

```powershell
git clone https://github.com/brii26/blindcart.git
cd blindcart
Copy-Item .env.example .env
npm --prefix web ci
npm --prefix web run build
Copy-Item -Recurse -Force web\dist\* internal\client\webdist\
```

Terminal 1:

```powershell
go run ./cmd/server
```

Terminal 2:

```powershell
go run ./cmd/client
```

### Configuration

Both programs read the environment and the `.env` file in the working directory. Shell variables take priority. Start from [`.env.example`](.env.example).

| Variable | Default or example | Used by |
|:---|:---|:---|
| `BLINDCART_SERVER_ADDR` | `127.0.0.1:8080` | Server |
| `BLINDCART_DB` | `data/blindcart.db`, required | Server |
| `BLINDCART_CATALOG` | `data/catalog.json`, required | Server |
| `BLINDCART_DISCOUNTS` | `data/discounts.json`, required | Server |
| `BLINDCART_BATCH_MAX` | `1024` | Server |
| `BLINDCART_CLIENT_ADDR` | `127.0.0.1:8081`, loopback only | Client |
| `BLINDCART_SERVER_URL` | `http://127.0.0.1:8080` | Client |
| `BLINDCART_KEYS_DIR` | `~/.blindcart/keys` | Client |
| `BLINDCART_PROFILE` | `P1` | Server and client |
| `BLINDCART_PROFILES_FILE` | `config/profiles.yaml` | Server and client |
| `BLINDCART_WEB_PORT` | `5173` | `make dev-web` |
| `BLINDCART_DOCS_ADDR` | `127.0.0.1:8000` | `make api-docs` |

---

## Using the GUI

The GUI labels are in Indonesian. The account in the top bar is the one that every page acts on.

### 1. Accounts and keys (Akun)

1. Under **Buat Akun Baru**, enter a user ID (3 to 32 characters of `a-z`, `0-9`, `_`), choose a profile, and press **Generate Keys**.
2. Activate the account. The server receives the parameters, public key, relinearization key, and an encrypted zero balance.
3. To back up, download `params.bin`, `public.key`, `relin.key`, and `secret.key` under **Ekspor Berkas Kunci**.
4. To restore, enter the user ID under **Impor Kunci Lokal**, pick the four files, and press **Impor Kunci**.

<div align="center">
   <img src="docs/screenshots/akun.png" width="720" alt="Account page" />
</div>

### 2. Balance and topup (Saldo)

Enter an amount of up to 2 decimals, or use a quick amount, then press **Top-up Saldo**. The page shows the ciphertext held by the server next to the decrypted balance.

<div align="center">
   <img src="docs/screenshots/saldo.png" width="720" alt="Balance page" />
</div>

### 3. Shopping (Belanja)

Choose a product, a quantity from 1 to 1000, and a discount code, then press **Kirim Transaksi**. The result compares the decrypted bill with a plaintext reference that is computed locally and never sent.

<div align="center">
   <img src="docs/screenshots/belanja.png" width="720" alt="Shopping page" />
</div>

The server cannot check that the balance is sufficient. A negative balance is flagged by the client after decryption.

<div align="center">
   <img src="docs/screenshots/saldo-negatif.png" width="720" alt="Negative balance warning" />
</div>

### 4. History (Riwayat)

Lists past transactions with the decrypted bill, product, quantity, and discount.

<div align="center">
   <img src="docs/screenshots/riwayat.png" width="720" alt="History page" />
</div>

### 5. Batch bills (Batch SIMD)

Computes several bills in one ciphertext. The balance and history do not change.

<div align="center">
   <img src="docs/screenshots/batch-simd.png" width="720" alt="Batch page" />
</div>

---

## Server State

The server needs no manual database setup. It creates the file at `BLINDCART_DB` and applies the migrations in [`internal/store/migrations/`](internal/store/migrations/) at startup.

| Table | Content |
|:---|:---|
| `accounts` | `user_id`, `profile`, `format_version`, `params`, `public_key`, `relin_key`, `balance`, `created_at`, `updated_at` |
| `transactions` | `transaction_id`, `user_id`, `product_code`, `discount_code`, `metadata`, `bill`, `created_at` |

Keys and ciphertexts are binary BLOBs, and no sensitive value is stored in plaintext. To reset, stop the server and delete the database file with its `-wal` and `-shm` files. See [`docs/storage.md`](docs/storage.md).

The request log records the route pattern, status, duration, validated user ID, and byte counts, never the payload. These lines are from an Activate, a Topup, a Transact, and a lookup of an unknown user:

```text
INFO http request method=POST path=/api/v1/activate status=201 duration=100.730201ms user_id=alice request_bytes=6642494 response_bytes=1049095
INFO http request method=POST path=/api/v1/topup status=200 duration=48.149773ms user_id=alice request_bytes=1049075 response_bytes=1049077
INFO http request method=POST path=/api/v1/transact status=201 duration=139.461227ms user_id=alice request_bytes=2098181 response_bytes=699985
INFO http request method=GET path=/api/v1/balance/{user_id} status=404 duration=456.407µs user_id=nobody request_bytes=0 response_bytes=87
```

---

## REST API

Full reference: https://brii26.github.io/blindcart/, generated from [`docs/openapi.yaml`](docs/openapi.yaml) (server) and [`docs/openapi-client.yaml`](docs/openapi-client.yaml) (local client).

| Service | Method and path | Request | Success |
|:---|:---|:---|:---|
| Activate | `POST /api/v1/activate` | `format_version`, `user_id`, `params`, `public_key`, `relin_key`, `balance` | 201, `user_id`, `status`, `balance` |
| CheckBalance | `GET /api/v1/balance/{user_id}` | | 200, `user_id`, `balance` |
| Topup | `POST /api/v1/topup` | `user_id`, `amount` | 200, `user_id`, `balance` |
| Transact | `POST /api/v1/transact` | `user_id`, `product_code`, `discount_code`, `quantity`, `metadata` | 201, `transaction_id`, `bill`, `balance` |
| GetTransact | `GET /api/v1/transactions/{user_id}` | | 200, `user_id`, `transactions[]` |
| Batch (extra) | `POST /api/v1/bills/batch` | `user_id`, `items[]`, `quantities` | 200, `user_id`, `n`, `bills` |
| Catalog (extra) | `GET /api/v1/catalog` | | 200, `products[]`, `discounts[]` |
| Health (extra) | `GET /healthz` | | 200, `status` |

Binary fields are Lattigo serializations in standard Base64 with padding. They are shortened here:

```json
{"user_id":"alice","product_code":"P001","discount_code":"COMBO","quantity":"AXsiUGxhaW50ZXh0...","metadata":"AXsiUGxhaW50ZXh0..."}
```

```json
{"transaction_id":"3f1c2a9e-8d4b-4c77-9a51-0f6e2b7d1c34","bill":"AXsiUGxhaW50ZXh0...","balance":"AXsiUGxhaW50ZXh0..."}
```

Errors have one shape:

```json
{"error":{"code":"ACCOUNT_NOT_FOUND","message":"The account has not been activated."}}
```

An account that has not been activated is answered with **404**, not 400.

| Code | Status | Meaning |
|:---|:---:|:---|
| `INVALID_JSON` | 400 | Malformed JSON, unknown or missing field, wrong type or content type |
| `INVALID_FIELD` | 400 | A field value breaks its rule |
| `INVALID_BASE64` | 400 | Not standard Base64 |
| `INVALID_CIPHERTEXT` | 400 | A ciphertext cannot be loaded, or has the wrong level or scale |
| `INVALID_KEY` | 400 | A key cannot be loaded or does not match |
| `UNSUPPORTED_PARAMS` | 400 | The parameters are not an allowed profile |
| `UNSUPPORTED_FORMAT_VERSION` | 400 | The format version is not supported |
| `UNKNOWN_PRODUCT` | 400 | The product code is not in the catalog |
| `UNKNOWN_DISCOUNT` | 400 | The discount code is unknown or not valid for the product |
| `BATCH_TOO_LARGE` | 400 | The batch exceeds the capacity |
| `ACCOUNT_NOT_FOUND` | 404 | The account has not been activated |
| `ACCOUNT_EXISTS` | 409 | The user ID is already active |
| `PAYLOAD_TOO_LARGE` | 413 | The body exceeds 64 MiB (Activate) or 16 MiB (others) |
| `INTERNAL` | 500 | Unexpected error. The local client answers 502 if the server is unreachable. |

---

## Key Files

Each account has a folder in `BLINDCART_KEYS_DIR`, by default `~/.blindcart/keys/<user_id>/`.

| File | Content | Size on `P1` |
|:---|:---|---:|
| `account.json` | `user_id`, `profile`, `server_url`, `activated`, `format_version`, `lattigo_version` | under 1 KiB |
| `params.bin` | CKKS parameters | 255 B |
| `secret.key` | Secret key, mode `0600` | 524,336 B |
| `public.key` | Public key | 1,048,680 B |
| `relin.key` | Relinearization key | 3,146,080 B |
| `catalog.json` | Cached catalog | |

The current format version is `1`, and the files are read with Lattigo v6.2.0. `account.json` of an activated account:

```json
{
  "user_id": "alice",
  "profile": "P1",
  "server_url": "http://127.0.0.1:8080",
  "activated": true,
  "format_version": 1,
  "lattigo_version": "v6.2.0"
}
```

---

## Catalog and Test Data

| File | Content |
|:---|:---|
| [`data/catalog.json`](data/catalog.json) | 5 products with `id`, `code`, `name`, `price` |
| [`data/discounts.json`](data/discounts.json) | 5 discounts with `id`, `code`, `name`, `percent`, `fixed` |
| [`test/data/`](test/data/) | Inputs of the test scenarios |
| [`test/fixtures/`](test/fixtures/) | Keys and artifacts used by tests |

| Discount | Effect |
|:---|:---|
| (empty code) | No discount |
| `HEMAT10` | 10% |
| `POTONG500` | Minus 500 |
| `COMBO` | 10%, then minus 500 |
| `SETENGAH` | 50% |

A discount with a fixed cut does not apply to a product if one unit would get a negative bill. The full rules are in [`docs/catalog.md`](docs/catalog.md).

> **Warning:** the keys in [`test/fixtures/`](test/fixtures/) are public and for tests only. Never use them for real data, and never commit your own keys.

---

## Repeating the Tests

| Command | Content | Result |
|:---|:---|:---|
| `make test` | Unit and contract tests | stdout |
| `make lint` | `go vet`, GUI lint and format check | stdout |
| `make scenarios` | Scenarios U01 to U10 and the security observations | `results/scenarios/` (ignored by Git), [`results/confidentiality.md`](results/confidentiality.md) |
| `make accuracy` | Error of five transaction series on both profiles | [`results/accuracy/`](results/accuracy/) |
| `make bench` | Latency and artifact sizes, 30 runs | [`results/bench/`](results/bench/) |
| `make simd` | SIMD batch against one bill at a time | [`results/simd/`](results/simd/) |
| `make analyze` | Tables and charts from the raw data | [`results/analysis/`](results/analysis/) |

`make analyze` needs the Python packages first:

```sh
pip install -r scripts/analysis/requirements.txt
```

The manual check of key and session persistence (U02) is in [`test/README.md`](test/README.md).

---

## Project Structure

```
blindcart/
├── cmd/
│   ├── server/        server entry point
│   ├── client/        local client entry point
│   ├── bench/         accuracy, performance, and SIMD runs
│   └── fhelab/        CKKS experiments
├── internal/
│   ├── fhe/           CKKS keys, encryption, evaluation, serialization
│   ├── api/           server handlers
│   ├── client/        local client handlers and embedded GUI
│   ├── keystore/      key files per account
│   ├── store/         SQLite storage and migrations
│   ├── catalog/       products, discounts, ID mapping
│   ├── wire/          request and response types, strict decoding
│   └── config/        environment and profiles
├── web/               React GUI
├── config/            CKKS profiles
├── data/              catalog and discounts
├── test/              e2e scenarios, test data, fixtures
├── results/           test results, raw data, charts
├── scripts/           release packaging, API docs build, analysis
├── docs/              API definitions, design and security documents
└── .github/workflows/ test, release, docs
```

## Documentation

- API docs: https://brii26.github.io/blindcart/
- Demo video: https://www.youtube.com/watch?v=s-xxzQgric4
- CKKS design: [`docs/ckks.md`](docs/ckks.md)
- Security analysis: [`docs/security.md`](docs/security.md)
- Storage: [`docs/storage.md`](docs/storage.md)
- Catalog and discounts: [`docs/catalog.md`](docs/catalog.md)
- Contributing: [`CONTRIBUTING.md`](CONTRIBUTING.md)

## Attribution

blindcart is built on the [Lattigo](https://github.com/tuneinsight/lattigo) library (Apache License 2.0). The references below informed the design:

| Reference | Used in |
|:---|:---|
| [Lattigo v6.2.0 CKKS package documentation](https://pkg.go.dev/github.com/tuneinsight/lattigo/v6@v6.2.0/schemes/ckks) | `internal/fhe` |
| [Lattigo `SECURITY.md`](https://github.com/tuneinsight/lattigo/blob/v6.2.0/SECURITY.md) | [`docs/security.md`](docs/security.md) |
| [Homomorphic Encryption Standard v1.1](https://homomorphicencryption.org/wp-content/uploads/2024/08/Homomorphic-Encryption-Standard-v1.1.pdf) | `internal/config`, parameter limits |

---

## Authors

<div align="center">

| NIM | Name |
|:---:|:---|
| 13523126 | Brian Ricardo Tamin |
| 13523061 | Darrel Adinarya Sunanda |
| 13523147 | Frederiko Eldad Mugiyono |

</div>

---

<div align="center">
   <img width="100%" src="https://capsule-render.vercel.app/api?type=waving&height=120&color=0:0B2A5B,100:1F6FEB&section=footer" />
</div>
