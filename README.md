# PulseLedger — Go Microservices (Risk Evaluation & Idempotent Ledger)

**PulseLedger** is a lightweight, zero-cost distributed microservice prototype built with **Go** (`net/http`, `log/slog`, `context`) and **SQLite** (`modernc.org/sqlite`). It demonstrates synchronous service orchestration, automated risk threshold evaluation, and **idempotent transaction persistence** to prevent duplicate ledger entries during retries.

## Architecture Overview

```text
Client
  │
  ▼  POST /v1/transfers
api-gateway (:8080)       ── injects X-Request-ID, enforces client timeout (2s)
  ├──▶ risk-service (:8081)    ── evaluates transaction amount against risk threshold
  └──▶ ledger-service (:8082)  ── enforces idempotency_key & persists to SQLite