# CKKS Cryptosystem Design & Implementation

## 1. Library

- **Library**: Lattigo `v6.2.0` (`github.com/tuneinsight/lattigo/v6`, pinned in `go.mod`)
- **Repository**: <https://github.com/tuneinsight/lattigo>
- **Documentation**: <https://pkg.go.dev/github.com/tuneinsight/lattigo/v6>
- **License**: Apache License 2.0
- **Rationale**: Pure Go (`CGO_ENABLED=0` cross-compilation supported), native RNS-CKKS with built-in NTT, explicit level/scale control (`MulNew`, `RelinearizeNew`, `Rescale`, `DropLevelNew`), and binary serialization (`MarshalBinary` / `ReadFrom`).

## 2. Number Theoretic Transform (NTT)

Lattigo executes CKKS polynomial operations in the NTT domain by default (`params.NTTFlag() == true`). We do not disable NTT. Both parameter construction (`internal/config/profiles.go`) and binary unmarshaling (`internal/fhe/serial.go`) enforce standard ring type (`ring.Standard`), `params.NTTFlag() == true`, and `ct.IsNTT == true`.

## 3. Parameter Profiles (`config/profiles.yaml`)

Profiles are externalized from application logic in `config/profiles.yaml` and selectable via `BLINDCART_PROFILE` (default `P1`) or `BLINDCART_PROFILES_FILE`.

| Parameter | Profile `P1` (default) | Profile `P2` | Effect |
| --- | --- | --- | --- |
| `log_n` (`N`) | `14` (`16384`) | `15` (`32768`) | Ring degree; sets slot count `N/2` and security budget |
| `MaxSlots()` | `8192` | `16384` | Maximum packed real values per ciphertext |
| `log_q` (per prime) | `[60, 42, 42]` | `[60, 42, 42, 42]` | RNS modulus chain (`q_0` + rescale primes) |
| `log_p` (per prime) | `[60]` | `[60, 60]` | Auxiliary primes for key-switching (`RLK`) |
| `LogQP()` | `204.0000` | `306.0000` | Total modulus bit-length `log2(Q·P)` |
| HE Std v1.1 128-bit max `LogQP` | `438` | `881` | Upper bound for 128-bit classical security (uniform ternary) |
| `log_default_scale` (`Δ`) | `36` (`2^36`) | `36` (`2^36`) | Fractional precision (~36 bits before noise) |
| `MaxLevel()` (mult depth) | `2` | `3` | Rescalable `ct × ct` depth without bootstrapping |
| `max_abs_value` | `8000000` | `8000000` | Max supported plaintext magnitude (`|x|`) |

- **Precision vs. headroom**: `log_q[0] = 60 >= 36 + ceil(log2(8000000)) + 1 = 60` prevents modulus overflow at level `0`.
- **Latency & artifact size**: `P2` doubles `N` (`16384 -> 32768`) and adds a level and auxiliary prime, increasing key/ciphertext size and evaluation latency in exchange for one extra multiplicative level (`MaxLevel = 3`).

## 4. Security Guards (`internal/config`, `internal/fhe`)

- **Lattigo defaults preserved**: `Profile.Literal()` does not override `Xs` or `Xe`, keeping Lattigo's default secret/error distributions and `ring.Standard`.
- **Startup validation (`Profile.Params`, `LoadProfiles`)**: enforces `log_n` in `[14, 16]`, `LogQP()` within HE Standard v1.1 128-bit classical limits (`<= 438` for `log_n=14`, `<= 881` for `log_n=15,16`), `MaxLevel() >= 2`, `Q[0]` headroom for `max_abs_value`, and catalog prices `<= max_abs_value` (`cmd/server/startup.go`).
- **Server profile whitelist (`internal/fhe/servercrypto.go`)**: `ValidateActivation` and every evaluation call require the client's `params` to match a loaded profile via `ckks.Parameters.Equal`.

## 5. Lattigo API Mapping (`internal/fhe`)

