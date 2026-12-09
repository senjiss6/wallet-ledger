package ledger

import "errors"

// Sentinel errors: callers (the HTTP layer in M2) check these with errors.Is.
var (
	ErrAccountExists     = errors.New("account already exists")
	ErrAccountNotFound   = errors.New("account not found")
	ErrInvalidAmount     = errors.New("amount must be positive")
	ErrSameAccount       = errors.New("cannot transfer to the same account")
	ErrCurrencyMismatch  = errors.New("accounts have different currencies")
	ErrInsufficientFunds = errors.New("insufficient funds")
)
