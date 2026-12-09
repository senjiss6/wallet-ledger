package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/senjiss6/ledger/internal/ledger"
)

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, msg string, fields map[string]string) {
	writeJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: msg, Fields: fields}})
}

func badJSON(w http.ResponseWriter, err error) {
	writeError(w, http.StatusBadRequest, "invalid_json", err.Error(), nil)
}

func validationFailed(w http.ResponseWriter, fields map[string]string) {
	writeError(w, http.StatusUnprocessableEntity, "validation_failed", "request validation failed", fields)
}

// handleServiceError is the single place where domain errors become HTTP statuses.
func handleServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ledger.ErrAccountNotFound):
		writeError(w, http.StatusNotFound, "account_not_found", err.Error(), nil)
	case errors.Is(err, ledger.ErrAccountExists):
		writeError(w, http.StatusConflict, "account_exists", err.Error(), nil)
	case errors.Is(err, ledger.ErrInsufficientFunds):
		writeError(w, http.StatusUnprocessableEntity, "insufficient_funds", err.Error(), nil)
	case errors.Is(err, ledger.ErrCurrencyMismatch):
		writeError(w, http.StatusUnprocessableEntity, "currency_mismatch", err.Error(), nil)
	case errors.Is(err, ledger.ErrSameAccount):
		writeError(w, http.StatusUnprocessableEntity, "same_account", err.Error(), nil)
	case errors.Is(err, ledger.ErrInvalidAmount):
		writeError(w, http.StatusUnprocessableEntity, "invalid_amount", err.Error(), nil)
	default:
		// Never leak internal details to the client; log them instead.
		slog.Error("unhandled error", "err", err, "path", r.URL.Path, "request_id", w.Header().Get("X-Request-ID"))
		writeError(w, http.StatusInternalServerError, "internal_error", "internal server error", nil)
	}
}