| Blindcart Wrapper (`internal/fhe`) | Lattigo v6 API | Notes |
| --- | --- | --- |
| `GenerateKeys` (`keys.go`) | `rlwe.NewKeyGenerator`, `GenKeyPairNew`, `GenRelinearizationKeyNew` | Uses Lattigo CSPRNG; `PublicKeySet` omits `SK` |
| `EncryptAt` (`codec.go`) | `ckks.NewEncoder`, `ckks.NewPlaintext`, `Encoder.Encode`, `rlwe.NewEncryptor.EncryptNew` | Always public-key encryption (`pk`); validates `NaN`/`Inf`/`MaxAbsValue` |
| `DecryptVector` (`codec.go`) | `rlwe.NewDecryptor.DecryptNew`, `ckks.Encoder.Decode` | Client-only (`sk`); returns raw unrounded `float64` |
| `Evaluator.Mul` (`eval.go`) | `ckks.Evaluator.MulNew` | Produces degree-`2` ciphertext (no auto-relinearization) |
| `Evaluator.Relinearize` (`eval.go`) | `ckks.Evaluator.RelinearizeNew` | Reduces degree `2 -> 1` using `RLK` |
| `Evaluator.Rescale` (`eval.go`) | `ckks.Evaluator.Rescale` | Divides ciphertext & scale by `Q[level]`; rejects level `0` |
| `Evaluator.AlignLevel` (`eval.go`) | `ckks.Evaluator.DropLevelNew` | Modulus switching without modifying input in place |
| `Evaluator.Add` / `Sub` (`eval.go`) | `ckks.Evaluator.AddNew` / `SubNew` | Aligns to `min` level, then rejects unequal scales |

## 6. Level & Scale Behavior (Algorithm 1 & Lattigo Findings)

### Algorithm 1 Trace (`EvalTransact`, `t = (p · q · (1 - d)) - k`, `b' = b - t`)

Let `L = params.MaxLevel()` (`L = 2` on `P1`, `L = 3` on `P2`) and `Δ = 2^36`. Because `Q[l] ≈ 2^42` differs from `Δ = 2^36`, multiplying two `Δ`-scaled ciphertexts and rescaling by `Q[l]` would drop the scale to `Δ² / Q[l] ≈ 2^30`. To keep the scale **exact**, the server encrypts `p` at level `L` with scale `q_L = params.Q()[L]` and `(1 - d)` at level `L - 1` with scale `q_{L-1} = params.Q()[L-1]` (`ScaleForExactRescale`):

| Step | Expression | Level (`P1` / `P2`) | `log2(Scale)` |
| --- | --- | --- | --- |
| 1 | `c_p = Enc_pk(p)` | `L` (`2` / `3`) | `log2(q_L) ≈ 42` |
| 2 | `c_q` (client quantity) | `L` (`2` / `3`) | `36.0000` |
| 3 | `c_d = Enc_pk(1 - d)` | `L - 1` (`1` / `2`) | `log2(q_{L-1}) ≈ 42` |
| 4 | `c_u = Rescale(Relin(c_p ⊗ c_q))` | `L - 1` (`1` / `2`) | `36.0000` (`Δ`) |
| 5 | `c_v = Rescale(Relin(c_u ⊗ c_d))` | `L - 2` (`0` / `1`) | `36.0000` (`Δ`) |
| 6 | `c_k = Enc_pk(k)` | `L - 2` (`0` / `1`) | `36.0000` (`Δ`) |
| 7 | `c_t = c_v ⊖ c_k` | `L - 2` (`0` / `1`) | `36.0000` (`Δ`) |
| 8 | `c_b_aligned = AlignLevel(c_b, L - 2)` | `L - 2` (`0` / `1`) | `36.0000` (`Δ`) |
| 9 | `c_b' = c_b_aligned ⊖ c_t` | `L - 2` (`0` / `1`) | `36.0000` (`Δ`) |

