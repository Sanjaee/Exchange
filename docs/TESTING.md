# Testing & Acceptance Plan (`btc-wallet`)

No phase is complete until automated tests verify real behavior. **Mocked transaction success responses are forbidden.**

---

## 1. Test Pyramid & Tools

| Layer | Target | Runner |
| :--- | :--- | :--- |
| **Frontend Unit & Crypto** | BIP39 vectors, BIP84 derivation (`bc1q`/`tb1q`/`bcrt1q`), AES-GCM vault roundtrip, UTXO coin selection, dust guard, PSBT signing & signature verification | Vitest (`apps/web`) |
| **Backend Go Unit** | Descriptor parser, P2WPKH matcher, fee math, secret-leak middleware rejection, reorg rollback state machine | `go test ./...` (`services/api`) |
| **Regtest Integration** | Live `bitcoind -regtest` + PostgreSQL + Go API + Go Listener: wallet registration, faucet funding, block mining, ZMQ detection, checkpoint restart, duplicate ZMQ idempotency, `invalidateblock` reorg recovery | `go test -tags=integration ./...` |
| **End-to-End UI** | Full browser flow via Playwright against Docker Regtest stack: Create Wallet A & Wallet B, Fund A, Send A → B, Mine block, Realtime balance update on B, Service restart persistence, Restore Wallet B from seed | Playwright (`apps/web`) |

---

## 2. Acceptance Matrix (13 Mandatory Gates)

| Gate | Verification Criteria | Layer |
| :--- | :--- | :--- |
| **Create wallet** | Valid 12/24-word BIP39 mnemonic; phrase quiz blocks bypass; vault encrypted in browser | Vitest + Playwright |
| **Import wallet** | Checksum validation rejects bad words; valid phrase restores exact `fingerprint` & `account_xpub` | Vitest + Playwright |
| **Derive address** | Matches BIP84 test vectors (`bc1q` Mainnet, `tb1q` Signet, `bcrt1q` Regtest) | Vitest + Go unit |
| **Receive BTC** | Regtest faucet -> ZMQ `rawtx` -> `Pending` balance -> `generatetoaddress` -> `Available` UTXO | Go integration + E2E |
| **Send BTC** | PSBT built & signed locally -> `testmempoolaccept` -> `sendrawtransaction` -> real TXID returned | Go integration + E2E |
| **Local mining** | Regtest mining helper advances chain tip; Go Listener updates confirmations (`1..6`) | Go integration + E2E |
| **Balance accuracy** | PostgreSQL computed UTXO balance equals Bitcoin Core on-chain UTXOs for derived descriptors | Go integration |
| **Realtime UI** | Wallet B UI receives WebSocket event and updates balance/activity without manual refresh | Playwright |
| **Restart recovery** | Stop `listener` -> mine blocks offline -> restart `listener` -> resumes from `sync_checkpoints` and catches missed blocks | Go integration |
| **Duplicate events** | Re-delivering identical `rawtx` / `hashblock` produces zero duplicate rows or double-counted sats | Go integration |
| **Reorg recovery** | Regtest `invalidateblock` + mine competing longer chain -> listener rolls back orphan block, emits `wallet.transaction.reorged`, reconciles UTXOs | Go integration |
| **Network isolation** | Switching Regtest ↔ Signet never mixes UTXOs/addresses; sending `bc1q` on Regtest fails validation | Vitest + Go unit + E2E |
| **Seed security** | Network/payload interceptor verifies zero mnemonics, seeds, or `xprv`/`tprv` ever hit Go API or PostgreSQL | Go unit + Playwright |

---

## 3. Target Verification Commands (Windows PowerShell & Linux)

### Frontend (from `apps/web`)
```powershell
npm run check          # SvelteKit + TypeScript strict typecheck
npm run lint           # ESLint / Prettier check
npm run test:unit      # Vitest crypto & component tests
npx playwright test    # E2E tests (requires Regtest Docker stack running)
```

### Backend (from `services/api`)
```powershell
go vet ./...
go test ./...
go test -tags=integration ./...   # Requires Regtest bitcoind + PostgreSQL
```

### Graphify Refresh (from repo root)
```powershell
graphify update .
```
