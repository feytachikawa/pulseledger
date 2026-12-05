package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type EvalRequest struct {
	AccountID string   `json:"account_id"`
	Amount    float64  `json:"amount"`
	MaxAmount *float64 `json:"max_amount,omitempty"`
}

type EvalResponse struct {
	Approved  bool    `json:"approved"`
	Reason    string  `json:"reason"`
	Threshold float64 `json:"threshold"`
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	defaultMaxAmount := envFloatOrDefault("RISK_MAX_AMOUNT", 1000000)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"service": "risk-service",
		})
	})

	mux.HandleFunc("POST /v1/evaluate", func(w http.ResponseWriter, r *http.Request) {
		reqID := r.Header.Get("X-Request-ID")
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MB

		var req EvalRequest
		dec := json.NewDecoder(r.Body)
		if err := dec.Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, EvalResponse{
				Approved:  false,
				Reason:    "invalid json payload",
				Threshold: defaultMaxAmount,
			})
			return
		}
		if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, EvalResponse{
				Approved:  false,
				Reason:    "trailing data in json payload",
				Threshold: defaultMaxAmount,
			})
			return
		}

		threshold := defaultMaxAmount
		if req.MaxAmount != nil {
			if math.IsNaN(*req.MaxAmount) || math.IsInf(*req.MaxAmount, 0) || *req.MaxAmount <= 0 {
				writeJSON(w, http.StatusUnprocessableEntity, EvalResponse{
					Approved:  false,
					Reason:    "max_amount must be a positive finite number",
					Threshold: defaultMaxAmount,
				})
				return
			}
			threshold = *req.MaxAmount
		}

		req.AccountID = strings.TrimSpace(req.AccountID)
		if req.AccountID == "" || math.IsNaN(req.Amount) || math.IsInf(req.Amount, 0) || req.Amount <= 0 {
			writeJSON(w, http.StatusUnprocessableEntity, EvalResponse{
				Approved:  false,
				Reason:    "account_id and positive amount are required",
				Threshold: threshold,
			})
			return
		}

		if req.Amount > threshold {
			logger.Info("transaction flagged by risk rule",
				"request_id", reqID,
				"account_id", req.AccountID,
				"amount", req.Amount,
				"threshold", threshold,
			)
			writeJSON(w, http.StatusOK, EvalResponse{
				Approved:  false,
				Reason:    "amount exceeds automated risk threshold",
				Threshold: threshold,
			})
			return
		}

		writeJSON(w, http.StatusOK, EvalResponse{
			Approved:  true,
			Reason:    "within safe threshold",
			Threshold: threshold,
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
		logger.Info("starting risk-service", "addr", srv.Addr, "default_threshold", defaultMaxAmount)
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

func envFloatOrDefault(key string, fallback float64) float64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return fallback
	}
	return v
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
