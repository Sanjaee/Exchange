package repository

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type SyncCheckpoint struct {
	Network       string
	LastHeight    int
	LastBlockHash string
}

type AddressMatch struct {
	AddressID       uuid.UUID
	WalletID        uuid.UUID
	DescriptorID    uuid.UUID
	Chain           string
	DerivationIndex int
	AccountXpub     string
	GapLimit        int
	Address         string
	ScriptPubKey    []byte
}

type IndexedInput struct {
	Vin       int
	PrevTxID  string
	PrevVout  int
	ValueSats *int64
}

type IndexedOutput struct {
	Vout         int
	ValueSats    int64
	ScriptPubKey []byte
	Address      string
}

type IndexedTx struct {
	TxID      string
	RawHex    string
	FeeSats   *int64
	VSize     int
	Inputs    []IndexedInput
	Outputs   []IndexedOutput
}

type IndexedBlock struct {
	Network   string
	Hash      string
	Height    int
	PrevHash  string
	BlockTime time.Time
	Txs       []IndexedTx
}

type WalletImpact struct {
	WalletID uuid.UUID
	TxID     string
	Status   string
}

func (r *Repository) GetCheckpoint(ctx context.Context, network string) (SyncCheckpoint, error) {
	var cp SyncCheckpoint
	var hashPtr *string
	err := r.pool.QueryRow(ctx, `
		SELECT network, last_height, last_block_hash
		FROM sync_checkpoints WHERE network = $1
	`, network).Scan(&cp.Network, &cp.LastHeight, &hashPtr)
	if err != nil {
		return SyncCheckpoint{}, err
	}
	if hashPtr != nil {
		cp.LastBlockHash = *hashPtr
	}
	return cp, nil
}

func (r *Repository) GetCanonicalBlockHashAtHeight(ctx context.Context, network string, height int) (string, bool, error) {
	var hash string
	err := r.pool.QueryRow(ctx, `
		SELECT hash FROM blocks
		WHERE network = $1 AND height = $2 AND is_canonical = true
	`, network, height).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return hash, true, nil
}

