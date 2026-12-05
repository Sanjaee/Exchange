# Deployment Guide (`btc-wallet`)

Each Bitcoin network runs in isolation via `deployments/<network>/` (`regtest`, `signet`, `mainnet`) without modifying application source code.

---

## 1. Environment Matrix

| Environment | Purpose | Activation Gate | Default |
| :--- | :--- | :--- | :--- |
| `deployments/regtest/` | Local deterministic dev, mining & E2E testing | None (`APP_ENV_NETWORK=regtest`) | **Yes** |
| `deployments/signet/` | Public Bitcoin Signet testing (real P2P, fees, confirmations) | Explicit Signet compose profile | No |
| `deployments/mainnet/` | Production self-hosted Mainnet | `MAINNET_ENABLED=true` + explicit UI acknowledgment + Regtest/Signet gates passed | No |

---

## 2. Local Development on Windows (`Regtest`)

### Prerequisites (Verified)
- Docker Desktop (`docker compose`)
- Go `1.25+`
- Node.js `24+` & `npm`

### Planned Startup Workflow (implemented in Phases 4–6)
```powershell
# 1. Copy environment variables
Copy-Item deployments\regtest\.env.example deployments\regtest\.env

# 2. Boot Bitcoin Core (regtest), PostgreSQL, Go API, Go Listener, Nginx
docker compose -f deployments\regtest\docker-compose.yml up -d --build

# 3. Verify health & open web app
curl.exe http://localhost:8080/api/v1/health
```

---

## 3. Public Testing (`Signet`)
```bash
cp deployments/signet/.env.example deployments/signet/.env
docker compose -f deployments/signet/docker-compose.yml up -d --build
```
- Wait for Signet header/block synchronization (`verification_progress -> 1.0`).
- Fund wallet via public Signet faucet and verify real mempool propagation & confirmations.

---

## 4. Linux VPS Production Deployment (`Mainnet`)

> **Prerequisite**: Complete all 13 Regtest & Signet acceptance checks and security tests before activating Mainnet.

### Checklist
1. **Isolated Persistent Volumes**: Dedicated external/named Docker volumes for `bitcoind_mainnet_data` and `postgres_mainnet_data`. Never share volumes across networks.
2. **Explicit Mainnet Activation**:
   - Set `APP_ENV_NETWORK=mainnet` and `MAINNET_ENABLED=true` in `deployments/mainnet/.env`.
   - Generate strong random `POSTGRES_PASSWORD` and `BITCOIN_RPC_PASS` (using `rpcauth` in `bitcoin.conf`).
3. **Network & Firewall (`ufw`)**:
   - Expose **only** ports `80/443` (Nginx TLS) and `8333` (Bitcoin P2P, optional).
   - Keep PostgreSQL (`5432`), Go API (`8080`), Bitcoin RPC (`8332`), and ZMQ (`28332`/`28333`) strictly inside Docker internal networks.
4. **HTTPS & Security Headers (Nginx)**:
   - Provision Let's Encrypt TLS certificates (`certbot`) with HSTS, strict CSP (`script-src 'self'`), WebSocket `/api/v1/ws` upgrade headers, and rate limits on `/api/v1/transactions/broadcast`.
5. **Backups & Monitoring**:
   - Automated daily `pg_dump` encrypted off-host (contains public metadata/audit trail; **note**: user funds are still backed up only by the user's offline BIP39 phrase).
   - Health probes on `/api/v1/health`, disk-usage alerts for Bitcoin Core blocks, and ZMQ/checkpoint lag alerts.

```bash
# Linux VPS Mainnet start
cp deployments/mainnet/.env.example deployments/mainnet/.env
# Edit .env securely before booting
docker compose -f deployments/mainnet/docker-compose.yml up -d --build
```
