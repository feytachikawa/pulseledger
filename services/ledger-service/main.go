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
	settlementBankAccID   = "1010"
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

type SettleClearingRequest struct {
	Amount float64 `json:"amount"` // jika <= 0, settle seluruh saldo positif pada akun 1000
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

type LedgerLegRow struct {
	LineID         int64   `json:"line_id"`
	EntryID        int64   `json:"entry_id"`
	IdempotencyKey string  `json:"idempotency_key"`
	EntryType      string  `json:"entry_type"`
	Side           string  `json:"side"` // DEBIT or CREDIT
	AccountID      string  `json:"account_id"`
	AccountName    string  `json:"account_name"`
	AccountType    string  `json:"account_type"`
	Amount         float64 `json:"amount"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"created_at"`
}

type AccountResponse struct {
	AccountID   string  `json:"account_id"`
	AccountName string  `json:"account_name"`
	AccountType string  `json:"account_type"`
	NormalSide  string  `json:"normal_side"`
	Balance     float64 `json:"balance"`
	UpdatedAt   string  `json:"updated_at"`
}

type TrialBalanceRow struct {
	AccountID      string  `json:"account_id"`
	AccountName    string  `json:"account_name"`
	AccountType    string  `json:"account_type"`
	NormalSide     string  `json:"normal_side"`
	TotalDebit     float64 `json:"total_debit"`
	TotalCredit    float64 `json:"total_credit"`
	DebitBalance   float64 `json:"debit_balance"`
	CreditBalance  float64 `json:"credit_balance"`
	ComputedBal    float64 `json:"computed_balance"`
	StoredBalance  float64 `json:"stored_balance"`
	Balance        float64 `json:"balance"`
	Reconciled     bool    `json:"reconciled"`
	NormalPosition bool    `json:"normal_position"`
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

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed starting transaction"})
			return
		}
		defer tx.Rollback()

		acc, err := ensureAccountWithOpeningTx(r.Context(), tx, accountID)
		if err != nil {
			logger.Error("failed fetching account", "account_id", accountID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed loading account"})
			return
		}

		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed committing account init"})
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
		if req.AccountID == "" || !isValidPositiveAmount(req.Amount) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "account_id and positive finite amount are required"})
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed starting transaction"})
			return
		}
		defer tx.Rollback()

		acc, err := ensureAccountWithOpeningTx(r.Context(), tx, req.AccountID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed loading account"})
			return
		}
		eqAcc, err := ensureAccountWithOpeningTx(r.Context(), tx, equityTopupAccountID)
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

		journalID, err := insertBalancedJournalTx(r.Context(), tx, entryID, idemKey, "TOPUP", req.Amount, now, lines)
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

	mux.HandleFunc("POST /v1/clearing/settle", func(w http.ResponseWriter, r *http.Request) {
		var req SettleClearingRequest
		if r.Body != nil && r.ContentLength != 0 {
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
				return
			}
		}
		if math.IsNaN(req.Amount) || math.IsInf(req.Amount, 0) || req.Amount < 0 {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "amount cannot be negative"})
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed starting transaction"})
			return
		}
		defer tx.Rollback()

		clrAcc, err := ensureAccountWithOpeningTx(r.Context(), tx, clearingAccountID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed loading clearing account"})
			return
		}
		bankAcc, err := ensureAccountWithOpeningTx(r.Context(), tx, settlementBankAccID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed loading settlement bank account"})
			return
		}

		settleAmt := req.Amount
		if settleAmt == 0 {
			settleAmt = clrAcc.Balance
		}
		if settleAmt <= 0 || clrAcc.Balance < settleAmt {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"status":           "NOTHING_TO_SETTLE",
				"error":            "clearing account balance is insufficient for settlement",
				"clearing_balance": clrAcc.Balance,
				"requested_settle": settleAmt,
			})
			return
		}

		lines := []JournalLineDTO{
			{AccountID: bankAcc.AccountID, AccountName: bankAcc.AccountName, Side: "DEBIT", Amount: settleAmt},
			{AccountID: clrAcc.AccountID, AccountName: clrAcc.AccountName, Side: "CREDIT", Amount: settleAmt},
		}
		if err := validateBalancedJournal(lines); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"status": "UNBALANCED_JOURNAL",
				"error":  err.Error(),
			})
			return
		}

		now := time.Now().UTC().Format(time.RFC3339)
		newClrBal := clrAcc.Balance - settleAmt
		newBankBal := bankAcc.Balance + settleAmt

		if _, err := tx.ExecContext(r.Context(),
			`UPDATE account_balances SET balance = ?, updated_at = ? WHERE account_id = ?`,
			newClrBal, now, clrAcc.AccountID,
		); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed updating clearing balance"})
			return
		}
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE account_balances SET balance = ?, updated_at = ? WHERE account_id = ?`,
			newBankBal, now, bankAcc.AccountID,
		); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed updating settlement bank balance"})
			return
		}

		settleKey := "settle-1000-" + time.Now().UTC().Format("20060102150405.000000000")
		res, err := tx.ExecContext(r.Context(),
			`INSERT INTO ledger_entries (idempotency_key, account_id, entry_type, amount, status, created_at) VALUES (?, ?, 'CLEARING_SETTLEMENT', ?, 'COMMITTED', ?)`,
			settleKey, clearingAccountID, settleAmt, now,
		)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed recording settlement entry"})
			return
		}
		entryID, _ := res.LastInsertId()

		journalID, err := insertBalancedJournalTx(r.Context(), tx, entryID, settleKey, "CLEARING_SETTLEMENT", settleAmt, now, lines)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed recording settlement journal"})
			return
		}

		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed committing settlement"})
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"entry_id":           entryID,
			"journal_id":         journalID,
			"idempotency_key":    settleKey,
			"entry_type":         "CLEARING_SETTLEMENT",
			"settled_amount":     settleAmt,
			"clearing_balance":   newClrBal,
			"settlement_balance": newBankBal,
			"balanced":           true,
			"status":             "COMMITTED",
			"created_at":         now,
			"lines":              lines,
		})
	})

	mux.HandleFunc("GET /v1/trial-balance", func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.QueryContext(r.Context(), `
			SELECT
				a.account_id,
				a.account_name,
				COALESCE(a.account_type, 'ASSET'),
				a.normal_side,
				a.balance,
				COALESCE(SUM(CASE WHEN jl.side = 'DEBIT' THEN jl.amount ELSE 0 END), 0) AS total_debit,
				COALESCE(SUM(CASE WHEN jl.side = 'CREDIT' THEN jl.amount ELSE 0 END), 0) AS total_credit
			FROM account_balances a
			LEFT JOIN journal_lines jl ON jl.account_id = a.account_id
			GROUP BY a.account_id, a.account_name, a.account_type, a.normal_side, a.balance
			ORDER BY a.account_id ASC
		`)
		if err != nil {
			logger.Error("failed querying trial balance", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed computing trial balance"})
			return
		}
		defer rows.Close()

		accounts := make([]TrialBalanceRow, 0)
		var grandDebit, grandCredit, sumDebitBal, sumCreditBal float64
		allReconciled := true
		allNormal := true

		for rows.Next() {
			var row TrialBalanceRow
			if err := rows.Scan(
				&row.AccountID, &row.AccountName, &row.AccountType, &row.NormalSide,
				&row.StoredBalance, &row.TotalDebit, &row.TotalCredit,
			); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed scanning trial balance"})
				return
			}

			if strings.EqualFold(row.NormalSide, "CREDIT") {
				row.ComputedBal = row.TotalCredit - row.TotalDebit
			} else {
				row.NormalSide = "DEBIT"
				row.ComputedBal = row.TotalDebit - row.TotalCredit
			}

			if row.ComputedBal >= 0 {
				if row.NormalSide == "CREDIT" {
					row.CreditBalance = row.ComputedBal
				} else {
					row.DebitBalance = row.ComputedBal
				}
				row.NormalPosition = true
			} else {
				if row.NormalSide == "CREDIT" {
					row.DebitBalance = math.Abs(row.ComputedBal)
				} else {
					row.CreditBalance = math.Abs(row.ComputedBal)
				}
				row.NormalPosition = false
				allNormal = false
			}

			row.Balance = row.ComputedBal
			row.Reconciled = math.Abs(row.ComputedBal-row.StoredBalance) < 1e-6
			if !row.Reconciled {
				allReconciled = false
			}

			grandDebit += row.TotalDebit
			grandCredit += row.TotalCredit
			sumDebitBal += row.DebitBalance
			sumCreditBal += row.CreditBalance
			accounts = append(accounts, row)
		}

		journalVariance := math.Abs(grandDebit - grandCredit)
		tbVariance := math.Abs(sumDebitBal - sumCreditBal)
		writeJSON(w, http.StatusOK, map[string]any{
			"balanced":         journalVariance < 1e-6 && tbVariance < 1e-6,
			"journal_balanced": journalVariance < 1e-6,
			"tb_balanced":      tbVariance < 1e-6,
			"all_reconciled":   allReconciled,
			"all_normal_sides": allNormal,
			"variance":         journalVariance,
			"tb_variance":      tbVariance,
			"total_debit":      grandDebit,
			"total_credit":     grandCredit,
			"sum_debit_bal":    sumDebitBal,
			"sum_credit_bal":   sumCreditBal,
			"accounts":         accounts,
		})
	})

	mux.HandleFunc("GET /v1/reconciliation", func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.QueryContext(r.Context(), `
			SELECT
				a.account_id,
				a.account_name,
				COALESCE(a.account_type, 'ASSET'),
				a.normal_side,
				a.balance,
				COALESCE(SUM(CASE WHEN jl.side = 'DEBIT' THEN jl.amount ELSE 0 END), 0) AS total_debit,
				COALESCE(SUM(CASE WHEN jl.side = 'CREDIT' THEN jl.amount ELSE 0 END), 0) AS total_credit
			FROM account_balances a
			LEFT JOIN journal_lines jl ON jl.account_id = a.account_id
			GROUP BY a.account_id, a.account_name, a.account_type, a.normal_side, a.balance
			ORDER BY a.account_id ASC
		`)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed computing reconciliation"})
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		var totalDebit, totalCredit, unsettledClearing float64
		reconciledCount := 0

		for rows.Next() {
			var accID, accName, accType, normSide string
			var storedBal, totDeb, totCred float64
			if err := rows.Scan(&accID, &accName, &accType, &normSide, &storedBal, &totDeb, &totCred); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed scanning reconciliation"})
				return
			}
			var computedBal float64
			if strings.EqualFold(normSide, "CREDIT") {
				computedBal = totCred - totDeb
			} else {
				computedBal = totDeb - totCred
			}
			diff := math.Abs(computedBal - storedBal)
			ok := diff < 1e-6
			if ok {
				reconciledCount++
			}
			if accID == clearingAccountID {
				unsettledClearing = computedBal
			}
			totalDebit += totDeb
			totalCredit += totCred

			items = append(items, map[string]any{
				"account_id":       accID,
				"account_name":     accName,
				"account_type":     accType,
				"normal_side":      normSide,
				"stored_balance":   storedBal,
				"computed_balance": computedBal,
				"discrepancy":      diff,
				"reconciled":       ok,
			})
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"journal_balanced":   math.Abs(totalDebit-totalCredit) < 1e-6,
			"total_debit":        totalDebit,
			"total_credit":       totalCredit,
			"total_accounts":     len(items),
			"reconciled_count":   reconciledCount,
			"all_reconciled":     reconciledCount == len(items),
			"unsettled_clearing": unsettledClearing,
			"accounts":           items,
		})
	})

	mux.HandleFunc("GET /v1/entries", func(w http.ResponseWriter, r *http.Request) {
		allTime := r.URL.Query().Get("all_time") == "true"
		fromStr := strings.TrimSpace(r.URL.Query().Get("from_date"))
		toStr := strings.TrimSpace(r.URL.Query().Get("to_date"))
		sideFilter := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("side")))
		if sideFilter == "" {
			sideFilter = "ALL"
		}
		if sideFilter != "ALL" && sideFilter != "DEBIT" && sideFilter != "CREDIT" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid side filter (use ALL, DEBIT, or CREDIT)"})
			return
		}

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
			if hasFrom && hasTo && fromTime.After(toTime) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "from_date cannot be after to_date"})
				return
			}
		}

		rows, err := db.QueryContext(r.Context(), `
			SELECT
				jl.id,
				COALESCE(jl.entry_id, le.id, 0),
				je.ref_key,
				je.entry_type,
				jl.side,
				jl.account_id,
				COALESCE(a.account_name, jl.account_id),
				COALESCE(a.account_type, 'ASSET'),
				jl.amount,
				COALESCE(le.status, 'COMMITTED'),
				je.created_at
			FROM journal_lines jl
			JOIN journal_entries je ON je.id = jl.journal_id
			LEFT JOIN ledger_entries le ON le.idempotency_key = je.ref_key
			LEFT JOIN account_balances a ON a.account_id = jl.account_id
			ORDER BY jl.id DESC
			LIMIT 400
		`)
		if err != nil {
			logger.Error("failed querying journal lines", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "database query error"})
			return
		}
		defer rows.Close()

		legs := make([]LedgerLegRow, 0)
		var totalDebit, totalCredit, cashInflow, cashOutflow, settledAmount float64

		for rows.Next() {
			var leg LedgerLegRow
			if err := rows.Scan(
				&leg.LineID, &leg.EntryID, &leg.IdempotencyKey, &leg.EntryType,
				&leg.Side, &leg.AccountID, &leg.AccountName, &leg.AccountType,
				&leg.Amount, &leg.Status, &leg.CreatedAt,
			); err != nil {
				logger.Error("failed scanning journal line", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "database scan error"})
				return
			}

			if !allTime && (hasFrom || hasTo) {
				created, err := time.Parse(time.RFC3339, leg.CreatedAt)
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

			if leg.Side == "DEBIT" {
				totalDebit += leg.Amount
			} else if leg.Side == "CREDIT" {
				totalCredit += leg.Amount
			}

			if leg.EntryType == "TOPUP" && leg.Side == "DEBIT" && leg.AccountID != clearingAccountID && leg.AccountID != settlementBankAccID && leg.AccountID != equityTopupAccountID {
				cashInflow += leg.Amount
			}
			if leg.EntryType == "TRANSFER" && leg.Side == "CREDIT" && leg.AccountID != clearingAccountID && leg.AccountID != settlementBankAccID && leg.AccountID != equityTopupAccountID {
				cashOutflow += leg.Amount
			}
			if leg.EntryType == "CLEARING_SETTLEMENT" && leg.Side == "DEBIT" && leg.AccountID == settlementBankAccID {
				settledAmount += leg.Amount
			}

			if sideFilter != "ALL" && leg.Side != sideFilter {
				continue
			}
			legs = append(legs, leg)
		}

		entries := make([]EntryResponse, 0, len(legs))
		for _, lg := range legs {
			entries = append(entries, EntryResponse{
				ID:             lg.LineID,
				IdempotencyKey: lg.IdempotencyKey,
				AccountID:      lg.AccountID,
				EntryType:      lg.EntryType,
				Direction:      lg.Side,
				Amount:         lg.Amount,
				Balanced:       true,
				Status:         lg.Status,
				CreatedAt:      lg.CreatedAt,
			})
		}

		variance := math.Abs(totalDebit - totalCredit)
		writeJSON(w, http.StatusOK, map[string]any{
			"count":          len(legs),
			"side_filter":    sideFilter,
			"all_time":       allTime || (!hasFrom && !hasTo),
			"from_date":      fromStr,
			"to_date":        toStr,
			"balanced":       variance < 1e-6,
			"variance":       variance,
			"total_debit":    totalDebit,
			"total_credit":   totalCredit,
			"cash_inflow":    cashInflow,
			"cash_outflow":   cashOutflow,
			"settled_amount": settledAmount,
			"net_cashflow":   cashInflow - cashOutflow,
			"net_flow":       cashInflow - cashOutflow,
			"legs":           legs,
			"entries":        entries,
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
		item.Lines, _ = fetchJournalLinesByKey(r.Context(), db, item.IdempotencyKey)
		if len(item.Lines) > 0 {
			item.Direction = item.Lines[0].Side
		}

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

		if req.IdempotencyKey == "" || req.AccountID == "" || !isValidPositiveAmount(req.Amount) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
				"error": "idempotency_key, account_id, and positive finite amount are required",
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
			existing.Lines, _ = fetchJournalLinesByKey(r.Context(), db, existing.IdempotencyKey)
			if len(existing.Lines) > 0 {
				existing.Direction = existing.Lines[0].Side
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

		acc, err := ensureAccountWithOpeningTx(r.Context(), tx, req.AccountID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed loading account balance"})
			return
		}
		clrAcc, err := ensureAccountWithOpeningTx(r.Context(), tx, clearingAccountID)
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

		journalID, err := insertBalancedJournalTx(r.Context(), tx, id, req.IdempotencyKey, "TRANSFER", req.Amount, createdAt, lines)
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

func isValidPositiveAmount(amt float64) bool {
	return !math.IsNaN(amt) && !math.IsInf(amt, 0) && amt > 0
}

func validateBalancedJournal(lines []JournalLineDTO) error {
	if len(lines) < 2 {
		return errors.New("double-entry journal requires at least two lines")
	}
	var sumDebit, sumCredit float64
	for _, ln := range lines {
		if !isValidPositiveAmount(ln.Amount) {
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

func insertBalancedJournalTx(ctx context.Context, tx *sql.Tx, entryID int64, refKey, entryType string, amount float64, createdAt string, lines []JournalLineDTO) (int64, error) {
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
			`INSERT INTO journal_lines (journal_id, entry_id, account_id, side, amount) VALUES (?, ?, ?, ?, ?)`,
			journalID, entryID, ln.AccountID, ln.Side, ln.Amount,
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
		account_type TEXT NOT NULL DEFAULT 'ASSET',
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
		entry_id INTEGER NOT NULL DEFAULT 0,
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
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('account_balances') WHERE name = 'account_type'`).Scan(&count); err == nil && count == 0 {
		_, _ = db.Exec(`ALTER TABLE account_balances ADD COLUMN account_type TEXT NOT NULL DEFAULT 'ASSET'`)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('account_balances') WHERE name = 'normal_side'`).Scan(&count); err == nil && count == 0 {
		_, _ = db.Exec(`ALTER TABLE account_balances ADD COLUMN normal_side TEXT NOT NULL DEFAULT 'DEBIT'`)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('journal_lines') WHERE name = 'entry_id'`).Scan(&count); err == nil && count == 0 {
		_, _ = db.Exec(`ALTER TABLE journal_lines ADD COLUMN entry_id INTEGER NOT NULL DEFAULT 0`)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = db.Exec(`INSERT OR IGNORE INTO account_balances (account_id, account_name, account_type, normal_side, balance, updated_at) VALUES (?, 'CASH_CLEARING', 'ASSET', 'DEBIT', 0, ?)`, clearingAccountID, now)
	_, _ = db.Exec(`INSERT OR IGNORE INTO account_balances (account_id, account_name, account_type, normal_side, balance, updated_at) VALUES (?, 'SETTLEMENT_BANK', 'ASSET', 'DEBIT', 0, ?)`, settlementBankAccID, now)
	_, _ = db.Exec(`INSERT OR IGNORE INTO account_balances (account_id, account_name, account_type, normal_side, balance, updated_at) VALUES (?, 'EQUITY_TOPUP', 'EQUITY', 'CREDIT', 0, ?)`, equityTopupAccountID, now)

	// Perbaikan migrasi metadata akun sistem yang sudah ada dari skema lama
	_, _ = db.Exec(`UPDATE account_balances SET account_name = 'CASH_CLEARING', account_type = 'ASSET', normal_side = 'DEBIT' WHERE account_id = ?`, clearingAccountID)
	_, _ = db.Exec(`UPDATE account_balances SET account_name = 'SETTLEMENT_BANK', account_type = 'ASSET', normal_side = 'DEBIT' WHERE account_id = ?`, settlementBankAccID)
	_, _ = db.Exec(`UPDATE account_balances SET account_name = 'EQUITY_TOPUP', account_type = 'EQUITY', normal_side = 'CREDIT' WHERE account_id = ?`, equityTopupAccountID)
	return nil
}

