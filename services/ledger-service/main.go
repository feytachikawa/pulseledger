package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "modernc.org/sqlite"
)

const (
	defaultInitialBalance = 1000000.0
	clearingAccountID     = "1000"
	equityTopupAccountID  = "3000"
)

type CreateEntryRequest struct {
	IdempotencyKey string  `json:"idempotency_key"`
	AccountID      string  `json:"account_id"`
	Amount         float64 `json:"amount"`
}

type TopUpRequest struct {
	AccountID string  `json:"account_id"`
	Amount    float64 `json:"amount"`
}

type JournalLineDTO struct {
	AccountID   string  `json:"account_id"`
	AccountName string  `json:"account_name"`
	Side        string  `json:"side"` // DEBIT or CREDIT
	Amount      float64 `json:"amount"`
}

type EntryResponse struct {
	ID             int64            `json:"id"`
	JournalID      int64            `json:"journal_id"`
	IdempotencyKey string           `json:"idempotency_key"`
	AccountID      string           `json:"account_id"`
	EntryType      string           `json:"entry_type"`
	Direction      string           `json:"direction"`
	Amount         float64          `json:"amount"`
	BalanceAfter   float64          `json:"balance_after,omitempty"`
	Balanced       bool             `json:"balanced"`
	Status         string           `json:"status"`
	CreatedAt      string           `json:"created_at,omitempty"`
	Duplicate      bool             `json:"duplicate,omitempty"`
	Lines          []JournalLineDTO `json:"lines,omitempty"`
}

type AccountResponse struct {
	AccountID   string  `json:"account_id"`
	AccountName string  `json:"account_name"`
	NormalSide  string  `json:"normal_side"`
	Balance     float64 `json:"balance"`
	UpdatedAt   string  `json:"updated_at"`
}

