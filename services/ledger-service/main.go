package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	_ "modernc.org/sqlite"
)

type CreateEntryRequest struct {
	IdempotencyKey string  `json:"idempotency_key"`
	AccountID      string  `json:"account_id"`
	Amount         float64 `json:"amount"`
}

type EntryResponse struct {
	ID             int64   `json:"id"`
	IdempotencyKey string  `json:"idempotency_key"`
	AccountID      string  `json:"account_id"`
	Amount         float64 `json:"amount"`
	Status         string  `json:"status"`
	Duplicate      bool    `json:"duplicate"`
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	db, err := sql.Open("sqlite", "ledger.db")
	if err != nil {
		logger.Error("failed opening sqlite", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := initSchema(db); err != nil {
		logger.Error("failed initializing schema", "error", err)
		os.Exit(1)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"service": "ledger-service",
		})
	})

	mux.HandleFunc("POST /v1/entries", func(w http.ResponseWriter, r *http.Request) {
		var req CreateEntryRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
			return
		}

		if req.IdempotencyKey == "" || req.AccountID == "" || req.Amount <= 0 {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
				"error": "idempotency_key, account_id, and positive amount are required",
			})
			return
		}

		var existing EntryResponse
		err := db.QueryRowContext(r.Context(),
			`SELECT id, idempotency_key, account_id, amount, status FROM ledger_entries WHERE idempotency_key = ?`,
			req.IdempotencyKey,
		).Scan(&existing.ID, &existing.IdempotencyKey, &existing.AccountID, &existing.Amount, &existing.Status)

		if err == nil {
			existing.Duplicate = true
			logger.Info("idempotent replay detected", "idempotency_key", req.IdempotencyKey)
			writeJSON(w, http.StatusOK, existing)
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			logger.Error("database lookup error", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "database error"})
			return
		}

		res, err := db.ExecContext(r.Context(),
			`INSERT INTO ledger_entries (idempotency_key, account_id, amount, status, created_at) VALUES (?, ?, ?, 'COMMITTED', ?)`,
			req.IdempotencyKey, req.AccountID, req.Amount, time.Now().UTC().Format(time.RFC3339),
		)
		if err != nil {
			logger.Error("database insert error", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to persist entry"})
			return
		}

		id, _ := res.LastInsertId()
		writeJSON(w, http.StatusCreated, EntryResponse{
			ID:             id,
			IdempotencyKey: req.IdempotencyKey,
			AccountID:      req.AccountID,
			Amount:         req.Amount,
			Status:         "COMMITTED",
			Duplicate:      false,
		})
	})

	srv := &http.Server{
		Addr:              ":8082",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Info("starting ledger-service", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("ledger-service failed", "error", err)
		os.Exit(1)
	}
}

func initSchema(db *sql.DB) error {
	query := `
	CREATE TABLE IF NOT EXISTS ledger_entries (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		idempotency_key TEXT NOT NULL UNIQUE,
		account_id TEXT NOT NULL,
		amount REAL NOT NULL,
		status TEXT NOT NULL,
		created_at TEXT NOT NULL
	);`
	_, err := db.Exec(query)
	return err
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}