func accountMetadata(accountID string) (string, string, string) {
	switch accountID {
	case clearingAccountID:
		return "CASH_CLEARING", "ASSET", "DEBIT"
	case settlementBankAccID:
		return "SETTLEMENT_BANK", "ASSET", "DEBIT"
	case equityTopupAccountID:
		return "EQUITY_TOPUP", "EQUITY", "CREDIT"
	default:
		return "WALLET_ACCOUNT", "ASSET", "DEBIT"
	}
}

func ensureAccount(ctx context.Context, db *sql.DB, accountID string) (AccountResponse, error) {
	var acc AccountResponse
	err := db.QueryRowContext(ctx,
		`SELECT account_id, COALESCE(account_name, 'WALLET_ACCOUNT'), COALESCE(account_type, 'ASSET'), COALESCE(normal_side, 'DEBIT'), balance, updated_at FROM account_balances WHERE account_id = ?`,
		accountID,
	).Scan(&acc.AccountID, &acc.AccountName, &acc.AccountType, &acc.NormalSide, &acc.Balance, &acc.UpdatedAt)
	return acc, err
}

func ensureAccountWithOpeningTx(ctx context.Context, tx *sql.Tx, accountID string) (AccountResponse, error) {
	var acc AccountResponse
	err := tx.QueryRowContext(ctx,
		`SELECT account_id, COALESCE(account_name, 'WALLET_ACCOUNT'), COALESCE(account_type, 'ASSET'), COALESCE(normal_side, 'DEBIT'), balance, updated_at FROM account_balances WHERE account_id = ?`,
		accountID,
	).Scan(&acc.AccountID, &acc.AccountName, &acc.AccountType, &acc.NormalSide, &acc.Balance, &acc.UpdatedAt)
	if err == nil {
		return acc, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return acc, err
	}

	name, accType, side := accountMetadata(accountID)
	initBal := defaultInitialBalance
	if accountID == clearingAccountID || accountID == settlementBankAccID || accountID == equityTopupAccountID {
		initBal = 0
	}
	now := time.Now().UTC().Format(time.RFC3339)

	if _, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO account_balances (account_id, account_name, account_type, normal_side, balance, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		accountID, name, accType, side, initBal, now,
	); err != nil {
		return acc, err
	}

	if initBal > 0 {
		eqName, eqType, _ := accountMetadata(equityTopupAccountID)
		_, _ = tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO account_balances (account_id, account_name, account_type, normal_side, balance, updated_at) VALUES (?, ?, ?, 'CREDIT', 0, ?)`,
			equityTopupAccountID, eqName, eqType, now,
		)
		_, _ = tx.ExecContext(ctx,
			`UPDATE account_balances SET balance = balance + ?, updated_at = ? WHERE account_id = ?`,
			initBal, now, equityTopupAccountID,
		)

		openKey := "opening-" + accountID
		res, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO ledger_entries (idempotency_key, account_id, entry_type, amount, status, created_at) VALUES (?, ?, 'OPENING_BALANCE', ?, 'COMMITTED', ?)`,
			openKey, accountID, initBal, now,
		)
		if err == nil {
			entryID, _ := res.LastInsertId()
			lines := []JournalLineDTO{
				{AccountID: accountID, AccountName: name, Side: "DEBIT", Amount: initBal},
				{AccountID: equityTopupAccountID, AccountName: eqName, Side: "CREDIT", Amount: initBal},
			}
			if validateBalancedJournal(lines) == nil {
				_, _ = insertBalancedJournalTx(ctx, tx, entryID, openKey, "OPENING_BALANCE", initBal, now, lines)
			}
		}
	}

	err = tx.QueryRowContext(ctx,
		`SELECT account_id, COALESCE(account_name, 'WALLET_ACCOUNT'), COALESCE(account_type, 'ASSET'), COALESCE(normal_side, 'DEBIT'), balance, updated_at FROM account_balances WHERE account_id = ?`,
		accountID,
	).Scan(&acc.AccountID, &acc.AccountName, &acc.AccountType, &acc.NormalSide, &acc.Balance, &acc.UpdatedAt)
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
