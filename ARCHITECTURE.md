```markdown
# Architecture & Design Notes — PulseLedger

## 1. Service Boundaries

- **Why separate `risk-service` from `ledger-service`?**
  Risk evaluation rules evolve independently from financial ledger recording. Separating them allows risk policies to change without altering ledger persistence logic or database schema.
- **Why use `api-gateway` as the orchestrator?**
  Centralizes external entry (`:8080`), attaches `X-Request-ID` for tracing across internal HTTP calls, and applies an explicit `2s` client timeout so slow downstream dependencies cannot hang client connections indefinitely.

## 2. Idempotency & Data Integrity

- Network retries and duplicate client submissions are common in distributed systems.
- `ledger-service` requires `idempotency_key` on every entry and stores it with a `UNIQUE` constraint in SQLite (`ledger_entries`).
- If a matching `idempotency_key` already exists, the service returns the existing record with `"duplicate": true` instead of creating a second financial entry.

## 3. Known Limitations & Next Engineering Steps

- **Concurrent duplicate race window**: Under high concurrency with identical `idempotency_key`, two requests could pass the initial `SELECT` simultaneously; handling `UNIQUE` constraint violations explicitly makes this race-safe.
- **Operational readiness**: Adding graceful shutdown with `signal.NotifyContext` and `server.Shutdown`, plus automated tests (`_test.go`) and `go test -race ./...`, will further harden reliability.