func matchScriptsTx(ctx context.Context, tx pgx.Tx, network string, scripts [][]byte) (map[string]AddressMatch, error) {
	out := make(map[string]AddressMatch)
	if len(scripts) == 0 {
		return out, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT a.id, a.wallet_id, a.descriptor_id, a.chain, a.derivation_index, d.account_xpub, d.gap_limit, a.address, a.script_pubkey
		FROM addresses a
		JOIN wallet_descriptors d ON d.id = a.descriptor_id
		WHERE a.network = $1 AND a.script_pubkey = ANY($2)
	`, network, scripts)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var m AddressMatch
		if err := rows.Scan(&m.AddressID, &m.WalletID, &m.DescriptorID, &m.Chain, &m.DerivationIndex, &m.AccountXpub, &m.GapLimit, &m.Address, &m.ScriptPubKey); err != nil {
			return nil, err
		}
		out[hex.EncodeToString(m.ScriptPubKey)] = m
	}
	return out, rows.Err()
}

func lookupSpentUTXOInputTx(ctx context.Context, tx pgx.Tx, network, prevTxID string, prevVout int) (uuid.UUID, uuid.UUID, int64, bool, error) {
	var walletID, addrID uuid.UUID
	var valueSats int64
	err := tx.QueryRow(ctx, `
		SELECT wallet_id, address_id, value_sats
		FROM utxos
		WHERE network = $1 AND txid = $2 AND vout = $3
	`, network, prevTxID, prevVout).Scan(&walletID, &addrID, &valueSats)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, uuid.Nil, 0, false, nil
	}
	if err != nil {
		return uuid.Nil, uuid.Nil, 0, false, err
	}
	return walletID, addrID, valueSats, true, nil
}

// IndexMempoolTxAtomic idempotently indexes a 0-conf transaction when it affects at least one tracked wallet address or UTXO.
func (r *Repository) IndexMempoolTxAtomic(ctx context.Context, network string, itx IndexedTx) ([]WalletImpact, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	impacts, err := upsertTxWithEffects(ctx, tx, network, nil, nil, 0, nil, itx)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return impacts, nil
}

// ConnectBlockAtomic processes an entire canonical block inside one PostgreSQL transaction.
func (r *Repository) ConnectBlockAtomic(ctx context.Context, blk IndexedBlock) ([]WalletImpact, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO blocks (network, hash, height, prev_hash, block_time, is_canonical)
		VALUES ($1, $2, $3, $4, $5, true)
		ON CONFLICT (network, hash) DO UPDATE SET
			height = EXCLUDED.height,
			prev_hash = EXCLUDED.prev_hash,
			block_time = EXCLUDED.block_time,
			is_canonical = true
	`, blk.Network, blk.Hash, blk.Height, blk.PrevHash, blk.BlockTime); err != nil {
		return nil, fmt.Errorf("upsert block %d: %w", blk.Height, err)
	}

	var allImpacts []WalletImpact
	for _, itx := range blk.Txs {
		impacts, err := upsertTxWithEffects(ctx, tx, blk.Network, &blk.Hash, &blk.Height, 1, &blk.BlockTime, itx)
		if err != nil {
			return nil, err
		}
		allImpacts = append(allImpacts, impacts...)
	}

	// Increment confirmations on all canonical confirmed transactions at or below this block height.
	if _, err := tx.Exec(ctx, `
		UPDATE transactions SET
			confirmations = ($2 - block_height + 1),
			status = CASE
				WHEN ($2 - block_height + 1) >= 6 THEN 'confirmed'
				ELSE 'confirming'
			END,
			updated_at = now()
		WHERE network = $1
		  AND block_height IS NOT NULL
		  AND block_height <= $2
		  AND status IN ('confirming', 'confirmed')
	`, blk.Network, blk.Height); err != nil {
		return nil, fmt.Errorf("increment confirmations at height %d: %w", blk.Height, err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE sync_checkpoints
		SET last_height = $2, last_block_hash = $3, updated_at = now()
		WHERE network = $1
	`, blk.Network, blk.Height, blk.Hash); err != nil {
		return nil, fmt.Errorf("update checkpoint %d: %w", blk.Height, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return allImpacts, nil
}

func upsertTxWithEffects(
	ctx context.Context,
	tx pgx.Tx,
	network string,
	blockHash *string,
	blockHeight *int,
	confs int,
	blockTime *time.Time,
	itx IndexedTx,
) ([]WalletImpact, error) {
	scripts := make([][]byte, 0, len(itx.Outputs))
	for _, o := range itx.Outputs {
		if len(o.ScriptPubKey) > 0 {
			scripts = append(scripts, o.ScriptPubKey)
		}
	}

	matches, err := matchScriptsTx(ctx, tx, network, scripts)
	if err != nil {
		return nil, err
	}

	type spentMatch struct {
		vin      int
		walletID uuid.UUID
		addrID   uuid.UUID
		valSats  int64
	}
	var spentMatches []spentMatch
	for _, inp := range itx.Inputs {
		if inp.PrevTxID == "" {
			continue
		}
		wID, aID, val, found, err := lookupSpentUTXOInputTx(ctx, tx, network, inp.PrevTxID, inp.PrevVout)
		if err != nil {
			return nil, err
		}
		if found {
			spentMatches = append(spentMatches, spentMatch{vin: inp.Vin, walletID: wID, addrID: aID, valSats: val})
		}
	}

	if len(matches) == 0 && len(spentMatches) == 0 {
		return nil, nil
	}

	status := "pending"
	isConfirmed := false
	if blockHeight != nil {
		isConfirmed = true
		if confs >= 6 {
			status = "confirmed"
		} else {
			status = "confirming"
		}
	}

	var vsizePtr *int
	if itx.VSize > 0 {
		vsizePtr = &itx.VSize
	}

	// Never downgrade an already-confirmed canonical tx back to pending if a duplicate ZMQ rawtx arrives late.
	if _, err := tx.Exec(ctx, `
		INSERT INTO transactions (id, network, txid, raw_hex, block_hash, block_height, confirmations, status, fee_sats, vsize, block_time)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (network, txid) DO UPDATE SET
			raw_hex = COALESCE(NULLIF(EXCLUDED.raw_hex, ''), transactions.raw_hex),
			block_hash = COALESCE(EXCLUDED.block_hash, transactions.block_hash),
			block_height = COALESCE(EXCLUDED.block_height, transactions.block_height),
			confirmations = GREATEST(transactions.confirmations, EXCLUDED.confirmations),
			status = CASE
				WHEN EXCLUDED.block_height IS NOT NULL THEN EXCLUDED.status
				WHEN transactions.block_height IS NOT NULL THEN transactions.status
				ELSE EXCLUDED.status
			END,
			fee_sats = COALESCE(EXCLUDED.fee_sats, transactions.fee_sats),
			vsize = COALESCE(EXCLUDED.vsize, transactions.vsize),
			block_time = COALESCE(EXCLUDED.block_time, transactions.block_time),
			updated_at = now()
	`, uuid.New(), network, itx.TxID, itx.RawHex, blockHash, blockHeight, confs, status, itx.FeeSats, vsizePtr, blockTime); err != nil {
		return nil, fmt.Errorf("upsert transaction %s: %w", itx.TxID, err)
	}

	spentByVin := make(map[int]spentMatch, len(spentMatches))
	impactedWallets := make(map[uuid.UUID]struct{})
	for _, sm := range spentMatches {
		spentByVin[sm.vin] = sm
		impactedWallets[sm.walletID] = struct{}{}
	}

	for _, inp := range itx.Inputs {
		if inp.PrevTxID == "" {
			continue
		}
		var addrPtr *uuid.UUID
		valPtr := inp.ValueSats
		if sm, ok := spentByVin[inp.Vin]; ok {
			addrPtr = &sm.addrID
			v := sm.valSats
			valPtr = &v
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO transaction_inputs (network, spending_txid, vin, prev_txid, prev_vout, value_sats, address_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (network, spending_txid, vin) DO UPDATE SET
				value_sats = COALESCE(EXCLUDED.value_sats, transaction_inputs.value_sats),
				address_id = COALESCE(EXCLUDED.address_id, transaction_inputs.address_id)
		`, network, itx.TxID, inp.Vin, inp.PrevTxID, inp.PrevVout, valPtr, addrPtr); err != nil {
			return nil, fmt.Errorf("upsert tx input %s:%d: %w", itx.TxID, inp.Vin, err)
		}
	}

	for _, sm := range spentMatches {
		inp := itx.Inputs[sm.vin]
		if _, err := tx.Exec(ctx, `
			UPDATE utxos
			SET is_spent = true, spent_by_txid = $4, updated_at = now()
			WHERE network = $1 AND txid = $2 AND vout = $3
		`, network, inp.PrevTxID, inp.PrevVout, itx.TxID); err != nil {
			return nil, fmt.Errorf("mark spent utxo %s:%d: %w", inp.PrevTxID, inp.PrevVout, err)
		}
	}

	for _, out := range itx.Outputs {
		key := hex.EncodeToString(out.ScriptPubKey)
		match, isMine := matches[key]
		var addrIDPtr *uuid.UUID
		isChange := false
		if isMine {
			id := match.AddressID
			addrIDPtr = &id
			isChange = match.Chain == "internal"
			impactedWallets[match.WalletID] = struct{}{}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO transaction_outputs (network, txid, vout, value_sats, script_pubkey, address, address_id, is_mine, is_change)
			VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8, $9)
			ON CONFLICT (network, txid, vout) DO UPDATE SET
				address = COALESCE(NULLIF(EXCLUDED.address, ''), transaction_outputs.address),
				address_id = COALESCE(EXCLUDED.address_id, transaction_outputs.address_id),
				is_mine = EXCLUDED.is_mine,
				is_change = EXCLUDED.is_change
		`, network, itx.TxID, out.Vout, out.ValueSats, out.ScriptPubKey, out.Address, addrIDPtr, isMine, isChange); err != nil {
			return nil, fmt.Errorf("upsert tx output %s:%d: %w", itx.TxID, out.Vout, err)
		}

		if isMine {
			if _, err := tx.Exec(ctx, `UPDATE addresses SET is_used = true WHERE id = $1`, match.AddressID); err != nil {
				return nil, err
			}
			// Expand BIP84 lookahead window dynamically past matched derivation index.
			if err := ensureAddressRangeTx(ctx, tx, match.DescriptorID, match.WalletID, network, match.Chain, match.AccountXpub, match.DerivationIndex+1, match.DerivationIndex+match.GapLimit); err != nil {
				return nil, err
			}

			if out.ValueSats > 0 {
				if _, err := tx.Exec(ctx, `
					INSERT INTO utxos (id, network, wallet_id, address_id, txid, vout, value_sats, script_pubkey, block_height, is_confirmed)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
					ON CONFLICT (network, txid, vout) DO UPDATE SET
						block_height = COALESCE(EXCLUDED.block_height, utxos.block_height),
						is_confirmed = (utxos.is_confirmed OR EXCLUDED.is_confirmed),
						updated_at = now()
				`, uuid.New(), network, match.WalletID, match.AddressID, itx.TxID, out.Vout, out.ValueSats, out.ScriptPubKey, blockHeight, isConfirmed); err != nil {
					return nil, fmt.Errorf("upsert utxo %s:%d: %w", itx.TxID, out.Vout, err)
				}
			}
		}
	}

	var impacts []WalletImpact
	for wID := range impactedWallets {
		impacts = append(impacts, WalletImpact{
			WalletID: wID,
			TxID:     itx.TxID,
			Status:   status,
		})
	}
	return impacts, nil
}

// RollbackToAncestorAtomic reconciles a chain reorganization back to the highest shared canonical block.
func (r *Repository) RollbackToAncestorAtomic(ctx context.Context, network string, ancestorHeight int, ancestorHash string) ([]uuid.UUID, []string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		UPDATE blocks SET is_canonical = false
		WHERE network = $1 AND height > $2 AND is_canonical = true
	`, network, ancestorHeight); err != nil {
		return nil, nil, err
	}

	rows, err := tx.Query(ctx, `
		SELECT txid FROM transactions
		WHERE network = $1 AND block_height > $2
	`, network, ancestorHeight)
	if err != nil {
		return nil, nil, err
	}
	var rolledBackTxids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, nil, err
		}
		rolledBackTxids = append(rolledBackTxids, id)
	}
	rows.Close()

	var impactedWallets []uuid.UUID
	if len(rolledBackTxids) > 0 {
		wRows, err := tx.Query(ctx, `
			SELECT DISTINCT wallet_id FROM utxos
			WHERE network = $1 AND (txid = ANY($2) OR spent_by_txid = ANY($2))
		`, network, rolledBackTxids)
		if err != nil {
			return nil, nil, err
		}
		for wRows.Next() {
			var wid uuid.UUID
			if err := wRows.Scan(&wid); err != nil {
				wRows.Close()
				return nil, nil, err
			}
			impactedWallets = append(impactedWallets, wid)
		}
		wRows.Close()

		if _, err := tx.Exec(ctx, `
			UPDATE transactions
			SET status = 'reorged', block_hash = NULL, block_height = NULL, confirmations = 0, updated_at = now()
			WHERE network = $1 AND txid = ANY($2)
		`, network, rolledBackTxids); err != nil {
			return nil, nil, err
		}

		// Delete UTXOs created strictly in orphaned blocks.
		if _, err := tx.Exec(ctx, `
			DELETE FROM utxos
			WHERE network = $1 AND block_height > $2
		`, network, ancestorHeight); err != nil {
			return nil, nil, err
		}

		// Restore UTXOs spent by rolled-back transactions.
		if _, err := tx.Exec(ctx, `
			UPDATE utxos
			SET is_spent = false, spent_by_txid = NULL, updated_at = now()
			WHERE network = $1 AND spent_by_txid = ANY($2)
		`, network, rolledBackTxids); err != nil {
			return nil, nil, err
		}
	}

	var hashArg *string
	if ancestorHash != "" {
		hashArg = &ancestorHash
	}
	if _, err := tx.Exec(ctx, `
		UPDATE sync_checkpoints
		SET last_height = $2, last_block_hash = $3, updated_at = now()
		WHERE network = $1
	`, network, ancestorHeight, hashArg); err != nil {
		return nil, nil, err
	}

	_ = insertAuditTx(ctx, tx, nil, &network, "reorg.reconciled", map[string]any{
		"ancestor_height":   ancestorHeight,
		"rolled_back_txids": rolledBackTxids,
	})

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, err
	}
	return impactedWallets, rolledBackTxids, nil
}
