# PulseLedger — Go Microservices (Risk Evaluation & Idempotent Ledger)

**PulseLedger** is a zero-cost, self-contained **Go microservices** system designed to demonstrate practical distributed-backend engineering: synchronous orchestration, automated risk threshold evaluation, correlation tracking (`X-Request-ID`), and **idempotent ledger persistence** backed by SQLite (`modernc.org/sqlite`).

## Why This Architecture Matters

In financial and transactional systems, network retries or duplicate client submissions can cause double charges or inconsistent state, while unguarded high-value transfers expose services to risk. **PulseLedger** separates policy evaluation (`risk-service`) from durable ledger recording (`ledger-service`) behind an orchestrating gateway (`api-gateway`).

```text
Browser / Client
       │
       ├──▶ GET  /              ── Interactive Web Playground
       ▼ POST /v1/transfers
api-gateway (:8080)            ── Injects X-Request-ID, enforces 2s timeout
  ├──▶ risk-service (:8081)    ── Evaluates transaction amount threshold
  └──▶ ledger-service (:8082)  ── Enforces idempotency_key & writes SQLite