package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const (
	DefaultPath = "data/blindcart.db"
	pathEnv     = "BLINDCART_DB"
	timeLayout  = "2006-01-02T15:04:05.000000000Z07:00"
)

type SQLite struct {
	db    *sql.DB
	locks sync.Map
}

var _ Store = (*SQLite)(nil)

func PathFromEnv() string {
	if p := os.Getenv(pathEnv); p != "" {
		return p
	}
	return DefaultPath
}

func Open(ctx context.Context, path string) (*SQLite, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("store: create directory: %w", err)
	}
	dsn, err := dataSource(path)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open: %w", err)
	}
	if err := migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &SQLite{db: db}, nil
}

func dataSource(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("store: resolve path: %w", err)
	}
	abs = filepath.ToSlash(abs)
	if !strings.HasPrefix(abs, "/") {
		abs = "/" + abs
	}
	query := url.Values{
		"_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "foreign_keys(1)"},
		"_txlock": {"immediate"},
	}
	u := url.URL{Scheme: "file", Path: abs, RawQuery: query.Encode()}
	return u.String(), nil
}

func (s *SQLite) Close() error {
	return s.db.Close()
}

func (s *SQLite) CreateAccount(ctx context.Context, a Account) error {
	now := time.Now()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO accounts (user_id, profile, format_version, params, public_key, relin_key, balance, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id) DO NOTHING`,
		a.UserID, a.Profile, a.FormatVersion, a.Params, a.PublicKey, a.RelinKey, a.Balance,
		formatTime(now), formatTime(now))
	if err != nil {
		return fmt.Errorf("store: create account: %w", err)
	}
	return requireRow(res, ErrExists)
}

func (s *SQLite) GetAccount(ctx context.Context, userID string) (Account, error) {
	var a Account
	var created, updated string
	err := s.db.QueryRowContext(ctx, `
		SELECT user_id, profile, format_version, params, public_key, relin_key, balance, created_at, updated_at
		FROM accounts WHERE user_id = ?`, userID).
		Scan(&a.UserID, &a.Profile, &a.FormatVersion, &a.Params, &a.PublicKey, &a.RelinKey, &a.Balance, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("store: get account: %w", err)
	}
	if a.CreatedAt, err = time.Parse(timeLayout, created); err != nil {
		return Account{}, fmt.Errorf("store: parse created_at: %w", err)
	}
	if a.UpdatedAt, err = time.Parse(timeLayout, updated); err != nil {
		return Account{}, fmt.Errorf("store: parse updated_at: %w", err)
	}
	return a, nil
}

func (s *SQLite) UpdateBalance(ctx context.Context, userID string, balance []byte) error {
	return updateBalance(ctx, s.db, userID, balance, time.Now())
}

// ApplyTransact stores the new balance and the history record, or neither.
func (s *SQLite) ApplyTransact(ctx context.Context, userID string, newBalance []byte, t Transaction) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now()
	}
	if err := updateBalance(ctx, tx, userID, newBalance, t.CreatedAt); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO transactions (transaction_id, user_id, product_code, discount_code, metadata, bill, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.ID, userID, t.ProductCode, t.DiscountCode, t.Metadata, t.Bill, formatTime(t.CreatedAt))
	if err != nil {
		return fmt.Errorf("store: insert transaction: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit: %w", err)
	}
	return nil
}

func (s *SQLite) ListTransactions(ctx context.Context, userID string) ([]Transaction, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT transaction_id, user_id, product_code, discount_code, metadata, bill, created_at
		FROM transactions WHERE user_id = ? ORDER BY created_at, rowid`, userID)
	if err != nil {
		return nil, fmt.Errorf("store: list transactions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	list := []Transaction{}
	for rows.Next() {
		var t Transaction
		var created string
		if err := rows.Scan(&t.ID, &t.UserID, &t.ProductCode, &t.DiscountCode, &t.Metadata, &t.Bill, &created); err != nil {
			return nil, fmt.Errorf("store: scan transaction: %w", err)
		}
		if t.CreatedAt, err = time.Parse(timeLayout, created); err != nil {
			return nil, fmt.Errorf("store: parse created_at: %w", err)
		}
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list transactions: %w", err)
	}
	return list, nil
}

// WithAccountLock serializes read-evaluate-write sequences on one account within this process.
func (s *SQLite) WithAccountLock(userID string, fn func() error) error {
	v, _ := s.locks.LoadOrStore(userID, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	return fn()
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func updateBalance(ctx context.Context, db execer, userID string, balance []byte, at time.Time) error {
	res, err := db.ExecContext(ctx, `UPDATE accounts SET balance = ?, updated_at = ? WHERE user_id = ?`,
		balance, formatTime(at), userID)
	if err != nil {
		return fmt.Errorf("store: update balance: %w", err)
	}
	return requireRow(res, ErrNotFound)
}

func requireRow(res sql.Result, missing error) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: rows affected: %w", err)
	}
	if n == 0 {
		return missing
	}
	return nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(timeLayout)
}
