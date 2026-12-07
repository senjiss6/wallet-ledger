package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/senjiss6/ledger/internal/repository"
)

// AccountStore is defined where it is USED, not where it's implemented.
type AccountStore interface {
	Create(ctx context.Context, p repository.CreateAccountParams) (repository.Account, error)
}

type Server struct {
	accounts AccountStore
	log      *slog.Logger
}

func NewServer(accounts AccountStore, log *slog.Logger) *Server {
	return &Server{accounts: accounts, log: log}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("POST /accounts", s.handleCreateAccount)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
