# Database Schema & ERD (`btc-wallet`)

PostgreSQL stores **public watch-only wallet metadata, derived public addresses, UTXOs, transactions, block headers, sync checkpoints, settings, and security audit logs**.
**Zero private keys, mnemonics, seeds, or `xprv`/`tprv` strings are ever stored in any table.**

---

## 1. Entity-Relationship Diagram (ERD)

```mermaid
erDiagram
    wallets ||--o{ wallet_descriptors : owns
    wallets ||--o{ wallet_settings : configures
    wallets ||--o{ audit_events : records
    wallet_descriptors ||--o{ addresses : derives
    addresses ||--o{ transaction_outputs : receives
    addresses ||--o{ utxos : holds
    blocks ||--o{ transactions : confirms
    transactions ||--o{ transaction_inputs : spends
    transactions ||--o{ transaction_outputs : creates
    transaction_outputs ||--o| utxos : tracks

    wallets {
        uuid id PK
        text label
        text fingerprint
        timestamptz created_at
        timestamptz updated_at
    }

    wallet_descriptors {
        uuid id PK
        uuid wallet_id FK
        text network
        text chain
        text account_xpub
        text descriptor
        integer gap_limit
        integer next_index
        timestamptz created_at
    }

    addresses {
        uuid id PK
        uuid wallet_id FK
        uuid descriptor_id FK
        text network
        text chain
        integer derivation_index
        text address
        bytea script_pubkey
        boolean is_used
        timestamptz created_at
    }

    blocks {
        bigserial id PK
        text network
        text hash
        integer height
        text prev_hash
        timestamptz block_time
        boolean is_canonical
        timestamptz indexed_at
    }

    transactions {
        uuid id PK
        text network
        text txid
        text raw_hex
        text block_hash
        integer block_height
        integer confirmations
        text status
        bigint fee_sats
        integer vsize
        timestamptz first_seen_at
        timestamptz block_time
        timestamptz updated_at
    }

    transaction_inputs {
        bigserial id PK
        text network
        text spending_txid
        integer vin
        text prev_txid
        integer prev_vout
        bigint value_sats
        uuid address_id FK
    }

    transaction_outputs {
        bigserial id PK
        text network
        text txid
        integer vout
        bigint value_sats
        bytea script_pubkey
        text address
        uuid address_id FK
        boolean is_mine
        boolean is_change
    }

    utxos {
        uuid id PK
        text network
        uuid wallet_id FK
        uuid address_id FK
        text txid
        integer vout
        bigint value_sats
        bytea script_pubkey
        integer block_height
        boolean is_confirmed
        boolean is_spent
        text spent_by_txid
        boolean is_locked
        timestamptz created_at
        timestamptz updated_at
    }

    sync_checkpoints {
        text network PK
        integer last_height
        text last_block_hash
        timestamptz updated_at
    }

    wallet_settings {
        uuid wallet_id PK
        text active_network
        text display_unit
        integer auto_lock_seconds
        boolean mainnet_acknowledged
        timestamptz updated_at
    }

    audit_events {
        bigserial id PK
        uuid wallet_id FK
        text network
        text event_type
        jsonb metadata
        timestamptz created_at
    }
```

---

## 2. Table Definitions & Constraints

### Shared Domain Types
- `network` values: `CHECK (network IN ('regtest', 'signet', 'mainnet'))`
- All Bitcoin monetary values use `BIGINT` in **satoshis** (`1 BTC = 100,000,000 sats`). Never use floating-point types.

### 2.1 `wallets`
Public metadata identifying a locally created/imported wallet.
- `id UUID PRIMARY KEY`
- `label TEXT NOT NULL`
- `fingerprint CHAR(8) NOT NULL` (BIP32 master key fingerprint in hex, e.g., `73c5da0a` — public metadata only)
- `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`
- `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`

### 2.2 `wallet_descriptors`
Account-level watch-only descriptors per `(wallet_id, network, chain)`.
- `id UUID PRIMARY KEY`
- `wallet_id UUID NOT NULL REFERENCES wallets(id) ON DELETE CASCADE`
- `network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet'))`
- `chain TEXT NOT NULL CHECK (chain IN ('external', 'internal'))` (`external` = `0/*` receive, `internal` = `1/*` change)
- `account_xpub TEXT NOT NULL` (Base58 extended public key at `m/84'/coin'/0'`)
- `descriptor TEXT NOT NULL` (e.g., `wpkh([73c5da0a/84'/1'/0']tpub.../0/*)`)
- `gap_limit INTEGER NOT NULL DEFAULT 20 CHECK (gap_limit >= 20)`
- `next_index INTEGER NOT NULL DEFAULT 0 CHECK (next_index >= 0)`
- `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`
- **Unique**: `UNIQUE (wallet_id, network, chain)`

