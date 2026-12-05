package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "modernc.org/sqlite"
)

const defaultInitialBalance = 1000000.0

type CreateEntryRequest struct {
	IdempotencyKey string  `json:"idempotency_key"`
	AccountID      string  `json:"account_id"`
	Amount         float64 `json:"amount"`
}

type TopUpRequest struct {
	AccountID string  `json:"account_id"`
	Amount    float64 `json:"amount"`
}

type EntryResponse struct {
	ID             int64   `json:"id"`
	IdempotencyKey string  `json:"idempotency_key"`
	AccountID      string  `json:"account_id"`
	EntryType      string  `json:"entry_type"`
	Direction      string  `json:"direction"`
	Amount         float64 `json:"amount"`
	BalanceAfter   float64 `json:"balance_after,omitempty"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"created_at,omitempty"`
	Duplicate      bool    `json:"duplicate,omitempty"`
}

type AccountResponse struct {
	AccountID string  `json:"account_id"`
	Balance   float64 `json:"balance"`
	UpdatedAt string  `json:"updated_at"`
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	dbPath := envOrDefault("LEDGER_DB_PATH", "ledger.db")
	db, err := sql.Open("sqlite", dbPath)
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
		if err := db.PingContext(r.Context()); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"status":  "degraded",
				"service": "ledger-service",
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"service": "ledger-service",
		})
	})

	mux.HandleFunc("GET /v1/accounts/{account_id}", func(w http.ResponseWriter, r *http.Request) {
		accountID := r.PathValue("account_id")
		if accountID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "account_id is required"})
			return
		}

		acc, err := ensureAccount(r.Context(), db, accountID)
		if err != nil {
			logger.Error("failed fetching account", "account_id", accountID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed loading account"})
			return
		}

		writeJSON(w, http.StatusOK, acc)
	})

	mux.HandleFunc("POST /v1/accounts/topup", func(w http.ResponseWriter, r *http.Request) {
		var req TopUpRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
			return
		}
		if req.AccountID == "" || req.Amount <= 0 {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "account_id and positive amount are required"})
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed starting transaction"})
			return
		}
		defer tx.Rollback()

		acc, err := ensureAccountTx(r.Context(), tx, req.AccountID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed loading account"})
			return
		}

		now := time.Now().UTC().Format(time.RFC3339)
		newBalance := acc.Balance + req.Amount
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE account_balances SET balance = ?, updated_at = ? WHERE account_id = ?`,
			newBalance, now, req.AccountID,
		); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed updating balance"})
			return
		}

		idemKey := "topup-" + req.AccountID + "-" + time.Now().UTC().Format("20060102150405.000000000")
		res, err := tx.ExecContext(r.Context(),
			`INSERT INTO ledger_entries (idempotency_key, account_id, entry_type, amount, status, created_at) VALUES (?, ?, 'TOPUP', ?, 'COMMITTED', ?)`,
			idemKey, req.AccountID, req.Amount, now,
		)
		if err != nil {
			logger.Error("failed recording topup entry", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed recording topup in ledger"})
			return
		}

		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed committing topup"})
			return
		}

		entryID, _ := res.LastInsertId()
		writeJSON(w, http.StatusOK, map[string]any{
			"entry_id":   entryID,
			"account_id": req.AccountID,
			"entry_type": "TOPUP",
			"direction":  "CREDIT",
			"amount":     req.Amount,
			"balance":    newBalance,
			"status":     "COMMITTED",
			"updated_at": now,
		})
	})

	mux.HandleFunc("GET /v1/entries", func(w http.ResponseWriter, r *http.Request) {
		allTime := r.URL.Query().Get("all_time") == "true"
		fromStr := strings.TrimSpace(r.URL.Query().Get("from_date"))
		toStr := strings.TrimSpace(r.URL.Query().Get("to_date"))

		var fromTime, toTime time.Time
		var hasFrom, hasTo bool

		if !allTime {
			if fromStr != "" {
				parsed, err := parseDateBound(fromStr, false)
				if err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid from_date format (use YYYY-MM-DD)"})
					return
				}
				fromTime = parsed
				hasFrom = true
			}
			if toStr != "" {
				parsed, err := parseDateBound(toStr, true)
				if err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid to_date format (use YYYY-MM-DD)"})
					return
				}
				toTime = parsed
				hasTo = true
			}
		}

		rows, err := db.QueryContext(r.Context(),
			`SELECT id, idempotency_key, account_id, COALESCE(entry_type, 'TRANSFER'), amount, status, created_at FROM ledger_entries ORDER BY id DESC LIMIT 200`,
		)
		if err != nil {
			logger.Error("failed querying entries", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "database query error"})
			return
		}
		defer rows.Close()

		entries := make([]EntryResponse, 0)
		var totalCredit, totalDebit float64

		for rows.Next() {
			var item EntryResponse
			if err := rows.Scan(&item.ID, &item.IdempotencyKey, &item.AccountID, &item.EntryType, &item.Amount, &item.Status, &item.CreatedAt); err != nil {
				logger.Error("failed scanning entry", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "database scan error"})
				return
			}

			if !allTime && (hasFrom || hasTo) {
				created, err := time.Parse(time.RFC3339, item.CreatedAt)
				if err != nil {
					continue
				}
				if hasFrom && created.Before(fromTime) {
					continue
				}
				if hasTo && created.After(toTime) {
					continue
				}
			}

			if strings.EqualFold(item.EntryType, "TOPUP") {
				item.Direction = "CREDIT"
				totalCredit += item.Amount
			} else {
				item.EntryType = "TRANSFER"
				item.Direction = "DEBIT"
				totalDebit += item.Amount
			}
			entries = append(entries, item)
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"count":        len(entries),
			"all_time":     allTime || (!hasFrom && !hasTo),
			"from_date":    fromStr,
			"to_date":      toStr,
			"total_credit": totalCredit,
			"total_debit":  totalDebit,
			"net_flow":     totalCredit - totalDebit,
			"entries":      entries,
		})
	})

	mux.HandleFunc("GET /v1/entries/{idempotency_key}", func(w http.ResponseWriter, r *http.Request) {
		key := r.PathValue("idempotency_key")
		if key == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "idempotency_key is required"})
			return
		}

		var item EntryResponse
		err := db.QueryRowContext(r.Context(),
			`SELECT id, idempotency_key, account_id, COALESCE(entry_type, 'TRANSFER'), amount, status, created_at FROM ledger_entries WHERE idempotency_key = ?`,
			key,
		).Scan(&item.ID, &item.IdempotencyKey, &item.AccountID, &item.EntryType, &item.Amount, &item.Status, &item.CreatedAt)

		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "entry not found"})
			return
		}
		if err != nil {
			logger.Error("database lookup error", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "database error"})
			return
		}

		if strings.EqualFold(item.EntryType, "TOPUP") {
			item.Direction = "CREDIT"
		} else {
			item.EntryType = "TRANSFER"
			item.Direction = "DEBIT"
		}

		writeJSON(w, http.StatusOK, item)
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
			`SELECT id, idempotency_key, account_id, COALESCE(entry_type, 'TRANSFER'), amount, status, created_at FROM ledger_entries WHERE idempotency_key = ?`,
			req.IdempotencyKey,
		).Scan(&existing.ID, &existing.IdempotencyKey, &existing.AccountID, &existing.EntryType, &existing.Amount, &existing.Status, &existing.CreatedAt)

		if err == nil {
			acc, _ := ensureAccount(r.Context(), db, existing.AccountID)
			existing.BalanceAfter = acc.Balance
			if strings.EqualFold(existing.EntryType, "TOPUP") {
				existing.Direction = "CREDIT"
			} else {
				existing.EntryType = "TRANSFER"
				existing.Direction = "DEBIT"
			}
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

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed starting transaction"})
			return
		}
		defer tx.Rollback()

		acc, err := ensureAccountTx(r.Context(), tx, req.AccountID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed loading account balance"})
			return
		}

		if acc.Balance < req.Amount {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"status":           "INSUFFICIENT_FUNDS",
				"error":            "account balance is lower than transfer amount",
				"current_balance":  acc.Balance,
				"requested_amount": req.Amount,
			})
			return
		}

		createdAt := time.Now().UTC().Format(time.RFC3339)
		newBalance := acc.Balance - req.Amount

		if _, err := tx.ExecContext(r.Context(),
			`UPDATE account_balances SET balance = ?, updated_at = ? WHERE account_id = ?`,
			newBalance, createdAt, req.AccountID,
		); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed debiting account balance"})
			return
		}

		res, err := tx.ExecContext(r.Context(),
			`INSERT INTO ledger_entries (idempotency_key, account_id, entry_type, amount, status, created_at) VALUES (?, ?, 'TRANSFER', ?, 'COMMITTED', ?)`,
			req.IdempotencyKey, req.AccountID, req.Amount, createdAt,
		)
		if err != nil {
			logger.Error("database insert error", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to persist entry"})
			return
		}

		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed committing ledger transaction"})
			return
		}

		id, _ := res.LastInsertId()
		writeJSON(w, http.StatusCreated, EntryResponse{
			ID:             id,
			IdempotencyKey: req.IdempotencyKey,
			AccountID:      req.AccountID,
			EntryType:      "TRANSFER",
			Direction:      "DEBIT",
			Amount:         req.Amount,
			BalanceAfter:   newBalance,
			Status:         "COMMITTED",
			CreatedAt:      createdAt,
			Duplicate:      false,
		})
	})

	srv := &http.Server{
		Addr:              ":8082",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("starting ledger-service", "addr", srv.Addr, "db", dbPath)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("ledger-service failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down ledger-service gracefully")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("ledger-service forced shutdown", "error", err)
	}
}

func parseDateBound(raw string, endOfDay bool) (time.Time, error) {
	if len(raw) == len("2006-01-02") {
		d, err := time.ParseInLocation("2006-01-02", raw, time.UTC)
		if err != nil {
			return time.Time{}, err
		}
		if endOfDay {
			return d.Add(24*time.Hour - time.Nanosecond), nil
		}
		return d, nil
	}
	return time.Parse(time.RFC3339, raw)
}

func initSchema(db *sql.DB) error {
	query := `
	CREATE TABLE IF NOT EXISTS ledger_entries (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		idempotency_key TEXT NOT NULL UNIQUE,
		account_id TEXT NOT NULL,
		entry_type TEXT NOT NULL DEFAULT 'TRANSFER',
		amount REAL NOT NULL,
		status TEXT NOT NULL,
		created_at TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS account_balances (
		account_id TEXT PRIMARY KEY,
		balance REAL NOT NULL,
		updated_at TEXT NOT NULL
	);`
	if _, err := db.Exec(query); err != nil {
		return err
	}

	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('ledger_entries') WHERE name = 'entry_type'`).Scan(&count)
	if err == nil && count == 0 {
		_, _ = db.Exec(`ALTER TABLE ledger_entries ADD COLUMN entry_type TEXT NOT NULL DEFAULT 'TRANSFER'`)
	}
	return nil
}

