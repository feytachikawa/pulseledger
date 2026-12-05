package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"
)

type TransferRequest struct {
	IdempotencyKey string  `json:"idempotency_key"`
	AccountID      string  `json:"account_id"`
	Amount         float64 `json:"amount"`
}

type RiskEvalResponse struct {
	Approved bool   `json:"approved"`
	Reason   string `json:"reason"`
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	riskURL := envOrDefault("RISK_SERVICE_URL", "http://localhost:8081")
	ledgerURL := envOrDefault("LEDGER_SERVICE_URL", "http://localhost:8082")

	httpClient := &http.Client{
		Timeout: 2 * time.Second,
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"service": "api-gateway",
		})
	})

	mux.HandleFunc("POST /v1/transfers", func(w http.ResponseWriter, r *http.Request) {
		reqID := fmt.Sprintf("req-%d", time.Now().UnixNano())
		w.Header().Set("X-Request-ID", reqID)

		var req TransferRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error":      "invalid json payload",
				"request_id": reqID,
			})
			return
		}

		riskEval, err := evaluateRisk(r.Context(), httpClient, riskURL, reqID, req)
		if err != nil {
			logger.Error("risk-service call failed", "request_id", reqID, "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error":      "risk service unavailable",
				"request_id": reqID,
			})
			return
		}
		if !riskEval.Approved {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"status":     "REJECTED",
				"reason":     riskEval.Reason,
				"request_id": reqID,
			})
			return
		}

		ledgerResp, statusCode, err := createLedgerEntry(r.Context(), httpClient, ledgerURL, reqID, req)
		if err != nil {
			logger.Error("ledger-service call failed", "request_id", reqID, "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error":      "ledger service unavailable",
				"request_id": reqID,
			})
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		_, _ = w.Write(ledgerResp)
	})

	srv := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Info("starting api-gateway", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("api-gateway failed", "error", err)
		os.Exit(1)
	}
}

func evaluateRisk(ctx context.Context, client *http.Client, baseURL, reqID string, req TransferRequest) (RiskEvalResponse, error) {
	var out RiskEvalResponse
	body, err := json.Marshal(map[string]any{
		"account_id": req.AccountID,
		"amount":     req.Amount,
	})
	if err != nil {
		return out, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/evaluate", bytes.NewReader(body))
	if err != nil {
		return out, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Request-ID", reqID)

	resp, err := client.Do(httpReq)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()

	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return out, err
	}
	return out, nil
}

func createLedgerEntry(ctx context.Context, client *http.Client, baseURL, reqID string, req TransferRequest) ([]byte, int, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, 0, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/entries", bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Request-ID", reqID)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	buf := new(bytes.Buffer)
	_, err = buf.ReadFrom(resp.Body)
	return buf.Bytes(), resp.StatusCode, err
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