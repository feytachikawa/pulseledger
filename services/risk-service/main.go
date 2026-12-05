package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("starting risk-service", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("risk-service failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down risk-service gracefully")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("risk-service forced shutdown", "error", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}