package ledger

import "time"

type Account struct {
	ID        int64
	Name      string
	Currency  string
	CreatedAt time.Time
}

type Transfer struct {
	ID            int64
	FromAccountID int64
	ToAccountID   int64
	Amount        int64
	Currency      string
	CreatedAt     time.Time
}
