package ledger

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// mapPgError translates low-level Postgres errors into domain errors.
// Call it on errors returned from queries inside repository.go.
func mapPgError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAccountNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			if pgErr.ConstraintName == "accounts_name_currency_key" {
				return ErrAccountExists
			}
		case "23503": // foreign_key_violation (entry points to a missing account)
			return ErrAccountNotFound
		}
	}
	return err // unknown: pass through, the HTTP layer will turn it into a 500
}
