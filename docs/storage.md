# Storage

The server stores its data in one SQLite file (driver `modernc.org/sqlite`, no CGO).

| Setting | Value |
| --- | --- |
| Path | `BLINDCART_DB`, default `data/blindcart.db` |
| Pragmas | `journal_mode=WAL`, `foreign_keys=ON`, `busy_timeout=5000` |
| Schema | `internal/store/migrations/` |

## Initialization

No manual step. The server creates the file and applies pending migrations on start. `schema_version` records what has run.

To reset, stop the server and delete the database file together with its `-wal` and `-shm` files.

## Tables

| Table | Content |
| --- | --- |
| `accounts` | user ID, profile, format version, parameters, public key, relinearization key, balance ciphertext |
| `transactions` | transaction ID, user ID, product code, discount code, metadata ciphertext, bill ciphertext, time |

Keys and ciphertexts are binary BLOBs. No sensitive value is stored in plaintext.