> **Design Note**: Storing separate `external` and `internal` descriptor rows ensures `(network, descriptor_id, derivation_index)` uniquely identifies every derived receive and change address without collisions at index `0`.

### 2.3 `addresses`
Derived Native SegWit P2WPKH addresses tracked by the indexer.
- `id UUID PRIMARY KEY`
- `wallet_id UUID NOT NULL REFERENCES wallets(id) ON DELETE CASCADE`
- `descriptor_id UUID NOT NULL REFERENCES wallet_descriptors(id) ON DELETE CASCADE`
- `network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet'))`
- `chain TEXT NOT NULL CHECK (chain IN ('external', 'internal'))`
- `derivation_index INTEGER NOT NULL CHECK (derivation_index >= 0)`
- `address TEXT NOT NULL` (`bc1q...` / `tb1q...` / `bcrt1q...`)
- `script_pubkey BYTEA NOT NULL` (22-byte witness v0 P2WPKH program `0x0014 || hash160`)
- `is_used BOOLEAN NOT NULL DEFAULT false`
- `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`
- **Mandatory Unique**: `UNIQUE (network, descriptor_id, derivation_index)`
- **Lookup Indexes**: `UNIQUE (network, address)`, `INDEX idx_addresses_script ON addresses(network, script_pubkey)`

### 2.4 `blocks`
Indexed block chain history for canonical tip verification and reorg rollback.
- `id BIGSERIAL PRIMARY KEY`
- `network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet'))`
- `hash CHAR(64) NOT NULL`
- `height INTEGER NOT NULL CHECK (height >= 0)`
- `prev_hash CHAR(64) NOT NULL`
- `block_time TIMESTAMPTZ NOT NULL`
- `is_canonical BOOLEAN NOT NULL DEFAULT true`
- `indexed_at TIMESTAMPTZ NOT NULL DEFAULT now()`
- **Unique**: `UNIQUE (network, hash)`
- **Partial Unique**: `CREATE UNIQUE INDEX uq_canonical_block_height ON blocks(network, height) WHERE is_canonical = true;`

### 2.5 `transactions`
Unique transaction headers per network.
- `id UUID PRIMARY KEY`
- `network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet'))`
- `txid CHAR(64) NOT NULL`
- `raw_hex TEXT` (nullable if pruned; populated on broadcast/ZMQ/scanner)
- `block_hash CHAR(64)`
- `block_height INTEGER`
- `confirmations INTEGER NOT NULL DEFAULT 0 CHECK (confirmations >= 0)`
- `status TEXT NOT NULL CHECK (status IN ('pending', 'confirming', 'confirmed', 'failed', 'reorged'))`
- `fee_sats BIGINT`
- `vsize INTEGER`
- `first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now()`
- `block_time TIMESTAMPTZ`
- `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`
- **Mandatory Unique**: `UNIQUE (network, txid)`
- **Index**: `INDEX idx_tx_network_status_height ON transactions(network, status, block_height DESC)`

### 2.6 `transaction_inputs`
Inputs consumed by indexed transactions.
- `id BIGSERIAL PRIMARY KEY`
- `network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet'))`
- `spending_txid CHAR(64) NOT NULL`
- `vin INTEGER NOT NULL CHECK (vin >= 0)`
- `prev_txid CHAR(64) NOT NULL`
- `prev_vout INTEGER NOT NULL CHECK (prev_vout >= 0)`
- `value_sats BIGINT`
- `address_id UUID REFERENCES addresses(id) ON DELETE SET NULL`
- **Unique**: `UNIQUE (network, spending_txid, vin)`
- **Foreign Key**: `FOREIGN KEY (network, spending_txid) REFERENCES transactions(network, txid) ON DELETE CASCADE`

### 2.7 `transaction_outputs`
Every output of indexed transactions relevant to tracked wallets (and external counterparty outputs for UI tx detail).
- `id BIGSERIAL PRIMARY KEY`
- `network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet'))`
- `txid CHAR(64) NOT NULL`
- `vout INTEGER NOT NULL CHECK (vout >= 0)`
- `value_sats BIGINT NOT NULL CHECK (value_sats >= 0)`
- `script_pubkey BYTEA NOT NULL`
- `address TEXT`
- `address_id UUID REFERENCES addresses(id) ON DELETE SET NULL`
- `is_mine BOOLEAN NOT NULL DEFAULT false`
- `is_change BOOLEAN NOT NULL DEFAULT false`
- **Unique**: `UNIQUE (network, txid, vout)`
- **Foreign Key**: `FOREIGN KEY (network, txid) REFERENCES transactions(network, txid) ON DELETE CASCADE`

