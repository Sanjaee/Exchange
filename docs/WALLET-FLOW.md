# Wallet Cryptography & Transaction Flows (`btc-wallet`)

## 1. Key Derivation & Address Standard (BIP39 → BIP32 → BIP84)

| Parameter | Mainnet | Signet | Regtest |
| :--- | :--- | :--- | :--- |
| **Standard** | BIP84 Native SegWit (`P2WPKH`) | BIP84 Native SegWit (`P2WPKH`) | BIP84 Native SegWit (`P2WPKH`) |
| **Account Path** | `m/84'/0'/0'` | `m/84'/1'/0'` | `m/84'/1'/0'` |
| **Receive Chain** | `m/84'/0'/0'/0/i` | `m/84'/1'/0'/0/i` | `m/84'/1'/0'/0/i` |
| **Change Chain** | `m/84'/0'/0'/1/i` | `m/84'/1'/0'/1/i` | `m/84'/1'/0'/1/i` |
| **Address Prefix** | `bc1q...` (`hrp = "bc"`) | `tb1q...` (`hrp = "tb"`) | `bcrt1q...` (`hrp = "bcrt"`) |
| **Account XPUB Prefix** | `xpub` (exported in `wpkh(...)` descriptor) | `tpub` (exported in `wpkh(...)` descriptor) | `tpub` (exported in `wpkh(...)` descriptor) |

### Creation & Encryption Sequence (Browser Only)
1. Generate 128-bit (12 words) or 24-word (256-bit) entropy via `crypto.getRandomValues`.
2. Encode to BIP39 mnemonic (`@scure/bip39` English wordlist); force user verification of 3–4 sampled word positions.
3. Convert mnemonic → 64-byte seed (`mnemonicToSeed`), compute master BIP32 key (`@scure/bip32`) and 4-byte master fingerprint.
4. Derive public account keys (`m/84'/0'/0'` and `m/84'/1'/0'`); construct external (`.../0/*`) and internal (`.../1/*`) descriptors.
5. Derive KDF key from user password + random salt; encrypt mnemonic/seed via AES-256-GCM; persist ciphertext + salt + IV in IndexedDB. **Zero plaintext secrets stored.**
6. POST only `{ label, fingerprint, network, account_xpub, external_descriptor, internal_descriptor }` to Go API.

---

## 2. Receive & Gap Limit Discovery
1. Go API initializes `gap_limit = 20` derived addresses for both `external` (`0..19`) and `internal` (`0..19`) chains.
2. `/receive` displays the lowest unused `external` index (`is_used = false`), its QR URI (`bitcoin:<addr>`), and derivation path.
3. Clicking **Next Address** requests `POST /api/v1/wallets/{id}/addresses/derive-next`, advancing `next_index` and extending lookahead addresses whenever fewer than `gap_limit` unused addresses remain ahead.
4. **Wallet Recovery Discovery**:
   - Browser re-derives `account_xpub` from restored mnemonic and registers descriptors with Go API.
   - Go Listener scans blocks/mempool across gap windows of 20 consecutive unused addresses (expanding window whenever activity hits an index `>= current_max - 20`), restoring all historical UTXOs and transactions automatically.

---

## 3. Send BTC & PSBT Pipeline

```mermaid
sequenceDiagram
    participant U as User
    participant UI as SvelteKit UI
    participant Signer as Local PSBT Signer
    participant API as Go API
    participant Core as Bitcoin Core

    U->>UI: Enter recipient + amount + fee tier
    UI->>API: GET /utxos & GET /fees/estimate
    UI->>UI: Coin selection (exclude spent, unconfirmed*, & locked UTXOs)
    Note over UI: Estimate P2WPKH vsize:<br/>~10.5 overhead + 68*inputs + 31*outputs vB
    UI->>Signer: Build unsigned PSBT (witnessUtxo + bip32Derivation)
    Signer-->>U: Display Review Card (Inputs, Recipient, Change, Fee, Total)
    U->>Signer: Explicit Confirm (+ Password if locked)
    Signer->>Signer: Verify own change scriptPubKey matches local m/84'/coin'/0'/1/k
    Signer->>Signer: Sign all SegWit inputs & verify signatures
    Signer->>Signer: Finalize PSBT -> extract raw_tx_hex
    Signer->>API: POST /transactions/broadcast { wallet_id, network, raw_tx_hex }
    API->>Core: testmempoolaccept([raw_tx_hex])
    Core-->>API: allowed: true
    API->>Core: sendrawtransaction(raw_tx_hex)
    Core-->>API: txid
    API-->>UI: 201 { txid, status: "pending" }
```

### Transaction Construction Edge Cases
- **Dust Threshold**: Never create an output or change output `< 546 sats` (`P2WPKH` non-dust standard). If leftover change `< 546 sats`, absorb into miner fee and surface exact fee impact in Review UI.
- **Max / Sweep**: `max_sendable = sum(selected_spendable_utxos) - fee(inputs, 1 output)`. No change output is generated on a clean sweep.
- **RBF Signaling**: Set input `nSequence = 0xfffffffd` (opt-in BIP125 RBF) cleanly for future fee-bump compatibility.
- **Unconfirmed Change Policy**: Default automatic selection prefers confirmed UTXOs (`is_confirmed = true, is_locked = false`).

---

## 4. Realtime Indexing & Confirmation Lifecycle
1. **Mempool (`0 conf`)**: ZMQ `rawtx` arrives -> Go Listener parses tx, matches `vout.scriptPubKey` against `addresses`, updates `transactions(status='pending')`, creates `utxos(is_confirmed=false)`, emits `wallet.transaction.detected` + `wallet.balance.updated`.
2. **Block Mined (`1..5 conf`)**: ZMQ `hashblock` (and periodic sequential scanner poll) fetches block -> verifies `prev_hash == sync_checkpoints.last_block_hash` -> atomically marks block canonical, transitions tx to `confirming`, marks UTXOs `is_confirmed=true` and consumed inputs `is_spent=true`, emits `wallet.transaction.confirming` + `wallet.balance.updated`.
3. **Finalized (`6+ conf`)**: Subsequent blocks increment `confirmations`; at `>= 6` status becomes `confirmed` and emits `wallet.transaction.confirmed`.
4. **Reorg (`prev_hash` mismatch)**: Listener walks backward to common ancestor, sets orphaned blocks `is_canonical=false`, rolls back affected txs to `reorged`, restores spent UTXOs, emits `wallet.transaction.reorged`, and replays canonical blocks from ancestor to tip.
