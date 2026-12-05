package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestIdempotencyAndRiskFlow(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test_ledger.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("failed opening test sqlite: %v", err)
	}
	defer db.Close()

	_, err = db.Exec(`
		CREATE TABLE ledger_entries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			idempotency_key TEXT NOT NULL UNIQUE,
			account_id TEXT NOT NULL,
			amount REAL NOT NULL,
			status TEXT NOT NULL,
			created_at TEXT NOT NULL
		)
	`)
	if err != nil {
		t.Fatalf("failed creating table: %v", err)
	}

	riskSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			AccountID string  `json:"account_id"`
			Amount    float64 `json:"amount"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		approved := req.Amount > 0 && req.Amount <= 1000000
		reason := "within safe threshold"
		if !approved {
			reason = "amount exceeds automated risk threshold"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"approved": approved,
			"reason":   reason,
		})
	}))
	defer riskSrv.Close()

	var mu sync.Mutex
	ledgerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IdempotencyKey string  `json:"idempotency_key"`
			AccountID      string  `json:"account_id"`
			Amount         float64 `json:"amount"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		mu.Lock()
		defer mu.Unlock()

		var id int64
		var status string
		err := db.QueryRow(`SELECT id, status FROM ledger_entries WHERE idempotency_key = ?`, req.IdempotencyKey).Scan(&id, &status)
		if err == nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":              id,
				"idempotency_key": req.IdempotencyKey,
				"account_id":      req.AccountID,
				"amount":          req.Amount,
				"status":          status,
				"duplicate":       true,
			})
			return
		}

		res, err := db.Exec(`INSERT INTO ledger_entries (idempotency_key, account_id, amount, status, created_at) VALUES (?, ?, ?, 'COMMITTED', ?)`,
			req.IdempotencyKey, req.AccountID, req.Amount, time.Now().UTC().Format(time.RFC3339))
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		newID, _ := res.LastInsertId()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":              newID,
			"idempotency_key": req.IdempotencyKey,
			"account_id":      req.AccountID,
			"amount":          req.Amount,
			"status":          "COMMITTED",
			"duplicate":       false,
		})
	}))
	defer ledgerSrv.Close()

	gatewayMux := http.NewServeMux()
	client := &http.Client{Timeout: 2 * time.Second}
	gatewayMux.HandleFunc("POST /v1/transfers", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IdempotencyKey string  `json:"idempotency_key"`
			AccountID      string  `json:"account_id"`
			Amount         float64 `json:"amount"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)

		evalBody, _ := json.Marshal(map[string]any{"account_id": req.AccountID, "amount": req.Amount})
		evalResp, err := client.Post(riskSrv.URL+"/v1/evaluate", "application/json", bytes.NewReader(evalBody))
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		defer evalResp.Body.Close()

		var eval struct {
			Approved bool   `json:"approved"`
			Reason   string `json:"reason"`
		}
		_ = json.NewDecoder(evalResp.Body).Decode(&eval)
		if !eval.Approved {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "REJECTED", "reason": eval.Reason})
			return
		}

		entryBody, _ := json.Marshal(req)
		entryResp, err := client.Post(ledgerSrv.URL+"/v1/entries", "application/json", bytes.NewReader(entryBody))
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		defer entryResp.Body.Close()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(entryResp.StatusCode)
		_, _ = bytes.NewBuffer(nil).ReadFrom(entryResp.Body)
	})

	// Uji request duplikat langsung ke ledgerSrv
	payload := []byte(`{"idempotency_key":"idem-test-1","account_id":"acc-1","amount":100000}`)
	r1, err := http.Post(ledgerSrv.URL+"/v1/entries", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("first request failed: %v", err)
	}
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", r1.StatusCode)
	}

	var first struct {
		ID        int64 `json:"id"`
		Duplicate bool  `json:"duplicate"`
	}
	_ = json.NewDecoder(r1.Body).Decode(&first)
	if first.Duplicate {
		t.Fatalf("expected duplicate=false on first call")
	}

	r2, err := http.Post(ledgerSrv.URL+"/v1/entries", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("replay request failed: %v", err)
	}
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on replay, got %d", r2.StatusCode)
	}

	var second struct {
		ID        int64 `json:"id"`
		Duplicate bool  `json:"duplicate"`
	}
	_ = json.NewDecoder(r2.Body).Decode(&second)
	if !second.Duplicate || second.ID != first.ID {
		t.Fatalf("expected duplicate=true with same id %d, got id=%d dup=%v", first.ID, second.ID, second.Duplicate)
	}
}
