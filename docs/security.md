# Security Analysis

This document explains what blindcart protects, from whom, and the evidence for each claim. Test results point to files under [`results/`](../results). Statements without a test reference come from reading the code or from the named source. Anything that was not tried is marked **not tested**.

| Section | Owner |
| --- | --- |
| 1 Threat model, 3 Confidentiality from the server, 4 Metadata, 7 Integrity, 8 Replay and rollback, 9 Format validation | Brian |
| 2 Effect of parameters, 6 Approximation limits | Frederiko |
| 5 Secret key risks | Darrel |
| 10 Recommendations | Everyone |

## Evidence

| ID | Content | File |
| --- | --- | --- |
| U03 | Isolation between users | [`results/security/U03.json`](../results/security/U03.json) |
| U06 | Insufficient balance | [`results/security/U06.json`](../results/security/U06.json) |
| U07 | Multiplicative depth limit | [`results/security/U07.json`](../results/security/U07.json) |
| U08 | Invalid payloads and ciphertexts | [`results/security/U08.json`](../results/security/U08.json) |
| U09 | Relinearization key from another key pair | [`results/security/U09.json`](../results/security/U09.json) |
| SEC | Replay, rollback, dishonest client, foreign origin | [`results/security/SEC.json`](../results/security/SEC.json) |
| Audit | Confidentiality boundary | [`results/confidentiality.md`](../results/confidentiality.md) |
| Accuracy | Error over 5 transaction series | [`results/accuracy/summary.csv`](../results/accuracy/summary.csv) |
| Performance | Latency and artifact sizes | [`results/analysis/perf_table.md`](../results/analysis/perf_table.md), [`results/analysis/size_table.md`](../results/analysis/size_table.md) |

The scenario reports are regenerated with the commands below. They are written to `results/scenarios/`, and the copies cited here are in `results/security/`. Random values, such as the result of decrypting with the wrong key, differ on every run.

```bash
go test -count=1 -tags e2e ./test/e2e/...
```

```bash
go run ./cmd/fhelab wrong-rlk
```

```bash
go run ./cmd/fhelab depth
```

## 1. Threat model

The server is assumed to be **honest-but-curious**: it computes correctly, but may try to learn about users from what it receives.

```mermaid
flowchart LR
  subgraph DEV["User device (trusted)"]
    GUI["Web GUI"]
    CLI["Local client<br/>secret.key, encrypt, decrypt"]
    GUI --> CLI
  end

  subgraph SRV["Server (honest-but-curious)"]
    API["REST API<br/>evaluates ciphertexts"]
    DB[("SQLite<br/>public keys and ciphertexts")]
    API --> DB
  end

  CLI -- "params, public key, relinearization key,<br/>ciphertexts, product and discount codes" --> API
  API -- "ciphertexts" --> CLI
```

| Property | Protected? | Notes |
| --- | --- | --- |
| Confidentiality of balance, topup amount, quantity, bill, metadata | Yes, by CKKS | The server only sees ciphertexts (Audit) |
| Sender authentication | No | The server asks for no proof of identity, a `user_id` is enough |
| Ciphertext integrity | No | U03, U08, SEC |
| Correctness of the server's computation | No | The client cannot prove that the server computed correctly |
| Data freshness (anti replay and rollback) | No | SEC |
| Confidentiality of metadata (product, discount, time) | No | See section 4 |
| Availability | Out of scope | No request rate limit |

Because the server does not authenticate the sender, anyone who can reach it and knows a `user_id` can fetch that account's ciphertexts and send a Topup. The server runs without TLS. Its default address is `127.0.0.1:8080`, but it can be changed to a network address. Use beyond a single machine requires TLS and authentication.

## 2. Effect of parameters

| Parameter | P1 | P2 |
| --- | --- | --- |
| Polynomial degree `N` | 16384 | 32768 |
| `log_q` | 60, 42, 42 | 60, 42, 42, 42 |
| `log_p` | 60 | 60, 60 |
| `log(QP)` | 204 | 306 |
| `log(QP)` limit for 128 bit | 438 | 881 |
| Scale `Δ` | 2^36 | 2^36 |
| Multiplicative depth | 2 | 3 |

