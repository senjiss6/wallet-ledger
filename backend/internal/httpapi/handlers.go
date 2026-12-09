package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/senjiss6/ledger/internal/ledger"
)

type Service interface {
	CreateAccount(ctx context.Context, name, currency string) (ledger.Account, error)
	GetBalance(ctx context.Context, accountID int64) (int64, string, error) // amount, currency
	Transfer(ctx context.Context, fromID, toID, amount int64) (ledger.Transfer, error)
}

type Handler struct {
	svc Service
}

// ---------- POST /accounts ----------

type createAccountRequest struct {
	Name     string `json:"name"`
	Currency string `json:"currency"`
}

func (req *createAccountRequest) validate() map[string]string {
	f := map[string]string{}
	req.Name = strings.TrimSpace(req.Name)
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
	if req.Name == "" || len(req.Name) > 100 {
		f["name"] = "required, max 100 characters"
	}
	if !isCurrency(req.Currency) {
		f["currency"] = "must be a 3-letter code, e.g. IDR"
	}
	return f
}

type accountResponse struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Currency  string    `json:"currency"`
	CreatedAt time.Time `json:"created_at"`
}

func (h *Handler) createAccount(w http.ResponseWriter, r *http.Request) {
	var req createAccountRequest
	if err := readJSON(w, r, &req); err != nil {
		badJSON(w, err)
		return
	}
	if f := req.validate(); len(f) > 0 {
		validationFailed(w, f)
		return
	}
	acc, err := h.svc.CreateAccount(r.Context(), req.Name, req.Currency)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/accounts/%d/balance", acc.ID))
	writeJSON(w, http.StatusCreated, accountResponse{
		ID: acc.ID, Name: acc.Name, Currency: acc.Currency, CreatedAt: acc.CreatedAt,
	})
}

// ---------- GET /accounts/{id}/balance ----------

type balanceResponse struct {
	AccountID int64  `json:"account_id"`
	Balance   int64  `json:"balance"`
	Currency  string `json:"currency"`
}

func (h *Handler) getBalance(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		validationFailed(w, map[string]string{"id": "must be a positive integer"})
		return
	}
	amount, currency, err := h.svc.GetBalance(r.Context(), id)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, balanceResponse{AccountID: id, Balance: amount, Currency: currency})
}

// ---------- POST /transfers ----------

type transferRequest struct {
	FromAccountID int64 `json:"from_account_id"`
	ToAccountID   int64 `json:"to_account_id"`
	Amount        int64 `json:"amount"` // minor units
}

func (req *transferRequest) validate() map[string]string {
	f := map[string]string{}
	if req.FromAccountID <= 0 {
		f["from_account_id"] = "required, positive integer"
	}
	if req.ToAccountID <= 0 {
		f["to_account_id"] = "required, positive integer"
	}
	if req.Amount <= 0 {
		f["amount"] = "must be greater than 0 (minor units)"
	}
	return f
}

type transferResponse struct {
	TransferID    int64     `json:"transfer_id"`
	FromAccountID int64     `json:"from_account_id"`
	ToAccountID   int64     `json:"to_account_id"`
	Amount        int64     `json:"amount"`
	Currency      string    `json:"currency"`
	CreatedAt     time.Time `json:"created_at"`
}

func (h *Handler) createTransfer(w http.ResponseWriter, r *http.Request) {
	var req transferRequest
	if err := readJSON(w, r, &req); err != nil {
		badJSON(w, err)
		return
	}
	if f := req.validate(); len(f) > 0 {
		validationFailed(w, f)
		return
	}
	t, err := h.svc.Transfer(r.Context(), req.FromAccountID, req.ToAccountID, req.Amount)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, transferResponse{
		TransferID: t.ID, FromAccountID: t.FromAccountID, ToAccountID: t.ToAccountID,
		Amount: t.Amount, Currency: t.Currency, CreatedAt: t.CreatedAt,
	})
}

func isCurrency(s string) bool {
	if len(s) != 3 {
		return false
	}
	for _, c := range s {
		if c < 'A' || c > 'Z' {
			return false
		}
	}
	return true
}
