@echo off
echo [1/4] Checking health endpoints...
curl.exe -sf http://localhost:8080/health || exit /b 1
echo.
curl.exe -sf http://localhost:8081/health || exit /b 1
echo.
curl.exe -sf http://localhost:8082/health || exit /b 1
echo.

echo [2/4] Sending valid transfer (expect 201, duplicate=false)...
curl.exe -i -s -X POST http://localhost:8080/v1/transfers -H "Content-Type: application/json" -d "{\"idempotency_key\":\"smoke-001\",\"account_id\":\"acc-101\",\"amount\":250000}"
echo.

echo [3/4] Replaying identical request (expect 200, duplicate=true)...
curl.exe -i -s -X POST http://localhost:8080/v1/transfers -H "Content-Type: application/json" -d "{\"idempotency_key\":\"smoke-001\",\"account_id\":\"acc-101\",\"amount\":250000}"
echo.

echo [4/4] Sending high-risk transfer (expect 422, status=REJECTED)...
curl.exe -i -s -X POST http://localhost:8080/v1/transfers -H "Content-Type: application/json" -d "{\"idempotency_key\":\"smoke-002\",\"account_id\":\"acc-101\",\"amount\":5000000}"
echo.