### 2.8 `utxos`
Spendable and pending wallet-owned outputs (`(network, txid, vout)`).
- `id UUID PRIMARY KEY`
- `network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet'))`
- `wallet_id UUID NOT NULL REFERENCES wallets(id) ON DELETE CASCADE`
- `address_id UUID NOT NULL REFERENCES addresses(id) ON DELETE CASCADE`
- `txid CHAR(64) NOT NULL`
- `vout INTEGER NOT NULL CHECK (vout >= 0)`
- `value_sats BIGINT NOT NULL CHECK (value_sats > 0)`
- `script_pubkey BYTEA NOT NULL`
- `block_height INTEGER`
- `is_confirmed BOOLEAN NOT NULL DEFAULT false`
- `is_spent BOOLEAN NOT NULL DEFAULT false`
- `spent_by_txid CHAR(64)`
- `is_locked BOOLEAN NOT NULL DEFAULT false` (user coin-control lock)
- `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`
- `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`
- **Mandatory Unique**: `UNIQUE (network, txid, vout)`
- **Balance Query Index**: `INDEX idx_utxos_wallet_net_spendable ON utxos(wallet_id, network, is_spent, is_confirmed, is_locked)`

### 2.9 `sync_checkpoints`
Sequential block scanner watermark per network.
- `network TEXT PRIMARY KEY CHECK (network IN ('regtest', 'signet', 'mainnet'))`
- `last_height INTEGER NOT NULL DEFAULT -1`
- `last_block_hash CHAR(64)`
- `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`

### 2.10 `wallet_settings`
User preferences and network selector state per wallet.
- `wallet_id UUID PRIMARY KEY REFERENCES wallets(id) ON DELETE CASCADE`
- `active_network TEXT NOT NULL DEFAULT 'regtest' CHECK (active_network IN ('regtest', 'signet', 'mainnet'))`
- `display_unit TEXT NOT NULL DEFAULT 'btc' CHECK (display_unit IN ('btc', 'sats'))`
- `auto_lock_seconds INTEGER NOT NULL DEFAULT 300 CHECK (auto_lock_seconds >= 0)`
- `mainnet_acknowledged BOOLEAN NOT NULL DEFAULT false`
- `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`

### 2.11 `audit_events`
Append-only operational and security audit log (strictly public metadata).
- `id BIGSERIAL PRIMARY KEY`
- `wallet_id UUID REFERENCES wallets(id) ON DELETE SET NULL`
- `network TEXT CHECK (network IN ('regtest', 'signet', 'mainnet'))`
- `event_type TEXT NOT NULL` (e.g. `wallet.registered`, `network.switched`, `tx.broadcast`, `utxo.locked`, `reorg.reconciled`)
- `metadata JSONB NOT NULL DEFAULT '{}'::jsonb`
- `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`

---

## 3. Balance Computation & Atomic Update Rules

### Balance Definitions (Computed from `utxos`, never a mutable balance column)
- **Available (`spendable_sats`)**: `SUM(value_sats)` where `is_spent = false AND is_confirmed = true AND is_locked = false`
- **Pending (`pending_sats`)**: `SUM(value_sats)` where `is_spent = false AND is_confirmed = false`
- **Locked (`locked_sats`)**: `SUM(value_sats)` where `is_spent = false AND is_confirmed = true AND is_locked = true`
- **Total (`total_sats`)**: `available_sats + pending_sats + locked_sats`

### Atomic Block & Reorg Transactions
1. **Block Connect (`BEGIN` ... `COMMIT`)**:
   - Insert `blocks` row (`is_canonical = true`).
   - Upsert matched `transactions` (`status = 'confirming'` if `1..5` confs, `'confirmed'` if `>= 6`, `block_height`, `block_hash`, `block_time`).
   - Upsert `transaction_inputs` & `transaction_outputs`; mark matched `addresses.is_used = true` and extend `addresses` if remaining unused tail `< gap_limit`.
   - Upsert newly created wallet outputs into `utxos` (`is_confirmed = true`).
   - Mark spent inputs in `utxos` (`is_spent = true, spent_by_txid = txid`).
   - Increment `confirmations = tip_height - block_height + 1` for canonical transactions.
   - Update `sync_checkpoints`.
2. **Reorg Rollback (`BEGIN` ... `COMMIT`)**:
   - Find highest canonical `block_height` whose hash still matches Bitcoin Core `getblockhash(height)` (common ancestor `H`).
   - For all blocks in `(network, height > H, is_canonical = true)`:
     - Set `blocks.is_canonical = false`.
     - Reset affected `transactions` to `status = 'reorged', block_hash = NULL, block_height = NULL, confirmations = 0`.
     - Delete UTXOs created strictly by rolled-back txs if no longer in mempool (or set `is_confirmed = false` if still in mempool).
     - Restore `utxos.is_spent = false, spent_by_txid = NULL` where `spent_by_txid` belonged exclusively to a rolled-back block (and isn't in mempool).
   - Reset `sync_checkpoints` to `(H, ancestor_hash)` and immediately replay canonical chain forward to tip.
