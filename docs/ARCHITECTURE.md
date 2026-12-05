# System Architecture (`btc-wallet`)

## 1. Architectural Principles
1. **Strict Custody Separation**: Key generation, mnemonic storage (encrypted), BIP84 private key derivation, and PSBT signing happen exclusively in the user's browser (`apps/web`). The Go backend (`services/api`) is a watch-only blockchain indexer, ledger cache, fee/UTXO query layer, and raw-transaction broadcaster.
2. **Bitcoin Core as Source of Truth**: On-chain balances and confirmations are continuously reconciled against Bitcoin Core blocks, mempool, and matched UTXOs — never trusting PostgreSQL balances blindly without UTXO derivation and checkpoint verification.
3. **Dual-Path Realtime Ingestion**: Bitcoin Core ZMQ provides sub-second notification (`rawtx`, `hashblock`) while a sequential block scanner tracks canonical heights in `sync_checkpoints` so restarts, ZMQ drops, and chain reorganizations always converge cleanly.
4. **Strict Network Isolation**: `regtest`, `signet`, and `mainnet` run in isolated stacks with separate Bitcoin Core datadirs, ports, configs, and network-partitioned PostgreSQL rows.

---

## 2. System Topology

```mermaid
flowchart TB
    subgraph Client["User Browser (Trusted Local Custody Boundary)"]
        UI["SvelteKit + Tailwind + shadcn-svelte UI"]
        Vault["Encrypted Local Vault<br/>(KDF + AES-256-GCM)"]
        Crypto["Client Bitcoin Engine<br/>(BIP39 / BIP32 / BIP84 / PSBT Signer)"]
        UI <--> Vault
        UI <--> Crypto
    end

    Proxy["Nginx Reverse Proxy<br/>(TLS, CSP, Routing, WS Upgrade)"]

    subgraph Backend["Go Backend Services (Watch-Only)"]
        GoAPI["Go API Server (cmd/api)<br/>REST API + WebSocket Hub"]
        GoListener["Go Blockchain Listener (cmd/listener)<br/>ZMQ Consumer + Sequential Scanner"]
        EventBus["Internal Event Dispatcher<br/>(PG LISTEN/NOTIFY or Redis-free PubSub)"]
        GoListener --> EventBus --> GoAPI
    end

    DB[("PostgreSQL<br/>(Watch-Only Metadata & UTXO Ledger)")]
    Node["Bitcoin Core Node<br/>(JSON-RPC + ZMQ rawtx/hashblock)"]

    UI <-->|"HTTPS / REST + WSS (Public Metadata + Signed Raw Tx Only)"| Proxy
    Proxy <--> GoAPI
    GoAPI <--> DB
    GoListener <--> DB
    GoAPI -->|"JSON-RPC (estimatesmartfee, testmempoolaccept, sendrawtransaction, getblockchaininfo)"| Node
    GoListener -->|"JSON-RPC (getblockhash, getblock, getrawtransaction)"| Node
    Node -->|"ZMQ Push (rawtx, hashblock)"| GoListener
```

---

## 3. Service & Package Responsibilities

| Component | Location | Responsibility | Forbidden Actions |
| :--- | :--- | :--- | :--- |
| **SvelteKit Web App** | `apps/web/` | Onboarding, local CSPRNG mnemonic generation, encrypted local vault, BIP84 key derivation, PSBT construction & signing, reactive UI (TanStack Query + WS) | Sending mnemonics, seeds, or private keys over HTTP/WS; fetching fiat exchange rates |
| **Go API (`cmd/api`)** | `services/api/cmd/api/` | REST endpoints, Zod-mirrored Go validation, WebSocket hub, PSBT broadcast relay, fee estimation proxy, Regtest dev helpers (when `NETWORK=regtest`) | Accepting private keys (`xprv`/`tprv`) or mnemonics; broadcasting unverified/cross-network tx |
| **Go Listener (`cmd/listener`)** | `services/api/cmd/listener/` | ZMQ subscription (`rawtx`, `hashblock`), sequential block backfill from `sync_checkpoints`, address matching, UTXO ledger updates, reorg rollback/reconciliation | Treating mempool 0-conf as final; double-counting duplicate ZMQ/block events |
| **Bitcoin Internal** | `services/api/internal/bitcoin/` | Typed Bitcoin Core JSON-RPC client, raw tx/block parsing, scriptPubKey decoding (`P2WPKH` `OP_0 <20-byte-hash>`) | Hardcoded credentials or direct disk reads of `wallet.dat` |
| **Address Indexer** | `services/api/internal/address/` | Parse account public descriptors (`wpkh(...)`), derive BIP84 Bech32 addresses (`bc1q`/`tb1q`/`bcrt1q`), maintain gap limit (`>= 20`) | Deriving or accepting hardened private keys |
| **Blockchain Engine** | `services/api/internal/blockchain/` | Startup checkpoint recovery, canonical tip verification, reorg detection (`prevblockhash` mismatch), confirmation counting | Ignoring orphan blocks or skipping heights |
| **Transaction & UTXO** | `services/api/internal/transaction/`, `internal/utxo/` | Atomic tx I/O persistence, UTXO spend/unspend state machine, spendable vs pending vs locked balance calculation | Assuming 1 TXID = 1 output; allowing locked UTXOs in default spendable balance |
| **WebSocket Hub** | `services/api/internal/websocket/` | Wallet- and network-scoped subscriptions pushing the 7 real-time events to connected browsers | Broadcasting events across different networks or wallets |
| **Repository** | `services/api/internal/repository/` | PostgreSQL queries, atomic transaction wrappers (`BEGIN`/`COMMIT`), idempotent upserts | Unscoped queries omitting `network` |
| **Security Package** | `services/api/internal/security/` | Payload secret-rejection middleware, network enforcement guards, audit event writer, redacted logging | Logging request bodies containing raw secrets or sensitive headers |

