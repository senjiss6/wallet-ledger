package ledger

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func newTestRepo(t *testing.T) *Repository {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return NewRepository(pool)
}

func mustAccount(t *testing.T, r *Repository, currency string) Account {
	t.Helper()
	name := fmt.Sprintf("%s-%d", t.Name(), time.Now().UnixNano())
	a, err := r.CreateAccount(context.Background(), name, currency)
	if err != nil {
		t.Fatalf("create account: %v", err)
	}
	return a
}

func mustSystemAccount(t *testing.T, r *Repository, currency string) Account {
	t.Helper()
	a := mustAccount(t, r, currency)
	_, err := r.pool.Exec(context.Background(),
		`UPDATE accounts SET allow_negative = true WHERE id = $1`, a.ID)
	if err != nil {
		t.Fatalf("mark system account: %v", err)
	}
	return a
}

func TestTransfer_ZeroSum(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	a, b := mustSystemAccount(t, r, "IDR"), mustAccount(t, r, "IDR")

	if _, err := r.Transfer(ctx, a.ID, b.ID, 1000); err != nil {
		t.Fatalf("transfer: %v", err)
	}

	balA, _, err := r.GetBalance(ctx, a.ID)
	if err != nil {
		t.Fatalf("balance a: %v", err)
	}
	balB, _, err := r.GetBalance(ctx, b.ID)
	if err != nil {
		t.Fatalf("balance b: %v", err)
	}
	if balA != -1000 || balB != 1000 {
		t.Fatalf("got balances %d and %d, want -1000 and 1000", balA, balB)
	}
	if balA+balB != 0 {
		t.Fatalf("money was created or lost: sum = %d", balA+balB)
	}
}

func TestTransfer_RejectsBadInput(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	idr, usd := mustAccount(t, r, "IDR"), mustAccount(t, r, "USD")

	tests := []struct {
		name   string
		from   int64
		to     int64
		amount int64
		want   error
	}{
		{"zero amount", idr.ID, idr.ID + 1, 0, ErrInvalidAmount},
		{"same account", idr.ID, idr.ID, 100, ErrSameAccount},
		{"missing account", idr.ID, 999999999, 100, ErrAccountNotFound},
		{"currency mismatch", idr.ID, usd.ID, 100, ErrCurrencyMismatch},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := r.Transfer(ctx, tc.from, tc.to, tc.amount)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}

	// A rejected transfer must leave no trace.
	for _, acc := range []Account{idr, usd} {
		bal, _, err := r.GetBalance(ctx, acc.ID)
		if err != nil {
			t.Fatalf("balance of %d: %v", acc.ID, err)
		}
		if bal != 0 {
			t.Fatalf("account %d balance changed after rejected transfers: %d", acc.ID, bal)
		}
	}
}
