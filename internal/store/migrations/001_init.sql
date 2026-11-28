CREATE TABLE accounts (
  user_id        TEXT PRIMARY KEY,
  profile        TEXT NOT NULL,
  format_version INTEGER NOT NULL,
  params         BLOB NOT NULL,
  public_key     BLOB NOT NULL,
  relin_key      BLOB NOT NULL,
  balance        BLOB NOT NULL,
  created_at     TEXT NOT NULL,
  updated_at     TEXT NOT NULL
);

CREATE TABLE transactions (
  transaction_id TEXT PRIMARY KEY,
  user_id        TEXT NOT NULL REFERENCES accounts(user_id),
  product_code   TEXT NOT NULL,
  discount_code  TEXT NOT NULL,
  metadata       BLOB NOT NULL,
  bill           BLOB NOT NULL,
  created_at     TEXT NOT NULL
);

CREATE INDEX idx_tx_user ON transactions(user_id, created_at);
