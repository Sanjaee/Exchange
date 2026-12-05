# btc-wallet — Non-Custodial Bitcoin Wallet (Phantom-Grade UX)

Self-hosted, Bitcoin-only, non-custodial web wallet combining consumer-grade UX inspired by Phantom Wallet with a self-hosted **Bitcoin Core** node, **Go** watch-only backend/indexer, **PostgreSQL** ledger, and **SvelteKit** local-signing frontend.

## Core Principles
- **Non-Custodial**: BIP39 mnemonic generation, encrypted local vault, BIP84 key derivation, and PSBT signing live exclusively in the browser. The Go backend never receives seeds or private keys.
- **Bitcoin-Only**: Displays balances strictly in **BTC** and **satoshis** (`sats`). Zero fiat prices, exchange-rate APIs, or trading charts.
- **Realtime & Reorg-Safe**: Dual Bitcoin Core ingestion via ZMQ (`rawtx`, `hashblock`) + sequential block scanner with `sync_checkpoints` recovery and chain-reorg rollback.
- **Network Isolation**: Supports `Regtest` (default dev) → `Signet` → `Mainnet` with isolated databases/namespaces.

## Tech Stack
- **Frontend**: SvelteKit, TypeScript (`strict`), Tailwind CSS, `shadcn-svelte`, TanStack Query, Zod
- **Backend**: Go (`1.25+`), REST API, WebSocket Hub, ZMQ Listener & Sequential Block Scanner
- **Blockchain & Storage**: Bitcoin Core (RPC + ZMQ), PostgreSQL, Nginx, Docker Compose

## Project Status
- **Phase 1 (Complete)**: Persistent agent context ([AGENTS.md](AGENTS.md)), Phantom UX reference analysis, system architecture, PostgreSQL ERD, REST/WS API contract, crypto/tx flows, security threat model, and test/deployment plans.
- **Phase 2 & 3 (Complete)**: SvelteKit dark-theme wallet UI, client BIP39/BIP32/BIP84 Native SegWit derivation, PBKDF2+AES-256-GCM IndexedDB vault, local PSBT builder/signer, secret-guard, Vitest (`15/15`), and Playwright security/UI E2E.
- **Phase 4–7 Local Regtest Stack (Verified Live on Docker)**: All 6 Regtest containers (`bitcoind`, `postgres`, `api`, `listener`, `web`, `nginx` on `http://localhost:8080`) verified; Go `vet` + unit + live Regtest integration & reorg tests (`TestRegtestSyncDuplicateRestartAndReorgIntegration`) passing; Playwright E2E (`wallet.e2e.ts` + live two-wallet `regtest_live.e2e.ts`, `2/2` passing); PostgreSQL & ZMQ checkpoint recovery verified across `api`/`listener` container restarts.
- **Configured Stacks (Deferred / Pending Live Target)**: Isolated Docker Compose & Nginx templates ready for `signet` (`deployments/signet/`) and `mainnet` (`deployments/mainnet/`), plus VPS deployment guide ([docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)).

## Documentation Index
- [AGENTS.md](AGENTS.md) — Persistent AI coding agent context (Graphify, REA, invariants, phase gates)
- [docs/REFERENCE-ANALYSIS.md](docs/REFERENCE-ANALYSIS.md) — Page inventory, navigation map, user flows, components, UI states
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — System topology, service boundaries, monorepo structure, reorg strategy
- [docs/DATABASE.md](docs/DATABASE.md) — PostgreSQL ERD, 11-table schema, unique constraints, atomic update rules
- [docs/API.md](docs/API.md) — REST endpoints, security rejection middleware, 7 WebSocket events
- [docs/WALLET-FLOW.md](docs/WALLET-FLOW.md) — BIP39/32/84 derivation, gap limit, PSBT pipeline, indexing lifecycle
- [docs/SECURITY.md](docs/SECURITY.md) — Trust boundaries, encryption spec, XSS/supply-chain defenses, web wallet risks
- [docs/TESTING.md](docs/TESTING.md) — Unit, Regtest integration, Playwright E2E, 13 acceptance gates
- [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) — Windows Regtest dev, Signet testing, Linux VPS Mainnet production
