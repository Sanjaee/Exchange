$ErrorActionPreference = "Stop"

Write-Host "1. Starting Regtest Docker Compose stack..."
docker compose -f deployments/regtest/docker-compose.yml up -d --build

Write-Host "2. Waiting for API health..."
$healthy = $false
for ($i = 0; $i -lt 30; $i++) {
    try {
        $resp = Invoke-RestMethod -Uri "http://localhost:8080/api/v1/health" -Method GET
        if ($resp.db -eq "up" -and $resp.bitcoin_rpc -eq "up") {
            $healthy = $true
            break
        }
    } catch {}
    Start-Sleep -Seconds 2
}
if (-not $healthy) {
    throw "Regtest stack did not become healthy in time."
}

Write-Host "3. Running Go Regtest Integration Tests..."
$env:TEST_DATABASE_URL = "postgres://btcwallet:regtest-pg-pass@localhost:5432/btcwallet_regtest?sslmode=disable"
$env:TEST_BITCOIN_RPC_URL = "http://127.0.0.1:18443"
Push-Location services/api
go test -tags=integration -v ./internal/blockchain/...
Pop-Location

Write-Host "4. Running Live Two-Wallet Playwright E2E..."
$env:REGTEST_BASE_URL = "http://localhost:8080"
Push-Location apps/web
npx playwright test src/routes/regtest_live.e2e.ts
Pop-Location
