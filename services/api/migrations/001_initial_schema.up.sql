-- 001_initial_schema.up.sql
-- Non-custodial BTC wallet schema: public metadata, watch-only descriptors, UTXO ledger, blocks, checkpoints, audit log.
-- Strictly forbids storing mnemonics, seeds, xprvs, or private keys.

CREATE TABLE IF NOT EXISTS wallets (
    id UUID PRIMARY KEY,
    label TEXT NOT NULL,
    fingerprint CHAR(8) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS wallet_descriptors (
    id UUID PRIMARY KEY,
    wallet_id UUID NOT NULL REFERENCES wallets(id) ON DELETE CASCADE,
    network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet')),
    chain TEXT NOT NULL CHECK (chain IN ('external', 'internal')),
    account_xpub TEXT NOT NULL,
    descriptor TEXT NOT NULL,
    gap_limit INTEGER NOT NULL DEFAULT 20 CHECK (gap_limit >= 20),
    next_index INTEGER NOT NULL DEFAULT 0 CHECK (next_index >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_wallet_descriptor_chain UNIQUE (wallet_id, network, chain)
);

CREATE TABLE IF NOT EXISTS addresses (
    id UUID PRIMARY KEY,
    wallet_id UUID NOT NULL REFERENCES wallets(id) ON DELETE CASCADE,
    descriptor_id UUID NOT NULL REFERENCES wallet_descriptors(id) ON DELETE CASCADE,
    network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet')),
    chain TEXT NOT NULL CHECK (chain IN ('external', 'internal')),
    derivation_index INTEGER NOT NULL CHECK (derivation_index >= 0),
    address TEXT NOT NULL,
    script_pubkey BYTEA NOT NULL,
    is_used BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_address_descriptor_index UNIQUE (network, descriptor_id, derivation_index),
    CONSTRAINT uq_address_network_value UNIQUE (network, address)
);

CREATE INDEX IF NOT EXISTS idx_addresses_script ON addresses(network, script_pubkey);
CREATE INDEX IF NOT EXISTS idx_addresses_wallet_net_chain ON addresses(wallet_id, network, chain, derivation_index);

CREATE TABLE IF NOT EXISTS blocks (
    id BIGSERIAL PRIMARY KEY,
    network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet')),
    hash CHAR(64) NOT NULL,
    height INTEGER NOT NULL CHECK (height >= 0),
    prev_hash CHAR(64) NOT NULL,
    block_time TIMESTAMPTZ NOT NULL,
    is_canonical BOOLEAN NOT NULL DEFAULT true,
    indexed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_block_network_hash UNIQUE (network, hash)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_canonical_block_height
    ON blocks(network, height) WHERE is_canonical = true;

CREATE TABLE IF NOT EXISTS transactions (
    id UUID PRIMARY KEY,
    network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet')),
    txid CHAR(64) NOT NULL,
    raw_hex TEXT,
    block_hash CHAR(64),
    block_height INTEGER,
    confirmations INTEGER NOT NULL DEFAULT 0 CHECK (confirmations >= 0),
    status TEXT NOT NULL CHECK (status IN ('pending', 'confirming', 'confirmed', 'failed', 'reorged')),
    fee_sats BIGINT,
    vsize INTEGER,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    block_time TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_transaction_network_txid UNIQUE (network, txid)
);

CREATE INDEX IF NOT EXISTS idx_tx_network_status_height
    ON transactions(network, status, block_height DESC);

CREATE TABLE IF NOT EXISTS transaction_inputs (
    id BIGSERIAL PRIMARY KEY,
    network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet')),
    spending_txid CHAR(64) NOT NULL,
    vin INTEGER NOT NULL CHECK (vin >= 0),
    prev_txid CHAR(64) NOT NULL,
    prev_vout INTEGER NOT NULL CHECK (prev_vout >= 0),
    value_sats BIGINT,
    address_id UUID REFERENCES addresses(id) ON DELETE SET NULL,
    CONSTRAINT uq_tx_input_vin UNIQUE (network, spending_txid, vin),
    CONSTRAINT fk_tx_input_tx FOREIGN KEY (network, spending_txid)
        REFERENCES transactions(network, txid) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS transaction_outputs (
    id BIGSERIAL PRIMARY KEY,
    network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet')),
    txid CHAR(64) NOT NULL,
    vout INTEGER NOT NULL CHECK (vout >= 0),
    value_sats BIGINT NOT NULL CHECK (value_sats >= 0),
    script_pubkey BYTEA NOT NULL,
    address TEXT,
    address_id UUID REFERENCES addresses(id) ON DELETE SET NULL,
    is_mine BOOLEAN NOT NULL DEFAULT false,
    is_change BOOLEAN NOT NULL DEFAULT false,
    CONSTRAINT uq_tx_output_vout UNIQUE (network, txid, vout),
    CONSTRAINT fk_tx_output_tx FOREIGN KEY (network, txid)
        REFERENCES transactions(network, txid) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS utxos (
    id UUID PRIMARY KEY,
    network TEXT NOT NULL CHECK (network IN ('regtest', 'signet', 'mainnet')),
    wallet_id UUID NOT NULL REFERENCES wallets(id) ON DELETE CASCADE,
    address_id UUID NOT NULL REFERENCES addresses(id) ON DELETE CASCADE,
    txid CHAR(64) NOT NULL,
    vout INTEGER NOT NULL CHECK (vout >= 0),
    value_sats BIGINT NOT NULL CHECK (value_sats > 0),
    script_pubkey BYTEA NOT NULL,
    block_height INTEGER,
    is_confirmed BOOLEAN NOT NULL DEFAULT false,
    is_spent BOOLEAN NOT NULL DEFAULT false,
    spent_by_txid CHAR(64),
    is_locked BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_utxo_network_outpoint UNIQUE (network, txid, vout)
);

CREATE INDEX IF NOT EXISTS idx_utxos_wallet_net_spendable
    ON utxos(wallet_id, network, is_spent, is_confirmed, is_locked);

CREATE TABLE IF NOT EXISTS sync_checkpoints (
    network TEXT PRIMARY KEY CHECK (network IN ('regtest', 'signet', 'mainnet')),
    last_height INTEGER NOT NULL DEFAULT -1,
    last_block_hash CHAR(64),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO sync_checkpoints (network, last_height)
VALUES ('regtest', -1), ('signet', -1), ('mainnet', -1)
ON CONFLICT (network) DO NOTHING;

CREATE TABLE IF NOT EXISTS wallet_settings (
    wallet_id UUID PRIMARY KEY REFERENCES wallets(id) ON DELETE CASCADE,
    active_network TEXT NOT NULL DEFAULT 'regtest' CHECK (active_network IN ('regtest', 'signet', 'mainnet')),
    display_unit TEXT NOT NULL DEFAULT 'btc' CHECK (display_unit IN ('btc', 'sats')),
    auto_lock_seconds INTEGER NOT NULL DEFAULT 300 CHECK (auto_lock_seconds >= 0),
    mainnet_acknowledged BOOLEAN NOT NULL DEFAULT false,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS audit_events (
    id BIGSERIAL PRIMARY KEY,
    wallet_id UUID REFERENCES wallets(id) ON DELETE SET NULL,
    network TEXT CHECK (network IN ('regtest', 'signet', 'mainnet')),
    event_type TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_audit_wallet_created
    ON audit_events(wallet_id, created_at DESC);
