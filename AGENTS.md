# AGENTS.md — Non-Custodial BTC Wallet (`btc-wallet`)

Persistent context for AI coding agents. Workspace root is the monorepo root (`c:\Users\afriz\OneDrive\Desktop\btc`). Read this file once per session; do not re-explore established structure.

## 1. Product & Non-Negotiable Invariants
- **Goal**: Phantom-grade UX for a **Bitcoin-only, non-custodial** self-hosted wallet backed by Bitcoin Core (`regtest` → `signet` → `mainnet`), PostgreSQL, and Go services.
- **UX Scope**: Emulate Phantom's observable ergonomics (clean dark-first UI, step-by-step flows, progressive disclosure, plain-language activity, lock/recovery UX). **Never** copy proprietary Phantom source code, logos, or branding.
- **BTC-Only Display**: Show balances and amounts strictly in `BTC` (8 decimals) and `sats` (`Equivalent X sats`). **FORBIDDEN**: fiat currencies (`USD`, `IDR`, etc.), prices, % changes, market cap, charts, exchange-rate APIs.
- **Non-Custodial Boundary**:
  - Browser (`apps/web`) owns CSPRNG entropy, BIP39 mnemonics (12/24 words), seed derivation, encrypted local vault, BIP32/BIP84 key derivation, and PSBT local signing.
  - Go backend (`services/api`) and PostgreSQL **MUST NEVER** receive, log, or store mnemonics, seeds, xprvs, or private keys. Backend tracks **public descriptors/xpubs and public addresses only**.
  - Never persist plaintext mnemonics/seeds in `localStorage`/`IndexedDB`/`sessionStorage`. Encrypt persisted secrets with a password-derived KDF + AEAD (AES-256-GCM).
  - Never broadcast a transaction before explicit user review and local PSBT signing.

## 2. Anti-Re-Exploration & Context Efficiency
1. **Graphify-First Navigation** (when `graphify-out/graph.json` exists):
   - Always query the code graph **before** broad `grep`/`find` or reading full files:
     - `graphify query "<question>" --budget 1500`
     - `graphify path "<nodeA>" "<nodeB>"`
     - `graphify explain "<node>"`
     - `graphify affected "<symbol_or_file>"`
     - `graphify god-nodes --top 10`
   - Check `graphify-out/GRAPH_REPORT.md` and `graphify-out/reflections/LESSONS.md` for prior structural findings.
   - After meaningful code/schema changes, refresh incrementally: `graphify update .` (use `--force` after deleting files/symbols). Record durable Q&A lessons with `graphify save-result`.
2. **Docs-First Lookup**: Check authoritative specs before scanning source:
   - UX/flows/states: `docs/REFERENCE-ANALYSIS.md`
   - Topology/modules: `docs/ARCHITECTURE.md`
   - Schema/constraints: `docs/DATABASE.md`
   - REST + WS contracts: `docs/API.md`
   - Crypto/PSBT/indexer flows: `docs/WALLET-FLOW.md`
   - Threat model/controls: `docs/SECURITY.md`
   - Test/deploy commands: `docs/TESTING.md`, `docs/DEPLOYMENT.md`
3. **Economical Reading**: Locate symbols first, read targeted line slices only (`<=150` lines). Never re-read unchanged files or create duplicate implementations.

## 3. REA & Agent Skills Routing
- **REA (`reverse-engineer-anything`)**:
  - Use REA MCP tools **only** when inspecting a concrete shipped binary, browser extension bundle, archive, or live browser/Electron runtime evidence.
  - **Skip REA MCP/diagnostics** for ordinary source-repo authoring and architecture analysis; use standard repo tools instead.
- **Other Skills**: Check available skill descriptions before starting specialized tasks (e.g., `reverse-engineer-anything` for artifact/runtime evidence, `generative_ui` for interactive visual artifacts when explicitly needed). Use `pnpm`? Note: local machine currently has `node v24.18.1`, `npm`, `go 1.25.2`, `docker 29.2.1`, `python 3.13`, `graphify` (`pnpm` is not installed).

## 4. Canonical Monorepo Layout
```text
.
├── AGENTS.md
├── README.md
├── docker-compose.yml
├── apps/web/                   # SvelteKit + TS strict + Tailwind + shadcn-svelte + TanStack Query + Zod
│   └── src/
│       ├── routes/             # onboarding/, dashboard/, send/, receive/, activity/, settings/
│       └── lib/
│           ├── bitcoin/        # mnemonic.ts, derivation.ts, address.ts, psbt.ts, signer.ts
│           ├── components/     # UI + wallet components
│           ├── stores/         # Locked/unlocked vault state, active network, WS store
│           └── api/            # Typed REST + WebSocket client + Zod schemas
├── services/api/               # Go module (cmd/api + cmd/listener)
│   ├── cmd/api/                # REST + WebSocket HTTP server
│   ├── cmd/listener/           # Bitcoin Core ZMQ listener + sequential block scanner
│   ├── internal/
│   │   ├── bitcoin/            # Bitcoin Core JSON-RPC client & raw tx/block parsing
│   │   ├── address/            # Descriptor/BIP84 derivation & address matcher
│   │   ├── blockchain/         # Block scanner, confirmation tracker, reorg reconciler
│   │   ├── transaction/        # Tx service, fee estimation, PSBT broadcast validation
│   │   ├── utxo/               # UTXO ledger & spendable/pending calculation
│   │   ├── websocket/          # Hub & wallet-scoped event broadcaster
│   │   ├── repository/         # PostgreSQL atomic queries & checkpoints
│   │   └── security/           # Input/network validation, audit logger, headers
│   └── migrations/             # Numbered PostgreSQL SQL migrations
├── deployments/
│   ├── regtest/                # Default dev stack: bitcoin.conf, docker-compose.yml, .env.example
│   ├── signet/                 # Public testnet stack (same layout)
│   └── mainnet/                # Production stack (explicit activation, persistent volumes)
├── scripts/                    # Regtest mining/faucet helpers, smoke tests, setup scripts
└── docs/                       # REFERENCE-ANALYSIS, ARCHITECTURE, DATABASE, API, WALLET-FLOW, SECURITY, TESTING, DEPLOYMENT
```
Do not add extra top-level folders or duplicate files outside this layout without updating `docs/ARCHITECTURE.md`.

