package ledger

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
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

	if err != nil {
		return Account{}, mapPgError(err)
	}
	return a, nil
}

// GetBalance derives the balance from the ledger entries.
func (r *Repository) GetBalance(ctx context.Context, accountID int64) (int64, string, error) {
	var (
		balance  int64
		currency string
	)
	err := r.pool.QueryRow(ctx,
		`SELECT a.currency, COALESCE(SUM(e.amount), 0)::BIGINT
		 FROM accounts a
		 LEFT JOIN ledger_entries e ON e.account_id = a.id
		 WHERE a.id = $1
		 GROUP BY a.id`,
		accountID,
	).Scan(&currency, &balance)

	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", ErrAccountNotFound
	}
	if err != nil {
		return 0, "", fmt.Errorf("get balance: %w", err)
	}
	return balance, currency, nil
}

type lockedAccount struct {
	currency      string
	allowNegative bool
}

// lockAccount reads the account and locks its row until the transaction ends.
func lockAccount(ctx context.Context, q querier, accountID int64) (lockedAccount, error) {
	var a lockedAccount
	err := q.QueryRow(ctx,
		`SELECT currency, allow_negative FROM accounts WHERE id = $1 FOR UPDATE`,
		accountID,
	).Scan(&a.currency, &a.allowNegative)
	if errors.Is(err, pgx.ErrNoRows) {
		return lockedAccount{}, ErrAccountNotFound
	}
	if err != nil {
		return lockedAccount{}, fmt.Errorf("lock account: %w", err)
	}
	return a, nil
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
	defer tx.Rollback(ctx)

	// Lock both rows in a fixed order (lowest id first). If A->B and B->A run at the
	// same time and each locked "its own" account first, they would deadlock.
	firstID, secondID := fromID, toID
	if firstID > secondID {
		firstID, secondID = secondID, firstID
	}
	first, err := lockAccount(ctx, tx, firstID)
	if err != nil {
		return Transfer{}, err
	}
	second, err := lockAccount(ctx, tx, secondID)
	if err != nil {
		return Transfer{}, err
	}
	from, to := first, second
	if fromID != firstID {
		from, to = second, first
	}

	if from.currency != to.currency {
		return Transfer{}, ErrCurrencyMismatch
	}

	// Safe from races: we hold the lock on the debited account, so no other transfer
	// can change its balance between this check and our insert.
	if !from.allowNegative {
		var balance int64
		err = tx.QueryRow(ctx,
			`SELECT COALESCE(SUM(amount), 0)::BIGINT FROM ledger_entries WHERE account_id = $1`,
			fromID,
		).Scan(&balance)
		if err != nil {
			return Transfer{}, fmt.Errorf("read balance: %w", err)
		}
		if balance < amount {
			return Transfer{}, ErrInsufficientFunds
		}
	}

	t := Transfer{FromAccountID: fromID, ToAccountID: toID, Amount: amount, Currency: from.currency}
	err = tx.QueryRow(ctx,
		`INSERT INTO transfers (from_account_id, to_account_id, amount, currency)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, created_at`,
		fromID, toID, amount, from.currency,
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
