package store

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
)

var ctx = context.Background()

func openTest(t *testing.T, path string) *SQLite {
	t.Helper()
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func testPath(t *testing.T) string {
	return filepath.Join(t.TempDir(), "dir with space?#%", "test.db")
}

func account(id string) Account {
	return Account{
		UserID: id, Profile: "P1", FormatVersion: 1,
		Params: []byte("params"), PublicKey: []byte("pk"), RelinKey: []byte("rk"), Balance: []byte("0"),
	}
}

func mustCreate(t *testing.T, s *SQLite, id string) {
	t.Helper()
	if err := s.CreateAccount(ctx, account(id)); err != nil {
		t.Fatalf("create: %v", err)
	}
}

func balanceOf(t *testing.T, s *SQLite, id string) []byte {
	t.Helper()
	a, err := s.GetAccount(ctx, id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	return a.Balance
}

func transaction(id string) Transaction {
	return Transaction{ID: id, ProductCode: "P001", DiscountCode: "COMBO", Metadata: []byte("m"), Bill: []byte("b")}
}

func TestDataSurvivesReopen(t *testing.T) {
	path := testPath(t)
	s := openTest(t, path)
	mustCreate(t, s, "alice")
	if err := s.UpdateBalance(ctx, "alice", []byte{0, 1, 2}); err != nil {
		t.Fatalf("update: %v", err)
	}
	for _, id := range []string{"t1", "t2", "t3"} {
		if err := s.ApplyTransact(ctx, "alice", []byte(id), transaction(id)); err != nil {
			t.Fatalf("apply %s: %v", id, err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	s = openTest(t, path)
	a, err := s.GetAccount(ctx, "alice")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !bytes.Equal(a.Balance, []byte("t3")) || !bytes.Equal(a.PublicKey, []byte("pk")) {
		t.Fatalf("unexpected account: %+v", a)
	}
	list, err := s.ListTransactions(ctx, "alice")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 3 || list[0].ID != "t1" || list[2].ID != "t3" || list[0].UserID != "alice" {
		t.Fatalf("unexpected history: %+v", list)
	}
}

func TestCreateExistingAccountKeepsOldRow(t *testing.T) {
	s := openTest(t, testPath(t))
	mustCreate(t, s, "alice")
	other := account("alice")
	other.PublicKey = []byte("attacker")

	if err := s.CreateAccount(ctx, other); !errors.Is(err, ErrExists) {
		t.Fatalf("err = %v, want ErrExists", err)
	}
	a, err := s.GetAccount(ctx, "alice")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !bytes.Equal(a.PublicKey, []byte("pk")) {
		t.Fatalf("public key was overwritten: %q", a.PublicKey)
	}
}

func TestUnknownAccount(t *testing.T) {
	s := openTest(t, testPath(t))

	if _, err := s.GetAccount(ctx, "ghost"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get err = %v", err)
	}
	if err := s.UpdateBalance(ctx, "ghost", []byte("x")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update err = %v", err)
	}
	if err := s.ApplyTransact(ctx, "ghost", []byte("x"), transaction("t1")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("apply err = %v", err)
	}
	list, err := s.ListTransactions(ctx, "ghost")
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("list = %v, %v, want empty non-nil", list, err)
	}
}

func TestApplyTransactIsAtomic(t *testing.T) {
	s := openTest(t, testPath(t))
	mustCreate(t, s, "alice")
	if err := s.ApplyTransact(ctx, "alice", []byte("first"), transaction("t1")); err != nil {
		t.Fatalf("apply: %v", err)
	}

	if err := s.ApplyTransact(ctx, "alice", []byte("second"), transaction("t1")); err == nil {
		t.Fatal("duplicate transaction id was accepted")
	}

	if got := balanceOf(t, s, "alice"); !bytes.Equal(got, []byte("first")) {
		t.Fatalf("balance = %q, want unchanged", got)
	}
	list, err := s.ListTransactions(ctx, "alice")
	if err != nil || len(list) != 1 {
		t.Fatalf("history = %v, %v", list, err)
	}
}

func TestAccountLockPreventsLostUpdates(t *testing.T) {
	s := openTest(t, testPath(t))
	mustCreate(t, s, "alice")

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := s.WithAccountLock("alice", func() error {
				a, err := s.GetAccount(ctx, "alice")
				if err != nil {
					return err
				}
				n, err := strconv.Atoi(string(a.Balance))
				if err != nil {
					return err
				}
				return s.UpdateBalance(ctx, "alice", []byte(strconv.Itoa(n+1)))
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	if got := string(balanceOf(t, s, "alice")); got != "20" {
		t.Fatalf("balance = %s, want 20", got)
	}
}