The 128 bit classical limits come from the *Homomorphic Encryption Standard* v1.1 (Albrecht et al.) for ternary keys:

| `N` | 4096 | 8192 | 16384 | 32768 |
| --- | --- | --- | --- | --- |
| Maximum `log(QP)` | 109 | 218 | 438 | 881 |

The secret key distribution (ternary) and the error distribution (Gaussian, σ = 3.2) are Lattigo's defaults. Security rests on the hardness of **Ring Learning With Errors (RLWE)**: for a fixed `N`, a larger `QP` lowers security, and a larger `N` raises it. Both profiles are far below the limit. No *lattice estimator* run has been done (**not tested**).

**Latency (median of 30 runs) and size**

Measured on an Intel Core i5-10500T, Linux, Go 1.27.4, Lattigo v6.2.0 ([`results/bench/env.json`](../results/bench/env.json)).

| Metric | P1 | P2 |
| --- | --- | --- |
| Key generation | 19.5 ms | 46.0 ms |
| Transact evaluation on the server | 35.7 ms | 95.1 ms |
| Transact end-to-end | 117.1 ms | 338.4 ms |
| Topup end-to-end | 63.8 ms | 155.1 ms |
| Public key | 1,024 KiB | 3,072 KiB |
| Relinearization key | 3,072 KiB | 6,144 KiB |
| Fresh ciphertext | 768 KiB | 2,048 KiB |
| Bill ciphertext | 256 KiB | 1,024 KiB |
| Transact request (JSON) | 2,049 KiB | 5,462 KiB |

**Precision (largest absolute error)**

| Series | P1 | P2 |
| --- | --- | --- |
| S1 | 8.4×10⁻⁸ | 1.4×10⁻⁷ |
| S2 | 1.4×10⁻⁷ | 8.4×10⁻⁷ |
| S3 | 0.0021 | 0.0043 |
| S4 | 0.0200 | 0.0851 |
| S5 | 0.0079 | 0.0089 |

Observed effects:

- **Polynomial degree.** Doubling `N` raises latency and size by about 2 to 4 times. In our data P2 is not more precise than P1. CKKS noise does tend to grow with `N`, but the cause of this difference was **not tested** separately.
- **Modulus chain.** It sets the multiplicative depth. U07: P1 can rescale twice and fails on the third, P2 three times and fails on the fourth. Without rescaling the scale keeps growing until the result breaks (P1 at step 4, P2 at step 5).
- **Scale.** A larger scale adds precision but needs larger primes, so `log(QP)` grows. Both profiles use the same `Δ`, so the effect of the scale was **not tested** empirically.

## 3. Why the server cannot read the values

The server only stores the parameters, public key, relinearization key, and ciphertexts. None of them can decrypt. Recovering the secret key or a ciphertext's content from these artifacts means breaking RLWE. The relinearization key is derived from the secret key and encrypted under that same key, so its security also rests on the *circular security* assumption.

Evidence from the Audit:

- 18 request and response pairs, the database, the server files, and 19 log lines were inspected. No sensitive value in plaintext and no fragment of `secret.key` was found.
- The server has no route that accepts a ciphertext and returns a plaintext.

