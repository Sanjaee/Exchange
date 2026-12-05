# Security Architecture & Threat Model (`btc-wallet`)

## 1. Non-Custodial Security Invariants
1. **Client-Owned Key Custody**: Entropy generation (`window.crypto.getRandomValues`), BIP39 mnemonic encoding, PBKDF2/Argon2id key stretching, AES-256-GCM vault encryption, BIP32/BIP84 private key derivation, and PSBT signing occur **strictly inside the browser**.
2. **Backend Blindness to Secrets**: The Go API, Go Listener, Nginx logs, and PostgreSQL store **only public metadata** (`fingerprint`, `account_xpub`, output descriptors, `bc1q`/`tb1q`/`bcrt1q` addresses, UTXOs, public txs, and signed raw tx hex).
3. **Zero Plaintext Persistence**: Mnemonic phrases and master seeds are **never** written to `localStorage`, `sessionStorage`, `IndexedDB`, cookies, URL params, or console logs.
4. **Explicit Signing Gate**: Every outgoing transaction presents full decoded PSBT outputs, destination address, change address ownership, fee in sats/BTC, and requires explicit user approval before signing and broadcasting.

---

## 2. Trust Boundaries

```text
+-------------------------------------------------------------------+
| TRUSTED LOCAL BOUNDARY: User Browser                              |
|  - CSPRNG entropy & BIP39 mnemonic                                |
|  - Decrypted seed in volatile memory ONLY while unlocked          |
|  - Encrypted vault (AES-256-GCM + salt + KDF params) in IndexedDB |
|  - PSBT signing & own-change output verification                  |
+-------------------------------------------------------------------+
                 |  HTTPS / WSS
                 |  Allowed: xpub, descriptors, signed raw_tx_hex, settings
                 |  FORBIDDEN: mnemonic, seed, xprv, WIF, password
                 v
+-------------------------------------------------------------------+
| SEMI-TRUSTED INFRASTRUCTURE: Nginx + Go API + PostgreSQL          |
|  - Watch-only indexing & UTXO ledger                              |
|  - Input firewall rejecting key material                          |
|  - Bitcoin Core RPC verification (testmempoolaccept)              |
+-------------------------------------------------------------------+
                 |  RPC + ZMQ (Internal Docker Network Only)
                 v
+-------------------------------------------------------------------+
| BLOCKCHAIN NODE: Self-Hosted Bitcoin Core (Regtest/Signet/Mainnet)|
|  - No wallet RPC keys required for user funds                     |
|  - Isolated datadir per network                                   |
+-------------------------------------------------------------------+
```

---

## 3. Cryptographic Controls

| Layer | Specification |
| :--- | :--- |
| **Mnemonic Entropy** | `crypto.getRandomValues` (128-bit = 12 words, 256-bit = 24 words) via audited `@scure/bip39` |
| **Vault KDF** | PBKDF2-HMAC-SHA256 (`>= 600,000` iterations, WebCrypto native) or Argon2id (`64 MiB`, `t=3`, `p=1`) with unique 16-byte random salt per vault |
| **Vault Cipher** | AES-256-GCM with fresh 96-bit random IV on every encryption/password change; associated data binds `wallet_id` + schema version |
| **Key Lifecycle** | Decrypted master seed & leaf private keys are derived strictly inside ephemeral signing/unlock operations and immediately zeroed (`Uint8Array.fill(0)`) in `finally` blocks — never persisted in browser storage or reactive props. Tab `sessionStorage` retains only watch-only `xpub`/descriptor metadata with an inactivity deadline (`autoLockSeconds`, default 5m) so refreshes keep the UI unlocked until idle timeout, manual `Lock`, or tab close. |
| **Change Output Guard** | Before signing any PSBT, `signer.ts` re-derives the declared change address locally from `m/84'/coin'/0'/1/index` and verifies its `scriptPubKey` matches the PSBT change output — protecting against tampered API/UI state. |
| **Network Magic Guard** | `psbt.ts` and `address.ts` verify Bech32 HRP (`bc` = mainnet, `tb` = signet, `bcrt` = regtest) and BIP32 coin type (`0'` vs `1'`) match the active network before building or signing. |

---

## 4. Application & Infrastructure Hardening

### 4.1 Frontend (XSS & Supply-Chain Defense)
- **Strict Content-Security-Policy (CSP)** served by Nginx / SvelteKit:
  - `default-src 'self'`; `script-src 'self'`; `connect-src 'self' wss://<host>`; `object-src 'none'`; `base-uri 'none'`; `frame-ancestors 'none'`.
- **Zero Dynamic HTML Injection**: Never use `{@html ...}` for user-controlled or node-controlled strings (addresses, TXIDs, RPC errors).
- **Dependency Hygiene**: Pin cryptographic dependencies (`@scure/bip39`, `@scure/bip32`, `@scure/btc-signer`) via exact lockfiles (`package-lock.json`) and `npm audit`.
- **No Third-Party Trackers / Price APIs**: Zero outbound calls to external market/analytics domains.

### 4.2 Backend (Go API & PostgreSQL)
- **Secret Leak Guard Middleware**: Reject any request body containing `xprv`, `tprv`, `zprv`, `wif`, `mnemonic`, or 12/24-word patterns (`400 CUSTODY_VIOLATION`).
- **Log Redaction**: Never log raw request bodies on auth/wallet routes or full user-supplied strings unescaped.
- **Database Parameterization**: All SQL queries use prepared/parameterized statements (`pgx`); zero string interpolation.
- **Mainnet Activation Gate**: Mainnet API endpoints refuse requests unless `MAINNET_ENABLED=true` is explicitly configured in backend environment AND user confirmed `mainnet_acknowledged = true`.
- **Bitcoin Core Isolation**: RPC port bound strictly to internal Docker bridge (`127.0.0.1` / `bitcoind` service), never exposed publicly.

---

## 5. Web Wallet Limitations & Hardware Wallet Guidance
Even with client-side encryption and strict CSP, **any browser-based software wallet** shares inherent threat surfaces:
1. **Browser Extensions & Compromised Host**: Malicious browser extensions or OS malware with memory/DOM read access can intercept passwords or unlocked key material.
2. **Storage Clearing**: Clearing browser site data deletes the encrypted local vault — **only the offline 12/24-word recovery phrase recovers funds**.
3. **Production Mainnet Recommendation**:
   - Use small operational balances in browser hot wallets.
   - For high-value Mainnet holdings, pair PSBT workflows with a **dedicated hardware signing device (cold storage)** or air-gapped signer (`PSBT` export/import).
   - Keep this explicitly documented in `/settings/security` and onboarding warnings.