## 5. Technical & Security Rules
- **Cryptography & Address Standards**:
  - BIP39 (12/24-word mnemonic, `crypto.getRandomValues`), BIP32, BIP84 Native SegWit P2WPKH only.
  - Derivation paths: Mainnet `m/84'/0'/0'` (`bc1q...`), Signet & Regtest `m/84'/1'/0'` (`tb1q...` / `bcrt1q...`).
  - Handle receive/change chains (`0/*` external, `1/*` internal) + BIP44/84 gap limit discovery (>=20 addresses). Export account public descriptor (`wpkh([fp/84'/coin'/0']xpub/...)`) to Go API.
  - Use audited/maintained libraries only (`@scure/bip39`, `@scure/bip32`, `@scure/btc-signer` or `bitcoinjs-lib` + `tiny-secp256k1` verified in browser/Vitest; `btcsuite/btcd` in Go). Never invent crypto.
- **Database & Ledger Integrity (PostgreSQL)**:
  - Required tables: `wallets`, `wallet_descriptors`, `addresses`, `transactions`, `transaction_inputs`, `transaction_outputs`, `utxos`, `blocks`, `sync_checkpoints`, `wallet_settings`, `audit_events`.
  - Every blockchain record MUST include `network` (`regtest` | `signet` | `mainnet`).
  - Mandatory unique keys: UTXO `(network, txid, vout)`, Transaction `(network, txid)`, Address `(network, descriptor_id, derivation_index)`. Never assume 1 tx = 1 output.
  - Use atomic DB transactions (`BEGIN`/`COMMIT`) for UTXO creation/spending, tx upsert, and checkpoint updates. Reconcile balances from matched UTXOs; never treat mempool (0-conf) as final.
- **Realtime Blockchain Engine**:
  - Dual path: ZMQ (`zmqpubrawtx`, `zmqpubhashblock`) for low-latency events + sequential block scanner from `sync_checkpoints` for gap/restart recovery and reorg detection/rollback.
  - Required WS events: `wallet.balance.updated`, `wallet.transaction.detected`, `wallet.transaction.confirming`, `wallet.transaction.confirmed`, `wallet.transaction.reorged`, `wallet.sync.updated`, `network.status.updated`.
  - WS clients auto-reconnect and immediately fetch an HTTP consistency snapshot.
- **Network Isolation**:
  - Switching `regtest` / `signet` / `mainnet` MUST isolate UTXOs, addresses, txs, descriptors, checkpoints, and broadcasts. Reject cross-network addresses/PSBTs at both UI and Go API layers.
  - Default developer network is ALWAYS `regtest`. `mainnet` requires explicit opt-in confirmation.

## 6. Phased Execution & Quality Gates
Execute sequentially without skipping phases or faking tx responses:
1. **Phase 1**: Phantom UX analysis (`docs/REFERENCE-ANALYSIS.md`) & architecture/ERD/API/security docs.
2. **Phase 2**: SvelteKit foundation, dark theme, onboarding + vault lock/unlock UI.
3. **Phase 3**: Client Bitcoin crypto (`mnemonic`, `derivation`, `address`, `psbt`, `signer`) + Vitest crypto vectors.
4. **Phase 4**: Regtest Bitcoin Core + PostgreSQL migrations + Go RPC/API integration.
5. **Phase 5**: End-to-end Receive & Send (PSBT build → preview → local sign → broadcast).
6. **Phase 6**: Go ZMQ + sequential scanner + reorg reconciliation + WebSocket realtime UI.
7. **Phase 7**: Security audit tests, seed-isolation checks, restart/checkpoint & wallet-restore tests, Playwright E2E.
8. **Phase 8**: Signet environment integration & public tx verification.
9. **Phase 9**: Mainnet configuration (explicit activation gate, persistent volumes, strict safeguards).
10. **Phase 10**: VPS production deployment (Docker Compose + Nginx + HTTPS + backups).

**Phase Exit Gate**: Run type-check, formatting/lint, Go unit tests, Regtest integration tests, Playwright E2E (when applicable), update relevant `docs/*.md`, run `graphify update .`, and report only directly observed test results.