The limit: CKKS in Lattigo only guarantees **IND-CPA** security, which is against a passive adversary. If CKKS decryption results are given back to the adversary, the secret key can be recovered (the Li and Micciancio attack, discussed in Lattigo's `SECURITY.md`). For that reason the `decrypted_raw` value must not be sent to the server. The application does not send it, but it also does **not** add *noise flooding*.

## 4. Metadata that stays visible

| Visible to the server | Source |
| --- | --- |
| `user_id` | Every request |
| `product_code`, `discount_code` | Transact and batch |
| Base price and discount rules | The server's own catalog |
| `transaction_id`, time, number of transactions | Database |
| Time and frequency of topups and balance checks | Received requests |
| Number of items in a batch | Batch request |
| Parameter profile | `params` at Activate and the ciphertext size |
| Message size | Audit example for P1: Transact sends 2,098,188 bytes |

What the server can infer:

- The product and discount are known, so the unit price after discount is known. Only the quantity, bill, and balance are unknown.
- Shopping times and discount habits can be mapped per `user_id`.
- Topup frequency is visible, although the amounts are not.
- Ciphertext size is fixed per profile, so it leaks no value, but it shows which profile is in use.

Encrypting the product ID inside `metadata` does not hide it from the server, because the same product code is also sent in the clear to look up the price.

## 5. Secret key risks

**Mitigations in place**

| Mitigation | Evidence |
| --- | --- |
| `secret.key` is stored with mode `0600`, the account folder with `0700` | `internal/keystore` |
| The local client refuses non-loopback addresses | `internal/client/net.go` |
| The server API contract has no secret key field | `internal/wire` |
| No trace of `secret.key` in traffic, database, or log | Audit |
| Keys are serialized separately, so `params`, `pk`, and `rk` do not contain `sk` | `internal/fhe/serial.go` |
| The server only accepts parameters from the profile list | U08 case A15 |
| A profile beyond the `log(QP)` limit is rejected at startup | `TestRejectInvalidProfiles` |
| `*.key` is ignored by Git, except test keys | `.gitignore` |

**Remaining risks**

- **The local client does not check `Host` or `Origin`, and has no authentication.** In SEC, a request with a foreign `Host` and `Origin` still received the content of `secret.key` (524,336 bytes on P1, 1,572,928 bytes on P2). An import with a foreign `Origin` and `overwrite=true` was also accepted (201) and replaced the account's keys. The response carried no `Access-Control-Allow-Origin` header. This test used a custom HTTP client. Whether a particular browser can be used to exploit it is **not tested**.
- The export endpoint gives `secret.key` to any process on the machine that can reach the client port, so the `0600` file mode does not protect against this path.
- `secret.key` is not encrypted with a password. Anyone who copies the file can decrypt all of the account's data.
- File permission behaviour on Windows is **not tested**.
- The keys in `test/fixtures/` are public and only for testing.

**Sending a context that contains the secret key.** Some libraries bundle every key into one context object, so it can be sent by accident. Lattigo keeps them separate, and the client only sends `params`, `pk`, `rk`, and ciphertexts.

**Parameters outside the recommendations.** Lattigo leaves the choice of secure parameters to the developer. Parameters that are too weak make RLWE breakable and expose all data. That is why the application checks `log(QP)` itself.

## 6. Approximation limits

**Money values.** CKKS returns approximate values. The bound used by the tests is `max(0.01, 10⁻⁶ × |reference|)`.

- In S4, 9 balances in each profile differ by more than 0.01, with a largest error of 0.085 (P2). The difference appears after transactions worth millions and carries into later balances.
- The display rounds to 2 decimals. Compared with the reference, 78 of 160 balances on P1 and 41 of 160 on P2 differ in the cents (computed from the `ref_balance` and `dec_balance_raw` columns in `results/accuracy/`).
- The client's negative balance threshold is -0.01, smaller than the largest error measured. Behaviour for a balance of exactly zero after large transactions is **not tested**.
- CKKS is therefore unsuitable as the only record of money that has to be exact.

**Numeric IDs.** Product ID, quantity, and discount ID are recovered by rounding, and accepted only if `|x − round(x)| ≤ 0.01`. A value outside the tolerance is shown as invalid. The server never computes on `metadata`, so it only carries encryption noise. The `metadata` error was not measured on its own.

**Value limits.** The client limits every input to `max_abs_value` 8,000,000. The server cannot check a summed balance because it is encrypted. The upper limit of a cumulative balance is **not tested**.

**A sufficient balance is not guaranteed.** The server cannot compare the balance with the bill, because comparison is not a basic CKKS operation and its polynomial approximation needs far more depth. U06: a topup of 10,000 followed by a purchase of 25,000 is still accepted, the balance becomes about -15,000, and the client only flags it as negative after decryption.

## 7. Confidentiality and integrity

Confidentiality means the server cannot read a value. Integrity means a change to a value can be detected. CKKS only gives the first. Ciphertexts are designed to be changed through arithmetic, and carry no authentication tag.

| Attempt | Result | Evidence |
| --- | --- | --- |
| Change 4 bytes of a topup ciphertext | Accepted (200), the balance becomes about 1.1×10³⁴ | U08 part B |
| Send an old balance ciphertext as the topup amount | Accepted, a balance of 100,000 becomes 200,000 | U08 part B |
| Topup with a ciphertext from another account's public key | Accepted (200), the balance is destroyed | U03 step 7 |
| Decrypt a balance with another account's secret key | No error, returns random numbers | U03 |
| Evaluate with a relinearization key from another pair | No error, the bill is destroyed (reference 22,000) | U09 |
| Quantity `-2`, metadata states 5 | Accepted (201), the balance rises by 25,000, history shows 5 | SEC |
| Quantity `0` with `POTONG500` | Accepted (201), the balance rises by 500 | SEC |

Conclusions:

- The **server** can change or swap ciphertexts without CKKS detecting it. The client decrypts whatever loads with the account's parameters. A byte change yields an obviously wrong number, but a swap with another valid ciphertext of the same account yields a number that looks reasonable.
- The **server** cannot prove that a relinearization key belongs to the same key pair as the public key. A key from another profile is rejected on load because its size differs (U09).
- A **malicious client** can send a negative or zero quantity and metadata that does not match. The quantity limit of 1 to 1000 is only checked in the local client, which can be bypassed by calling the server directly.

## 8. Replay and rollback

**This design does not resist replay or rollback.**

| Attack | Method | Result |
| --- | --- | --- |
| Topup replay | The exact same request is sent twice | Both 200, the balance is 2,000 although 1,000 was intended (SEC) |
| Balance rollback | The server restores the balance ciphertext from before a purchase | The client shows 100,000 instead of 75,000 with no warning, while history still lists 1 transaction (SEC) |

Transact replay is **not tested**, but its contract is the same: there is no request identifier. Activating an existing `user_id` again is rejected with 409.

Additional information needed:

- A unique **request ID or nonce**, stored by the server, so that the same request is rejected.
- A **per account sequence number** that increases on every balance change, so that an old order is rejected.
- **Trusted state on the client**, such as a hash of the last balance ciphertext, the last sequence number, and the history length. This is what is needed to detect a rollback by the server.
- A **signature or MAC outside CKKS** over the request with its nonce and sequence number.

Nonces and signatures checked by the server protect against third parties, but not against the server itself. Against the server, the client has to keep and check its own state. That state can detect that an old balance was restored, but does not prove that the server computed correctly.

## 9. Format validation and tamper detection

**What the server checks:** strict JSON, standard Base64, parameters including the allowed profiles, object size and structure, ciphertext degree, polynomial degree, level, and scale.

U08 part A: 18 broken payload cases are rejected (17 with 400, 1 with 413), and the database is unchanged in every case.

**What it does not check:** who made a ciphertext, with which key, the value inside, and whether it was ever modified.

A well formed ciphertext is accepted even if its content was manipulated (U08 part B, U03). Passing format validation only means the object can be processed, not that it is genuine.

## 10. Recommendations

| Priority | Recommendation | Addresses |
| --- | --- | --- |
| 1 | The local client checks `Host` and `Origin`, and uses a session token | Section 5 |
| 2 | TLS and user authentication on the server | Section 1 |
| 3 | Request IDs, sequence numbers, and trusted state on the client | Section 8 |
| 4 | Signatures over requests, and integrity checks on stored data | Section 7 |
| 5 | Password encryption of `secret.key` | Section 5 |
| 6 | Zero-knowledge range proofs for the quantity, or a check by a trusted party | Section 7 |
| 7 | Exact money records, for example BFV or BGV for values in cents | Section 6 |
| 8 | Client side verification of the relinearization key with one test multiplication on import | Section 7 |
| 9 | Parameter verification with a *lattice estimator* | Section 2 |
