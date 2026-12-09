package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/senjiss6/ledger/internal/ledger"
)

type fakeService struct{ transferErr error }

func (f fakeService) CreateAccount(ctx context.Context, name, cur string) (ledger.Account, error) {
	return ledger.Account{ID: 1, Name: name, Currency: cur}, nil
}
func (f fakeService) GetBalance(ctx context.Context, id int64) (int64, string, error) {
	return 0, "", ledger.ErrAccountNotFound
}
func (f fakeService) Transfer(ctx context.Context, from, to, amt int64) (ledger.Transfer, error) {
	return ledger.Transfer{ID: 1, FromAccountID: from, ToAccountID: to, Amount: amt, Currency: "IDR"}, f.transferErr
}

func TestTransferErrors(t *testing.T) {
	const ok = `{"from_account_id":1,"to_account_id":2,"amount":100}`
	tests := []struct {
		name string
		body string
		err  error
		want int
	}{
		{"ok", ok, nil, 201},
		{"bad json", `{"nope":`, nil, 400},
		{"unknown field", `{"x":1}`, nil, 400},
		{"zero amount", `{"from_account_id":1,"to_account_id":2,"amount":0}`, nil, 422},
		{"insufficient", ok, ledger.ErrInsufficientFunds, 422},
		{"missing account", ok, ledger.ErrAccountNotFound, 404},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := NewRouter(fakeService{transferErr: tc.err})
			req := httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("got %d, want %d, body=%s", rec.Code, tc.want, rec.Body)
			}
		})
	}
}
