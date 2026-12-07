package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/senjiss6/ledger/internal/repository"
)

type createAccountRequest struct {
	Name     string `json:"name"`
	Currency string `json:"currency"`
}

func (req *createAccountRequest) validate() string {
	req.Name = strings.TrimSpace(req.Name)
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))

	if req.Name == "" {
		return "owner_name is required"
	}
	if len(req.Currency) != 3 {
		return "currency must be a 3-letter ISO code, e.g. IDR"
	}
	return ""
}

func (s *Server) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MiB cap

	var req createAccountRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if msg := req.validate(); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}

	acct, err := s.accounts.Create(r.Context(), repository.CreateAccountParams{
		Name:     req.Name,
		Currency: req.Currency,
	})
	if err != nil {
		if errors.Is(err, repository.ErrAccountExists) {
			writeError(w, http.StatusConflict, "account already exists for this owner and currency")
			return
		}
		s.log.Error("create account failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	w.Header().Set("Location", "/accounts/"+acct.ID)
	writeJSON(w, http.StatusCreated, acct)
}
