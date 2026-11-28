package store

import (
	"context"
	"errors"
	"time"
)

var (
	ErrExists   = errors.New("store: account already exists")
	ErrNotFound = errors.New("store: account not found")
)

type Account struct {
	UserID        string
	Profile       string
	FormatVersion int
	Params        []byte
	PublicKey     []byte
	RelinKey      []byte
	Balance       []byte
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Transaction struct {
	ID           string
	UserID       string
	ProductCode  string
	DiscountCode string
	Metadata     []byte
	Bill         []byte
	CreatedAt    time.Time
}

type Store interface {
	CreateAccount(ctx context.Context, a Account) error
	GetAccount(ctx context.Context, userID string) (Account, error)
	UpdateBalance(ctx context.Context, userID string, balance []byte) error
	ApplyTransact(ctx context.Context, userID string, newBalance []byte, t Transaction) error
	ListTransactions(ctx context.Context, userID string) ([]Transaction, error)
	WithAccountLock(userID string, fn func() error) error
}
