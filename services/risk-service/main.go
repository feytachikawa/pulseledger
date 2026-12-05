package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"time"
)

type EvalRequest struct {
	AccountID string  `json:"account_id"`
	Amount    float64 `json:"amount"`
}

type EvalResponse struct {
	Approved bool   `json:"approved"`
	Reason   string `json:"reason"`
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"service": "risk-service",
		})
	})

	mux.HandleFunc("POST /v1/evaluate", func(w http.ResponseWriter, r *http.Request) {
		var req EvalRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, EvalResponse{
				Approved: false,
				Reason:   "invalid json payload",
			})
			return
		}

		if req.AccountID == "" || req.Amount <= 0 {
			writeJSON(w, http.StatusUnprocessableEntity, EvalResponse{
				Approved: false,
				Reason:   "account_id and positive amount are required",
			})
			return
		}

		if req.Amount > 1000000 {
			logger.Info("transaction flagged by risk rule",
				"account_id", req.AccountID,
				"amount", req.Amount,
			)
			writeJSON(w, http.StatusOK, EvalResponse{
				Approved: false,
				Reason:   "amount exceeds automated risk threshold",
			})
			return
		}

		writeJSON(w, http.StatusOK, EvalResponse{
			Approved: true,
			Reason:   "within safe threshold",
		})
	})

	srv := &http.Server{
		Addr:              ":8081",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Info("starting risk-service", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("risk-service failed", "error", err)
		os.Exit(1)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}