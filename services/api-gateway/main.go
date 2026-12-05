package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const (
	serviceVersion = "0.2.0"
	versioningSpec = "SemVer 2.0.0 (MAJOR.MINOR.PATCH)"
)

type ReleaseEntry struct {
	Version string   `json:"version"`
	Type    string   `json:"type"`
	Summary string   `json:"summary"`
	Changes []string `json:"changes"`
}

type VersionInfoResponse struct {
	Service        string         `json:"service"`
	Version        string         `json:"version"`
	VersioningSpec string         `json:"versioning_spec"`
	LatestRelease  ReleaseEntry   `json:"latest_release"`
	Releases       []ReleaseEntry `json:"releases"`
}

type TransferRequest struct {
	IdempotencyKey string  `json:"idempotency_key"`
	AccountID      string  `json:"account_id"`
	Amount         float64 `json:"amount"`
}

type RiskEvalResponse struct {
	Approved bool   `json:"approved"`
	Reason   string `json:"reason"`
}

func buildReleaseHistory() []ReleaseEntry {
	return []ReleaseEntry{
		{
			Version: "v0.2.0",
			Type:    "MINOR (Backward-Compatible Feature & Hardening)",
			Summary: "Interactive Web Playground, ledger read endpoints, graceful shutdown, and integration tests.",
			Changes: []string{
				"Added interactive browser UI at GET / with one-click presets and ledger inspection.",
				"Added GET /v1/entries and GET /v1/entries/{idempotency_key} for transaction auditing.",
				"Implemented graceful shutdown using signal.NotifyContext and http.Server.Shutdown.",
				"Added automated integration tests in integration_test.go using temporary SQLite databases.",
			},
		},
		{
			Version: "v0.1.0",
			Type:    "INITIAL RELEASE",
			Summary: "Core three-service architecture with idempotent persistence and automated risk check.",
			Changes: []string{
				"Built api-gateway (:8080) with X-Request-ID correlation header and 2s downstream timeout.",
				"Built risk-service (:8081) to evaluate transfer amounts against automated risk thresholds.",
				"Built ledger-service (:8082) backed by SQLite with idempotency_key deduplication.",
			},
		},
	}
}

const demoUIHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>PulseLedger — Microservices Playground</title>
  <style>
    :root {
      --bg: #0f1419;
      --panel: #182028;
      --border: #2b3744;
      --text: #e6edf3;
      --muted: #9aa7b5;
      --accent: #3b82f6;
      --accent-hover: #2563eb;
      --ok: #22c55e;
      --warn: #f59e0b;
      --err: #ef4444;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      font-family: ui-sans-serif, system-ui, -apple-system, Segoe UI, Roboto, sans-serif;
      background: var(--bg);
      color: var(--text);
      line-height: 1.5;
    }
    .container {
      max-width: 960px;
      margin: 32px auto;
      padding: 0 20px;
    }
    .header {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: center;
      gap: 14px;
      margin-bottom: 22px;
    }
    h1 { margin: 0; font-size: 1.5rem; }
    .subtitle { color: var(--muted); font-size: 0.92rem; margin-top: 4px; }
    .version-pill {
      display: inline-flex;
      align-items: center;
      gap: 8px;
      background: var(--panel);
      border: 1px solid var(--border);
      padding: 8px 12px;
      border-radius: 999px;
      font-size: 0.84rem;
    }
    .version-tag {
      background: rgba(34, 197, 94, 0.16);
      color: #86efac;
      font-weight: 700;
      padding: 2px 8px;
      border-radius: 999px;
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    }
    .topo {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
      gap: 12px;
      margin-bottom: 20px;
    }
    .node {
      background: var(--panel);
      border: 1px solid var(--border);
      border-radius: 10px;
      padding: 14px;
    }
    .node-title { font-weight: 600; font-size: 0.95rem; }
    .node-meta { color: var(--muted); font-size: 0.82rem; margin-top: 4px; }
    .badge {
      display: inline-block;
      margin-top: 8px;
      font-size: 0.75rem;
      padding: 2px 8px;
      border-radius: 999px;
      background: rgba(59, 130, 246, 0.15);
      color: #93c5fd;
    }
    .card {
      background: var(--panel);
      border: 1px solid var(--border);
      border-radius: 12px;
      padding: 20px;
      margin-bottom: 20px;
    }
    .card-header {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: center;
      gap: 10px;
      margin-bottom: 12px;
    }
    .card-title { margin: 0; font-size: 1.05rem; }
    .semver-note {
      color: var(--muted);
      font-size: 0.82rem;
      margin-bottom: 14px;
    }
    .change-list {
      margin: 8px 0 0;
      padding-left: 18px;
      color: var(--text);
      font-size: 0.9rem;
    }
    .change-list li { margin-bottom: 6px; }
    .grid-form {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
      gap: 12px;
      margin-bottom: 14px;
    }
    label {
      display: block;
      font-size: 0.82rem;
      color: var(--muted);
      margin-bottom: 6px;
    }
    input {
      width: 100%;
      padding: 10px 12px;
      border-radius: 8px;
      border: 1px solid var(--border);
      background: #10161c;
      color: var(--text);
      font-size: 0.92rem;
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      gap: 10px;
    }
    button {
      border: none;
      border-radius: 8px;
      padding: 10px 14px;
      font-size: 0.88rem;
      font-weight: 600;
      cursor: pointer;
      color: #fff;
      background: var(--accent);
    }
    button:hover { background: var(--accent-hover); }
    button.secondary { background: #263240; color: var(--text); border: 1px solid var(--border); }
    button.secondary:hover { background: #303f50; }
    .meta-bar {
      display: flex;
      flex-wrap: wrap;
      gap: 16px;
      font-size: 0.84rem;
      color: var(--muted);
      margin-bottom: 10px;
    }
    pre {
      margin: 0;
      padding: 14px;
      border-radius: 8px;
      background: #0b0f13;
      border: 1px solid var(--border);
      overflow-x: auto;
      font-size: 0.86rem;
    }
    .status-ok { color: var(--ok); font-weight: 700; }
    .status-warn { color: var(--warn); font-weight: 700; }
    .status-err { color: var(--err); font-weight: 700; }
  </style>
</head>
<body>
  <div class="container">
    <div class="header">
      <div>
        <h1>PulseLedger Playground</h1>
        <div class="subtitle">Interactive test console &amp; release telemetry for Go Microservices</div>
      </div>
      <div class="version-pill">
        <span>Release</span>
        <span class="version-tag" id="headerVersion">v0.2.0</span>
        <span style="color: var(--muted);">SemVer</span>
      </div>
    </div>

    <div class="topo">
      <div class="node">
        <div class="node-title">1. api-gateway (:8080)</div>
        <div class="node-meta">Entry point, X-Request-ID, 2s timeout, /v1/version</div>
        <span class="badge">Orchestrator</span>
      </div>
      <div class="node">
        <div class="node-title">2. risk-service (:8081)</div>
        <div class="node-meta">Threshold check (max 1,000,000)</div>
        <span class="badge">Policy Guard</span>
      </div>
      <div class="node">
        <div class="node-title">3. ledger-service (:8082)</div>
        <div class="node-meta">Idempotency key + SQLite persistence</div>
        <span class="badge">State &amp; Audit</span>
      </div>
    </div>

    <div class="card">
      <div class="card-header">
        <h2 class="card-title" id="releaseTitle">Latest Release: v0.2.0</h2>
        <span class="badge" id="releaseType">MINOR (Backward-Compatible Feature &amp; Hardening)</span>
      </div>
      <div class="semver-note" id="semverRule">
        Versioning rule (MAJOR.MINOR.PATCH): MAJOR = breaking change, MINOR = backward-compatible feature, PATCH = bug fix or operational hardening.
      </div>
      <div id="releaseSummary" style="font-weight: 600; margin-bottom: 6px;">
        Interactive Web Playground, ledger read endpoints, graceful shutdown, and integration tests.
      </div>
      <ul class="change-list" id="releaseChanges">
        <li>Added interactive browser UI at GET / with one-click presets and ledger inspection.</li>
        <li>Added GET /v1/entries and GET /v1/entries/{idempotency_key} for transaction auditing.</li>
        <li>Implemented graceful shutdown using signal.NotifyContext and http.Server.Shutdown.</li>
        <li>Added automated integration tests in integration_test.go using temporary SQLite databases.</li>
      </ul>
      <div class="actions" style="margin-top: 14px;">
        <button type="button" class="secondary" onclick="loadVersionInfo()">Inspect /v1/version JSON</button>
      </div>
    </div>

    <div class="card">
      <h2 class="card-title" style="margin-bottom: 14px;">Transfer &amp; Idempotency Tester</h2>
      <div class="grid-form">
        <div>
          <label for="idemKey">Idempotency Key</label>
          <input id="idemKey" type="text" value="tx-demo-001" />
        </div>
        <div>
          <label for="accountId">Account ID</label>
          <input id="accountId" type="text" value="acc-101" />
        </div>
        <div>
          <label for="amount">Amount</label>
          <input id="amount" type="number" value="250000" />
        </div>
      </div>

      <div class="actions">
        <button type="button" onclick="sendTransfer()">Send Transfer</button>
        <button type="button" class="secondary" onclick="presetValid()">Preset: Valid (250,000)</button>
        <button type="button" class="secondary" onclick="presetHighRisk()">Preset: High Risk (5,000,000)</button>
        <button type="button" class="secondary" onclick="loadLedgerEntries()">View Ledger Entries</button>
      </div>
    </div>

    <div class="card">
      <div class="meta-bar">
        <div>HTTP Status: <span id="httpStatus">-</span></div>
        <div>Request ID: <span id="reqId">-</span></div>
      </div>
      <pre id="responseBox">Click "Send Transfer" to test the microservices flow, "View Ledger Entries" to inspect persisted records, or "Inspect /v1/version JSON" for release metadata.</pre>
    </div>
  </div>

  <script>
    function presetValid() {
      document.getElementById("idemKey").value = "tx-demo-001";
      document.getElementById("accountId").value = "acc-101";
      document.getElementById("amount").value = 250000;
    }

    function presetHighRisk() {
      document.getElementById("idemKey").value = "tx-risk-" + Date.now();
      document.getElementById("accountId").value = "acc-101";
      document.getElementById("amount").value = 5000000;
    }

    function renderResponse(status, statusText, reqId, rawText) {
      const statusEl = document.getElementById("httpStatus");
      const reqIdEl = document.getElementById("reqId");
      const boxEl = document.getElementById("responseBox");

      statusEl.className = "";
      reqIdEl.textContent = reqId || "-";
      statusEl.textContent = status + " " + statusText;
      if (status >= 200 && status < 300) {
        statusEl.className = "status-ok";
      } else if (status === 422 || status === 404) {
        statusEl.className = "status-warn";
      } else {
        statusEl.className = "status-err";
      }

      try {
        boxEl.textContent = JSON.stringify(JSON.parse(rawText), null, 2);
      } catch {
        boxEl.textContent = rawText;
      }
    }

    async function loadVersionInfo() {
      const statusEl = document.getElementById("httpStatus");
      statusEl.className = "";
      statusEl.textContent = "Loading...";

      try {
        const res = await fetch("/v1/version");
        const text = await res.text();
        const data = JSON.parse(text);

        if (data.latest_release) {
          document.getElementById("headerVersion").textContent = data.latest_release.version;
          document.getElementById("releaseTitle").textContent = "Latest Release: " + data.latest_release.version;
          document.getElementById("releaseType").textContent = data.latest_release.type;
          document.getElementById("releaseSummary").textContent = data.latest_release.summary;

          const ul = document.getElementById("releaseChanges");
          ul.innerHTML = "";
          (data.latest_release.changes || []).forEach(function(item) {
            const li = document.createElement("li");
            li.textContent = item;
            ul.appendChild(li);
          });
        }
        renderResponse(res.status, res.statusText, "version-meta", text);
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err));
      }
    }

    async function sendTransfer() {
      const payload = {
        idempotency_key: document.getElementById("idemKey").value.trim(),
        account_id: document.getElementById("accountId").value.trim(),
        amount: Number(document.getElementById("amount").value)
      };

      const statusEl = document.getElementById("httpStatus");
      statusEl.className = "";
      statusEl.textContent = "Sending...";

      try {
        const res = await fetch("/v1/transfers", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload)
        });
        const reqId = res.headers.get("X-Request-Id") || "-";
        const text = await res.text();
        renderResponse(res.status, res.statusText, reqId, text);
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err));
      }
    }

    async function loadLedgerEntries() {
      const statusEl = document.getElementById("httpStatus");
      statusEl.className = "";
      statusEl.textContent = "Loading...";

      try {
        const res = await fetch("/v1/entries");
        const text = await res.text();
        renderResponse(res.status, res.statusText, "direct-ledger", text);
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err));
      }
    }

    loadVersionInfo();
  </script>
