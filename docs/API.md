# API & WebSocket Contract (`btc-wallet`)

Base URL: `/api/v1` (served via Nginx to Go `cmd/api`).
Content-Type: `application/json`.
All blockchain requests require an explicit `network` (`regtest` | `signet` | `mainnet`) and reject cross-network payloads (`400 Bad Request` / `409 Conflict`).

---

## 1. Security Rejection Rule (All Endpoints)
Any payload or query parameter containing suspected key material (e.g., `xprv`, `tprv`, `zprv`, `vprv`, `mnemonic`, `seed`, `private_key`, `wif`, or 12/24-word whitespace strings) is immediately rejected with `400 Bad Request` (`error_code: "CUSTODY_VIOLATION"`) and never logged verbatim.

---

## 2. REST Endpoints

### 2.1 Health & Network Status
- **`GET /api/v1/health`**
  - Response `200`: `{ "status": "ok", "db": "up", "bitcoin_rpc": "up", "zmq": "connected", "active_networks": ["regtest"] }`
- **`GET /api/v1/network/status?network=regtest`**
  - Response `200`:
    ```json
    {
      "network": "regtest",
      "node_connected": true,
      "chain": "regtest",
      "node_blocks": 105,
      "node_headers": 105,
      "verification_progress": 1.0,
      "indexed_height": 105,
      "indexed_block_hash": "0f91...",
      "zmq_connected": true,
      "mainnet_enabled": false
    }
    ```

### 2.2 Wallets & Watch-Only Descriptors
- **`POST /api/v1/wallets`** — Register a newly created or imported wallet's **public** metadata & BIP84 account descriptors (`external` + `internal`).
  - Request:
    ```json
    {
      "label": "Main Wallet",
      "fingerprint": "73c5da0a",
      "network": "regtest",
      "account_xpub": "tpubDC...",
      "external_descriptor": "wpkh([73c5da0a/84'/1'/0']tpubDC.../0/*)",
      "internal_descriptor": "wpkh([73c5da0a/84'/1'/0']tpubDC.../1/*)",
      "gap_limit": 20
    }
    ```
  - Behavior: Validates descriptors & network key prefix (`xpub` for `mainnet`, `tpub` for `signet`/`regtest`), inserts `wallets` + `wallet_descriptors` + `wallet_settings`, pre-derives initial 20 external + 20 internal addresses, triggers address rescan from genesis/birth if imported.
  - Response `201`: `{ "wallet": { "id": "uuid", "label": "Main Wallet", "fingerprint": "73c5da0a" }, "initial_receive_address": "bcrt1q..." }`
- **`POST /api/v1/wallets/{walletId}/descriptors`** — Attach public descriptors for another network (e.g., when switching an existing seed to `signet` or `mainnet`).
- **`GET /api/v1/wallets`** — List registered wallets (public metadata only).
- **`PATCH /api/v1/wallets/{walletId}`** — Update `label`.
- **`DELETE /api/v1/wallets/{walletId}`** — Remove watch-only metadata from local PostgreSQL.

### 2.3 Snapshot, Balance & Addresses
- **`GET /api/v1/wallets/{walletId}/snapshot?network=regtest`** — Atomic read snapshot used on initial load and WebSocket reconnect:
  - Returns `balance`, `active_receive_address`, `utxos`, `recent_transactions` (latest 20), `network_status`, `settings`.
- **`GET /api/v1/wallets/{walletId}/balance?network=regtest`**
  - Response `200`:
    ```json
    {
      "wallet_id": "uuid",
      "network": "regtest",
      "total_sats": 2500000,
      "available_sats": 2000000,
      "pending_sats": 500000,
      "locked_sats": 0,
      "utxo_count": 2
    }
    ```
- **`GET /api/v1/wallets/{walletId}/addresses?network=regtest&chain=external`**
  - Returns derived addresses with `derivation_index`, `address`, `path`, `is_used`, `tx_count`, `balance_sats`.
- **`POST /api/v1/wallets/{walletId}/addresses/derive-next`**
  - Body: `{ "network": "regtest", "chain": "external" }`
  - Advances/returns next unused external receive address and preserves gap limit (`>= 20` lookahead).

### 2.4 UTXOs & Fee Estimation
- **`GET /api/v1/wallets/{walletId}/utxos?network=regtest&include_spent=false`**
  - Returns UTXOs with `txid`, `vout`, `value_sats`, `address`, `derivation_index`, `chain`, `script_pubkey_hex`, `block_height`, `confirmations`, `is_confirmed`, `is_spent`, `is_locked`.
- **`PATCH /api/v1/wallets/{walletId}/utxos/{txid}/{vout}/lock`**
  - Body: `{ "network": "regtest", "is_locked": true }`
  - Toggles coin-control lock so default automatic UTXO selection skips the UTXO.
