package ledger

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// querier is satisfied by both *pgxpool.Pool and pgx.Tx, so a helper
// can run inside or outside a transaction.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (r *Repository) CreateAccount(ctx context.Context, name, currency string) (Account, error) {
	var a Account
	err := r.pool.QueryRow(ctx,
		`INSERT INTO accounts (name, currency)
		 VALUES ($1, $2)
		 RETURNING id, name, currency, created_at`,
		name, currency,
	).Scan(&a.ID, &a.Name, &a.Currency, &a.CreatedAt)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Account{}, ErrAccountExists
	}
	if err != nil {
		return Account{}, fmt.Errorf("insert account: %w", err)
	}
	return a, nil
}

// GetBalance derives the balance from the ledger entries.
func (r *Repository) GetBalance(ctx context.Context, accountID int64) (int64, error) {
	var balance int64
	err := r.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(e.amount), 0)::BIGINT
		 FROM accounts a
		 LEFT JOIN ledger_entries e ON e.account_id = a.id
		 WHERE a.id = $1
		 GROUP BY a.id`,
		accountID,
	).Scan(&balance)

	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrAccountNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("get balance: %w", err)
	}
	return balance, nil
}

func accountCurrency(ctx context.Context, q querier, accountID int64) (string, error) {
	var currency string
	err := q.QueryRow(ctx, `SELECT currency FROM accounts WHERE id = $1`, accountID).Scan(&currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrAccountNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get account currency: %w", err)
	}
	return currency, nil
}

// Transfer moves amount from one account to another atomically:
// the transfer row and both ledger entries are committed together or not at all.
func (r *Repository) Transfer(ctx context.Context, fromID, toID, amount int64) (Transfer, error) {
	if amount <= 0 {
		return Transfer{}, ErrInvalidAmount
	}
	if fromID == toID {
		return Transfer{}, ErrSameAccount
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Transfer{}, fmt.Errorf("begin tx: %w", err)
	}
	// Safe to always defer: after a successful Commit this is a no-op.
	defer tx.Rollback(ctx)

	fromCur, err := accountCurrency(ctx, tx, fromID)
	if err != nil {
		return Transfer{}, err
	}
	toCur, err := accountCurrency(ctx, tx, toID)
	if err != nil {
		return Transfer{}, err
	}
	if fromCur != toCur {
		return Transfer{}, ErrCurrencyMismatch
	}

	t := Transfer{FromAccountID: fromID, ToAccountID: toID, Amount: amount, Currency: fromCur}
	err = tx.QueryRow(ctx,
		`INSERT INTO transfers (from_account_id, to_account_id, amount, currency)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, created_at`,
		fromID, toID, amount, fromCur,
	).Scan(&t.ID, &t.CreatedAt)
	if err != nil {
		return Transfer{}, fmt.Errorf("insert transfer: %w", err)
	}

	const insertEntry = `INSERT INTO ledger_entries (account_id, transfer_id, amount) VALUES ($1, $2, $3)`
	if _, err = tx.Exec(ctx, insertEntry, fromID, t.ID, -amount); err != nil {
		return Transfer{}, fmt.Errorf("insert debit entry: %w", err)
	}
	if _, err = tx.Exec(ctx, insertEntry, toID, t.ID, amount); err != nil {
		return Transfer{}, fmt.Errorf("insert credit entry: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return Transfer{}, fmt.Errorf("commit tx: %w", err)
	}
	return t, nil
}