- **Why balance stays at `L - 2`**: On the first transaction, `c_b` is dropped from `L` to `L - 2` before subtracting `c_t`. Every subsequent `EvalTopup` (`Add`) and `EvalTransact` (`AlignLevel` + `Sub`) only performs additive updates on `c_b`, so `c_b` stays at level `L - 2` indefinitely across chained transactions and topups (verified for 50 consecutive operations in `internal/fhe/transact_test.go`).

### Observed Lattigo v6 Behaviors (`#7`)

- **No automatic `MulRelin`**: `Evaluator.MulNew` outputs a degree-`2` ciphertext; `RelinearizeNew` must be invoked explicitly before `Rescale`.
- **`Add` / `Sub` across different levels**: Lattigo automatically reduces the higher-level operand to `min(level_a, level_b)` (`InitOutputBinaryOp`).
- **`Add` / `Sub` across different scales**: Lattigo's `evaluateInPlace` silently multiplies the smaller-scale operand by the integer `floor(maxScale / minScale)` (or skips scaling if `floor(...) == 0`), introducing subtle approximation errors. Our `Evaluator.Add` / `Evaluator.Sub` aligns levels first and strictly rejects unequal scales with `ErrScaleMismatch`.
- **`Rescale` at level `0`**: Lattigo returns `"cannot Rescale: input Ciphertext level is too low"` without panicking; our `Evaluator.Rescale` checks `ct.Level() < params.LevelsConsumedPerRescaling()` up front and returns `ErrLevelTooLow`.

## 7. Serialization & Keystore Format (`internal/fhe/serial.go`, `internal/wire/base64.go`)

- **Binary & wire format**: Keys and ciphertexts serialize via Lattigo binary encoding (`MarshalBinary` / `ReadFrom`), parameters serialize via `ckks.Parameters` binary/JSON format. Over HTTP JSON, binary artifacts use canonical standard Base64 with `=` padding (RFC 4648), enforced by `wire.DecodeB64Strict` (rejects empty strings, whitespace, `\r`/`\n`, URL-safe alphabet, and non-canonical encodings).
- **Versioning**: `FormatVersion = 1` (`internal/wire/api.go`, `internal/fhe/serial.go`), recorded in `ActivateRequest.format_version` and keystore `account.json` alongside `lattigo_version` (`v6.2.0` from build metadata) so persisted accounts remain readable after restarts.
- **Unmarshaling & context hardening (`internal/fhe/serial.go`)**:
  - `safeReader` + exact `BinarySize()` and trailing-byte checks guard `ReadFrom` against Lattigo `v6.2.0`'s `buffer.ReadUint64Slice` EOF infinite-recursion stack overflow on truncated inputs, alongside panic `recover()`.
  - `UnmarshalSK`/`UnmarshalPK`/`UnmarshalRLK` verify `LevelQ()`, `LevelP()`, and ring degree `N()` against `params`.
  - `UnmarshalCT` (`CTCheck`) verifies `ct.MetaData != nil`, `ct.IsNTT`, `N()`, `Degree == 1`, expected level (e.g., `MaxLevel` on fresh client inputs), and `Scale == DefaultScale()`.
- **Keystore files per account**: `account.json`, `params.bin`, `secret.key` (`0600`), `public.key`, `relin.key` (and cached `catalog.json`).

## 8. Metadata Mapping (`internal/catalog`)

- **Slot layout**: Transaction metadata encrypts the 3-element vector `[product_id, quantity, discount_id]` in slots `0..2` (remaining slots zero-padded).
- **ID mapping**: `data/catalog.json` maps products to positive integer IDs (`id >= 1`) and `data/discounts.json` maps discounts to non-negative integer IDs (`id = 0` is reserved for no discount). IDs are never reused so stored transaction history remains unambiguous.
- **Approximate ID recovery**: `catalog.RecoverID(x)` accepts `round(x)` only if `|x - round(x)| <= 0.01` (`catalog.IDTolerance`) and `round(x) >= 0`; values outside tolerance are reported as invalid instead of silently rounded.