- **`GET /api/v1/fees/estimate?network=regtest`**
  - Queries Bitcoin Core `estimatesmartfee` (with safe Regtest fallback floor `1 sat/vB` when fee estimator lacks history):
    ```json
    {
      "network": "regtest",
      "slow_sat_vb": 1,
      "normal_sat_vb": 2,
      "fast_sat_vb": 5,
      "min_relay_sat_vb": 1
    }
    ```

### 2.5 Transactions & Broadcast
- **`GET /api/v1/wallets/{walletId}/transactions?network=regtest&status=all&limit=50&offset=0`**
  - Returns paginated activity items: `txid`, `direction` (`received` | `sent` | `self`), `net_sats`, `fee_sats`, `status`, `confirmations`, `block_height`, `timestamp`.
- **`GET /api/v1/wallets/{walletId}/transactions/{txid}?network=regtest`**
  - Returns full detail including `inputs[]`, `outputs[]` (`is_mine`, `is_change`, `address`, `value_sats`), `vsize`, `fee_sats`, `block_hash`, `block_height`, `confirmations`, `status`, and `explorer_url` (`null` for `regtest`).
- **`POST /api/v1/transactions/broadcast`**
  - Body:
    ```json
    {
      "wallet_id": "uuid",
      "network": "regtest",
      "raw_tx_hex": "020000000001..."
    }
    ```
  - Server actions:
    1. Parse raw tx, verify non-empty witness/signatures, verify destination network match.
    2. Run Bitcoin Core `testmempoolaccept` — return `422 Unprocessable Entity` with sanitized reject reason if invalid.
    3. Verify idempotency (if `txid` already broadcast & indexed as `pending`/`confirming`/`confirmed`, return `200` existing record without duplicate rows).
    4. Call `sendrawtransaction`.
    5. Atomically persist pending tx, mark spent UTXOs `is_spent = true, spent_by_txid = txid`, persist change output if `is_mine`, write `audit_events`, and emit WS `wallet.transaction.detected` + `wallet.balance.updated`.
  - Response `201`: `{ "txid": "...", "status": "pending", "network": "regtest" }`

### 2.6 Settings, Audit & Regtest Helpers
- **`GET /api/v1/wallets/{walletId}/settings`** & **`PATCH /api/v1/wallets/{walletId}/settings`**
  - Switching `active_network` to `mainnet` requires `{ "active_network": "mainnet", "confirm_mainnet": true }` AND backend env `MAINNET_ENABLED=true`, else returns `403 Forbidden`.
- **`GET /api/v1/wallets/{walletId}/audit-events?network=regtest`**
- **Regtest-Only Endpoints** (registered **only** when `APP_ENV_NETWORK=regtest`; return `404` on Signet/Mainnet):
  - `POST /api/v1/regtest/faucet` — Body `{ "address": "bcrt1q...", "amount_btc": "0.5" }` (funds from Bitcoin Core regtest miner wallet + mines 1 block or optional `mine_blocks` count).
  - `POST /api/v1/regtest/mine` — Body `{ "blocks": 1, "address": "optional" }`.

---

## 3. WebSocket Contract

- **Endpoint**: `GET /api/v1/ws?wallet_id=<uuid>&network=<regtest|signet|mainnet>`
- **Envelope**:
  ```json
  {
    "event": "wallet.transaction.confirmed",
    "network": "regtest",
    "wallet_id": "uuid",
    "seq": 42,
    "timestamp": "2026-12-05T10:00:00Z",
    "data": {}
  }
  ```

### Required Event Types
| Event | Trigger | Payload (`data`) |
| :--- | :--- | :--- |
| `wallet.balance.updated` | Any UTXO added, confirmed, spent, locked, or reorged | `{ total_sats, available_sats, pending_sats, locked_sats }` |
| `wallet.transaction.detected` | ZMQ `rawtx` or broadcast hits tracked address/input | `{ txid, direction, net_sats, fee_sats, status: "pending", confirmations: 0 }` |
| `wallet.transaction.confirming` | Block mined (`1 <= confirmations < 6`) | `{ txid, block_height, block_hash, confirmations, status: "confirming" }` |
| `wallet.transaction.confirmed` | `confirmations >= 6` (or threshold reached) | `{ txid, block_height, block_hash, confirmations, status: "confirmed" }` |
| `wallet.transaction.reorged` | Canonical tip mismatch invalidates previously indexed block | `{ affected_txids: [], rollback_height, new_tip_height }` |
| `wallet.sync.updated` | Sequential block scanner advances checkpoint | `{ indexed_height, node_height, is_syncing }` |
| `network.status.updated` | Node RPC/ZMQ health or tip changes | `{ node_connected, zmq_connected, node_blocks, peers }` |

### Client Reconnect Protocol
1. Client listens to `seq` monotonically per connection; sends `ping` / expects `pong` every `20s`.
2. On disconnect, client reconnects with exponential backoff (`500ms -> 1s -> 2s -> 5s max`).
3. Immediately on `open` after reconnect, client requests `GET /api/v1/wallets/{walletId}/snapshot?network=...` and replaces TanStack Query caches to heal any missed events during downtime.
