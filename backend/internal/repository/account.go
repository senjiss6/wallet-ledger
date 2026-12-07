package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrAccountExists = errors.New("account already exists")

type Account struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Currency  string    `json:"currency"`
	CreatedAt time.Time `json:"created_at"`
}

type CreateAccountParams struct {
	Name     string
	Currency string
}

type AccountRepository struct {
	pool *pgxpool.Pool
}

func NewAccountRepository(pool *pgxpool.Pool) *AccountRepository {
	return &AccountRepository{pool: pool}
}

func (r *AccountRepository) Create(ctx context.Context, p CreateAccountParams) (Account, error) {
	const q = `
		INSERT INTO accounts (name, currency)
		VALUES ($1, $2)
		RETURNING id, name, currency, created_at`

	var a Account
	err := r.pool.QueryRow(ctx, q, p.Name, p.Currency).
		Scan(&a.ID, &a.Name, &a.Currency, &a.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Account{}, ErrAccountExists
		}
		return Account{}, err
	}
	return a, nil
}

// keep pgx imported for the next lesson's transactions
var _ = pgx.ErrNoRows