func ensureAccount(ctx context.Context, db *sql.DB, accountID string) (AccountResponse, error) {
	var acc AccountResponse
	err := db.QueryRowContext(ctx,
		`SELECT account_id, balance, updated_at FROM account_balances WHERE account_id = ?`,
		accountID,
	).Scan(&acc.AccountID, &acc.Balance, &acc.UpdatedAt)
	if err == nil {
		return acc, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return acc, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := db.ExecContext(ctx,
		`INSERT OR IGNORE INTO account_balances (account_id, balance, updated_at) VALUES (?, ?, ?)`,
		accountID, defaultInitialBalance, now,
	); err != nil {
		return acc, err
	}

	err = db.QueryRowContext(ctx,
		`SELECT account_id, balance, updated_at FROM account_balances WHERE account_id = ?`,
		accountID,
	).Scan(&acc.AccountID, &acc.Balance, &acc.UpdatedAt)
	return acc, err
}

func ensureAccountTx(ctx context.Context, tx *sql.Tx, accountID string) (AccountResponse, error) {
	var acc AccountResponse
	err := tx.QueryRowContext(ctx,
		`SELECT account_id, balance, updated_at FROM account_balances WHERE account_id = ?`,
		accountID,
	).Scan(&acc.AccountID, &acc.Balance, &acc.UpdatedAt)
	if err == nil {
		return acc, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return acc, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO account_balances (account_id, balance, updated_at) VALUES (?, ?, ?)`,
		accountID, defaultInitialBalance, now,
	); err != nil {
		return acc, err
	}

	err = tx.QueryRowContext(ctx,
		`SELECT account_id, balance, updated_at FROM account_balances WHERE account_id = ?`,
		accountID,
	).Scan(&acc.AccountID, &acc.Balance, &acc.UpdatedAt)
	return acc, err
}

func envOrDefault(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