</body>
</html>`

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	riskURL := envOrDefault("RISK_SERVICE_URL", "http://localhost:8081")
	ledgerURL := envOrDefault("LEDGER_SERVICE_URL", "http://localhost:8082")

	httpClient := &http.Client{
		Timeout: 2 * time.Second,
	}

	mux := http.NewServeMux()
	releases := buildReleaseHistory()

	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(demoUIHTML))
	})

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"service": "api-gateway",
			"version": serviceVersion,
		})
	})

	mux.HandleFunc("GET /v1/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, VersionInfoResponse{
			Service:        "pulseledger",
			Version:        serviceVersion,
			VersioningSpec: versioningSpec,
			LatestRelease:  releases[0],
			Releases:       releases,
		})
	})

	mux.HandleFunc("GET /v1/entries", func(w http.ResponseWriter, r *http.Request) {
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, ledgerURL+"/v1/entries", nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed creating upstream request"})
			return
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			logger.Error("ledger entries lookup failed", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "ledger service unavailable"})
			return
		}
		defer resp.Body.Close()

		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(resp.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(buf.Bytes())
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("starting api-gateway", "addr", srv.Addr, "version", serviceVersion)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("api-gateway failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down api-gateway gracefully")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("api-gateway forced shutdown", "error", err)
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