---

## 4. Monorepo Structure

```text
c:\Users\afriz\OneDrive\Desktop\btc\   (Monorepo Root)
├── AGENTS.md                          # Persistent context for AI coding agents
├── README.md                          # Quickstart & project entry point
├── docker-compose.yml                 # Base compose orchestration (delegates to deployments/*)
├── apps/
│   └── web/                           # SvelteKit + TS strict + Tailwind + shadcn-svelte
│       ├── src/
│       │   ├── routes/                # onboarding/, unlock/, dashboard/, send/, receive/, activity/, settings/
│       │   ├── lib/
│       │   │   ├── bitcoin/           # mnemonic.ts, derivation.ts, address.ts, psbt.ts, signer.ts, vault.ts
│       │   │   ├── components/        # UI & wallet feature components
│       │   │   ├── stores/            # session vault store, active network store, ws store
│       │   │   └── api/               # REST client, WS client, Zod schemas
│       │   └── app.html
│       └── package.json
├── services/
│   └── api/                           # Go backend module
│       ├── cmd/
│       │   ├── api/                   # REST + WS entrypoint
│       │   └── listener/              # ZMQ + sequential scanner entrypoint
│       ├── internal/
│       │   ├── config/
│       │   ├── bitcoin/
│       │   ├── address/
│       │   ├── blockchain/
│       │   ├── transaction/
│       │   ├── utxo/
│       │   ├── websocket/
│       │   ├── repository/
│       │   └── security/
│       ├── migrations/                # PostgreSQL SQL migrations
│       └── go.mod
├── deployments/
│   ├── regtest/                       # Default dev environment (mining + faucet enabled)
│   ├── signet/                        # Public testing environment
│   └── mainnet/                       # Production environment (explicit activation gate)
├── scripts/                           # Helper scripts (regtest mine/fund, smoke tests, db migrate)
└── docs/                              # Engineering documentation
```

---

## 5. Realtime Sync, Reorg, & Reconciliation Strategy

```mermaid
sequenceDiagram
    participant Core as Bitcoin Core
    participant Listener as Go Listener
    participant PG as PostgreSQL
    participant Hub as WebSocket Hub
    participant UI as SvelteKit UI

    Note over Listener,PG: Startup Recovery
    Listener->>PG: Read sync_checkpoints(network)
    Listener->>Core: getblockhash(checkpoint_height + 1 .. tip)
    alt Block prevhash != stored canonical block hash
        Listener->>PG: BEGIN REORG ROLLBACK to common ancestor
        Listener->>PG: Revert tx confirmations, unspend inputs spent by rolled-back txs, mark blocks non-canonical
        Listener->>PG: COMMIT
        Listener->>Hub: Emit wallet.transaction.reorged + wallet.balance.updated
    end
    Listener->>PG: Apply canonical blocks sequentially & update checkpoint
    Listener->>Hub: Emit wallet.sync.updated

    Note over Core,UI: Live Operation
    Core-->>Listener: ZMQ rawtx (0-conf mempool)
    Listener->>PG: Atomic upsert tx(status=pending), outputs, matched UTXOs (unconfirmed)
    Listener->>Hub: Emit wallet.transaction.detected + wallet.balance.updated
    Hub-->>UI: Push live notification & pending balance

    Core-->>Listener: ZMQ hashblock
    Listener->>Core: getblock(hash, verbosity=2)
    Listener->>PG: Atomic block connect + confirm txs + update checkpoints
    Listener->>Hub: Emit wallet.transaction.confirming / confirmed + wallet.balance.updated
```

### Key Correctness Guarantees
1. **Idempotency**: Duplicate ZMQ `rawtx` or `hashblock` deliveries hit PostgreSQL `ON CONFLICT (network, txid)` and `ON CONFLICT (network, txid, vout)` — zero double-counting.
2. **Multi-Output Support**: A single transaction can pay multiple wallet addresses (e.g., receive + change, or batch payouts to two derived addresses in one wallet). Matching runs per output `(txid, vout)`, never per `txid`.
3. **Inter-Process Event Bridge**: `cmd/listener` emits lightweight JSON notifications via PostgreSQL `NOTIFY wallet_events, '<payload>'`, consumed by `cmd/api` via `LISTEN wallet_events` so no extra message broker (Redis/RabbitMQ) is required.
4. **Reconnect Consistency**: When the browser WebSocket reconnects after any interruption, it immediately triggers TanStack Query invalidation against `GET /api/v1/wallets/{id}/snapshot` so UI state never drifts from PostgreSQL.

---

## 6. Network Environments

| Network | Role | Default? | Mining / Faucet | Explorer Links | Safeguards |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Regtest** | Local deterministic dev & E2E tests | **Yes** | Enabled (`generatetoaddress`) | Local node RPC metadata view | Isolated Docker volume; `bcrt1q...` Bech32m/Bech32 (`bcrt1q` P2WPKH) |
| **Signet** | Public Bitcoin test network | No | Disabled (external faucet) | `mempool.space/signet` | Isolated DB rows & RPC port (`38332`); `tb1q...` |
| **Mainnet** | Real Bitcoin network | No | Disabled | `mempool.space` | Requires `MAINNET_ENABLED=true`, explicit UI confirmation modal, persistent node volume, `bc1q...` |