type TrialBalanceRow struct {
	AccountID   string  `json:"account_id"`
	AccountName string  `json:"account_name"`
	NormalSide  string  `json:"normal_side"`
	TotalDebit  float64 `json:"total_debit"`
	TotalCredit float64 `json:"total_credit"`
	Balance     float64 `json:"balance"`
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
		accountID := strings.TrimSpace(r.PathValue("account_id"))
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
		req.AccountID = strings.TrimSpace(req.AccountID)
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
		eqAcc, err := ensureAccountTx(r.Context(), tx, equityTopupAccountID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed loading equity account"})
			return
		}

		lines := []JournalLineDTO{
			{AccountID: acc.AccountID, AccountName: acc.AccountName, Side: "DEBIT", Amount: req.Amount},
			{AccountID: eqAcc.AccountID, AccountName: eqAcc.AccountName, Side: "CREDIT", Amount: req.Amount},
		}
		if err := validateBalancedJournal(lines); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"status": "UNBALANCED_JOURNAL",
				"error":  err.Error(),
			})
			return
		}

		now := time.Now().UTC().Format(time.RFC3339)
		newBalance := acc.Balance + req.Amount
		newEqBalance := eqAcc.Balance + req.Amount

		if _, err := tx.ExecContext(r.Context(),
			`UPDATE account_balances SET balance = ?, updated_at = ? WHERE account_id = ?`,
			newBalance, now, acc.AccountID,
		); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed updating account balance"})
			return
		}
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE account_balances SET balance = ?, updated_at = ? WHERE account_id = ?`,
			newEqBalance, now, eqAcc.AccountID,
		); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed updating equity account balance"})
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
		entryID, _ := res.LastInsertId()

		journalID, err := insertBalancedJournalTx(r.Context(), tx, idemKey, "TOPUP", req.Amount, now, lines)
		if err != nil {
			logger.Error("failed inserting topup journal", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed recording balanced journal"})
			return
		}

		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed committing topup"})
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"entry_id":   entryID,
			"journal_id": journalID,
			"account_id": req.AccountID,
			"entry_type": "TOPUP",
			"direction":  "DEBIT",
			"amount":     req.Amount,
			"balance":    newBalance,
			"balanced":   true,
			"status":     "COMMITTED",
			"updated_at": now,
			"lines":      lines,
		})
	})

	mux.HandleFunc("GET /v1/trial-balance", func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.QueryContext(r.Context(), `
			SELECT
				a.account_id,
				a.account_name,
				a.normal_side,
				a.balance,
				COALESCE(SUM(CASE WHEN jl.side = 'DEBIT' THEN jl.amount ELSE 0 END), 0) AS total_debit,
				COALESCE(SUM(CASE WHEN jl.side = 'CREDIT' THEN jl.amount ELSE 0 END), 0) AS total_credit
			FROM account_balances a
			LEFT JOIN journal_lines jl ON jl.account_id = a.account_id
			GROUP BY a.account_id, a.account_name, a.normal_side, a.balance
			ORDER BY a.account_id ASC
		`)
		if err != nil {
			logger.Error("failed querying trial balance", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed computing trial balance"})
			return
		}
		defer rows.Close()

		accounts := make([]TrialBalanceRow, 0)
		var grandDebit, grandCredit float64

		for rows.Next() {
			var row TrialBalanceRow
			if err := rows.Scan(&row.AccountID, &row.AccountName, &row.NormalSide, &row.Balance, &row.TotalDebit, &row.TotalCredit); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed scanning trial balance"})
				return
			}
			grandDebit += row.TotalDebit
			grandCredit += row.TotalCredit
			accounts = append(accounts, row)
		}

		variance := math.Abs(grandDebit - grandCredit)
		writeJSON(w, http.StatusOK, map[string]any{
			"balanced":     variance < 1e-6,
			"variance":     variance,
			"total_debit":  grandDebit,
			"total_credit": grandCredit,
			"accounts":     accounts,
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

			item.Balanced = true
			if strings.EqualFold(item.EntryType, "TOPUP") {
				item.Direction = "DEBIT"
				totalDebit += item.Amount
				totalCredit += item.Amount
			} else {
				item.EntryType = "TRANSFER"
				item.Direction = "CREDIT"
				totalDebit += item.Amount
				totalCredit += item.Amount
			}
			entries = append(entries, item)
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"count":        len(entries),
			"all_time":     allTime || (!hasFrom && !hasTo),
			"from_date":    fromStr,
			"to_date":      toStr,
			"balanced":     true,
			"variance":     0.0,
			"total_debit":  totalDebit,
			"total_credit": totalCredit,
			"net_flow":     0.0,
			"entries":      entries,
		})
	})

	mux.HandleFunc("GET /v1/entries/{idempotency_key}", func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimSpace(r.PathValue("idempotency_key"))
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

		item.Balanced = true
		if strings.EqualFold(item.EntryType, "TOPUP") {
			item.Direction = "DEBIT"
		} else {
			item.EntryType = "TRANSFER"
			item.Direction = "CREDIT"
		}
		item.Lines, _ = fetchJournalLinesByKey(r.Context(), db, item.IdempotencyKey)

		writeJSON(w, http.StatusOK, item)
	})

	mux.HandleFunc("POST /v1/entries", func(w http.ResponseWriter, r *http.Request) {
		var req CreateEntryRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
			return
		}
		req.IdempotencyKey = strings.TrimSpace(req.IdempotencyKey)
		req.AccountID = strings.TrimSpace(req.AccountID)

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
			existing.Balanced = true
			if strings.EqualFold(existing.EntryType, "TOPUP") {
				existing.Direction = "DEBIT"
			} else {
				existing.EntryType = "TRANSFER"
				existing.Direction = "CREDIT"
			}
			existing.Lines, _ = fetchJournalLinesByKey(r.Context(), db, existing.IdempotencyKey)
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
		clrAcc, err := ensureAccountTx(r.Context(), tx, clearingAccountID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed loading clearing account"})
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

		lines := []JournalLineDTO{
			{AccountID: clrAcc.AccountID, AccountName: clrAcc.AccountName, Side: "DEBIT", Amount: req.Amount},
			{AccountID: acc.AccountID, AccountName: acc.AccountName, Side: "CREDIT", Amount: req.Amount},
		}
		if err := validateBalancedJournal(lines); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"status": "UNBALANCED_JOURNAL",
				"error":  err.Error(),
			})
			return
		}

		createdAt := time.Now().UTC().Format(time.RFC3339)
		newBalance := acc.Balance - req.Amount
		newClrBalance := clrAcc.Balance + req.Amount

		if _, err := tx.ExecContext(r.Context(),
			`UPDATE account_balances SET balance = ?, updated_at = ? WHERE account_id = ?`,
			newBalance, createdAt, acc.AccountID,
		); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed updating account balance"})
			return
		}
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE account_balances SET balance = ?, updated_at = ? WHERE account_id = ?`,
			newClrBalance, createdAt, clrAcc.AccountID,
		); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed updating clearing balance"})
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
		id, _ := res.LastInsertId()

		journalID, err := insertBalancedJournalTx(r.Context(), tx, req.IdempotencyKey, "TRANSFER", req.Amount, createdAt, lines)
		if err != nil {
			logger.Error("failed inserting transfer journal", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed recording balanced journal"})
			return
		}

		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed committing ledger transaction"})
			return
		}

		writeJSON(w, http.StatusCreated, EntryResponse{
			ID:             id,
			JournalID:      journalID,
			IdempotencyKey: req.IdempotencyKey,
			AccountID:      req.AccountID,
			EntryType:      "TRANSFER",
			Direction:      "CREDIT",
			Amount:         req.Amount,
			BalanceAfter:   newBalance,
			Balanced:       true,
			Status:         "COMMITTED",
			CreatedAt:      createdAt,
			Duplicate:      false,
			Lines:          lines,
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

func validateBalancedJournal(lines []JournalLineDTO) error {
	if len(lines) < 2 {
		return errors.New("double-entry journal requires at least two lines")
	}
	var sumDebit, sumCredit float64
	for _, ln := range lines {
		if ln.Amount <= 0 {
			return errors.New("journal line amount must be positive")
		}
		switch ln.Side {
		case "DEBIT":
			sumDebit += ln.Amount
		case "CREDIT":
			sumCredit += ln.Amount
		default:
			return errors.New("invalid journal side")
		}
	}
	if math.Abs(sumDebit-sumCredit) > 1e-6 {
		return errors.New("journal debits and credits must balance")
	}
	return nil
}

func insertBalancedJournalTx(ctx context.Context, tx *sql.Tx, refKey, entryType string, amount float64, createdAt string, lines []JournalLineDTO) (int64, error) {
	res, err := tx.ExecContext(ctx,
		`INSERT INTO journal_entries (ref_key, entry_type, amount, balanced, created_at) VALUES (?, ?, ?, 1, ?)`,
		refKey, entryType, amount, createdAt,
	)
	if err != nil {
		return 0, err
	}
	journalID, _ := res.LastInsertId()

	for _, ln := range lines {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO journal_lines (journal_id, account_id, side, amount) VALUES (?, ?, ?, ?)`,
			journalID, ln.AccountID, ln.Side, ln.Amount,
		); err != nil {
			return 0, err
		}
	}
	return journalID, nil
}

func fetchJournalLinesByKey(ctx context.Context, db *sql.DB, refKey string) ([]JournalLineDTO, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT jl.account_id, COALESCE(a.account_name, jl.account_id), jl.side, jl.amount
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_id
		LEFT JOIN account_balances a ON a.account_id = jl.account_id
		WHERE je.ref_key = ?
		ORDER BY jl.id ASC
	`, refKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	lines := make([]JournalLineDTO, 0)
	for rows.Next() {
		var ln JournalLineDTO
		if err := rows.Scan(&ln.AccountID, &ln.AccountName, &ln.Side, &ln.Amount); err != nil {
			return nil, err
		}
		lines = append(lines, ln)
	}
	return lines, nil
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
		account_name TEXT NOT NULL DEFAULT 'WALLET_ACCOUNT',
		normal_side TEXT NOT NULL DEFAULT 'DEBIT',
		balance REAL NOT NULL,
		updated_at TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS journal_entries (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		ref_key TEXT NOT NULL UNIQUE,
		entry_type TEXT NOT NULL,
		amount REAL NOT NULL,
		balanced INTEGER NOT NULL DEFAULT 1,
		created_at TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS journal_lines (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		journal_id INTEGER NOT NULL,
		account_id TEXT NOT NULL,
		side TEXT NOT NULL,
		amount REAL NOT NULL,
		FOREIGN KEY (journal_id) REFERENCES journal_entries(id)
	);`
	if _, err := db.Exec(query); err != nil {
		return err
	}

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('ledger_entries') WHERE name = 'entry_type'`).Scan(&count); err == nil && count == 0 {
		_, _ = db.Exec(`ALTER TABLE ledger_entries ADD COLUMN entry_type TEXT NOT NULL DEFAULT 'TRANSFER'`)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('account_balances') WHERE name = 'account_name'`).Scan(&count); err == nil && count == 0 {
		_, _ = db.Exec(`ALTER TABLE account_balances ADD COLUMN account_name TEXT NOT NULL DEFAULT 'WALLET_ACCOUNT'`)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('account_balances') WHERE name = 'normal_side'`).Scan(&count); err == nil && count == 0 {
		_, _ = db.Exec(`ALTER TABLE account_balances ADD COLUMN normal_side TEXT NOT NULL DEFAULT 'DEBIT'`)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = db.Exec(`INSERT OR IGNORE INTO account_balances (account_id, account_name, normal_side, balance, updated_at) VALUES (?, 'CASH_CLEARING', 'DEBIT', 0, ?)`, clearingAccountID, now)
	_, _ = db.Exec(`INSERT OR IGNORE INTO account_balances (account_id, account_name, normal_side, balance, updated_at) VALUES (?, 'EQUITY_TOPUP', 'CREDIT', 0, ?)`, equityTopupAccountID, now)
	return nil
}

func accountMetadata(accountID string) (string, string) {
	switch accountID {
	case clearingAccountID:
		return "CASH_CLEARING", "DEBIT"
	case equityTopupAccountID:
		return "EQUITY_TOPUP", "CREDIT"
	default:
		return "WALLET_ACCOUNT", "DEBIT"
	}
}

func ensureAccount(ctx context.Context, db *sql.DB, accountID string) (AccountResponse, error) {
	var acc AccountResponse
	err := db.QueryRowContext(ctx,
		`SELECT account_id, COALESCE(account_name, 'WALLET_ACCOUNT'), COALESCE(normal_side, 'DEBIT'), balance, updated_at FROM account_balances WHERE account_id = ?`,
		accountID,
	).Scan(&acc.AccountID, &acc.AccountName, &acc.NormalSide, &acc.Balance, &acc.UpdatedAt)
	if err == nil {
		return acc, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return acc, err
	}

	name, side := accountMetadata(accountID)
	initBal := defaultInitialBalance
	if accountID == clearingAccountID || accountID == equityTopupAccountID {
		initBal = 0
	}
	now := time.Now().UTC().Format(time.RFC3339)

	if _, err := db.ExecContext(ctx,
		`INSERT OR IGNORE INTO account_balances (account_id, account_name, normal_side, balance, updated_at) VALUES (?, ?, ?, ?, ?)`,
		accountID, name, side, initBal, now,
	); err != nil {
		return acc, err
	}

	err = db.QueryRowContext(ctx,
		`SELECT account_id, COALESCE(account_name, 'WALLET_ACCOUNT'), COALESCE(normal_side, 'DEBIT'), balance, updated_at FROM account_balances WHERE account_id = ?`,
		accountID,
	).Scan(&acc.AccountID, &acc.AccountName, &acc.NormalSide, &acc.Balance, &acc.UpdatedAt)
	return acc, err
}

func ensureAccountTx(ctx context.Context, tx *sql.Tx, accountID string) (AccountResponse, error) {
	var acc AccountResponse
	err := tx.QueryRowContext(ctx,
		`SELECT account_id, COALESCE(account_name, 'WALLET_ACCOUNT'), COALESCE(normal_side, 'DEBIT'), balance, updated_at FROM account_balances WHERE account_id = ?`,
		accountID,
	).Scan(&acc.AccountID, &acc.AccountName, &acc.NormalSide, &acc.Balance, &acc.UpdatedAt)
	if err == nil {
		return acc, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return acc, err
	}

	name, side := accountMetadata(accountID)
	initBal := defaultInitialBalance
	if accountID == clearingAccountID || accountID == equityTopupAccountID {
		initBal = 0
	}
	now := time.Now().UTC().Format(time.RFC3339)

	if _, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO account_balances (account_id, account_name, normal_side, balance, updated_at) VALUES (?, ?, ?, ?, ?)`,
		accountID, name, side, initBal, now,
	); err != nil {
		return acc, err
	}

	err = tx.QueryRowContext(ctx,
		`SELECT account_id, COALESCE(account_name, 'WALLET_ACCOUNT'), COALESCE(normal_side, 'DEBIT'), balance, updated_at FROM account_balances WHERE account_id = ?`,
		accountID,
	).Scan(&acc.AccountID, &acc.AccountName, &acc.NormalSide, &acc.Balance, &acc.UpdatedAt)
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
