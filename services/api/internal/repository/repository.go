package repository

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"btc-wallet/api/internal/address"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Pool() *pgxpool.Pool {
	return r.pool
}

func (r *Repository) Ping(ctx context.Context) error {
	return r.pool.Ping(ctx)
}

// ApplyMigrations applies ordered *.up.sql files idempotently using a PostgreSQL advisory lock.
func (r *Repository) ApplyMigrations(ctx context.Context, dir string) error {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire migration connection: %w", err)
	}
	defer conn.Release()

	const migrationLockID int64 = 84001001
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return fmt.Errorf("acquire migration advisory lock: %w", err)
	}
	defer func() { _, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrationLockID) }()

	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read migrations dir %q: %w", dir, err)
	}

	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".up.sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)

	for _, fname := range files {
		var exists bool
		err := conn.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`, fname).Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			continue
		}

		sqlBytes, err := os.ReadFile(filepath.Join(dir, fname))
		if err != nil {
			return fmt.Errorf("read migration %s: %w", fname, err)
		}

		tx, err := conn.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("execute migration %s: %w", fname, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, fname); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

type WalletRecord struct {
	ID          uuid.UUID `json:"id"`
	Label       string    `json:"label"`
	Fingerprint string    `json:"fingerprint"`
	CreatedAt   time.Time `json:"created_at"`
}

type RegisterWalletParams struct {
	WalletID           uuid.UUID
	Label              string
	Fingerprint        string
	Network            string
	AccountXpub        string
	ExternalDescriptor string
	InternalDescriptor string
	GapLimit           int
}

func (r *Repository) RegisterWallet(ctx context.Context, p RegisterWalletParams) (WalletRecord, string, error) {
	if p.GapLimit < 20 {
		p.GapLimit = 20
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return WalletRecord{}, "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// If the exact same watch-only account xpub is restored/registered again on this network, reuse its canonical wallet_id.
	var existingWalletID uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT wallet_id FROM wallet_descriptors
		WHERE network = $1 AND account_xpub = $2
		LIMIT 1
	`, p.Network, p.AccountXpub).Scan(&existingWalletID); err == nil {
		p.WalletID = existingWalletID
	}

	var w WalletRecord
	err = tx.QueryRow(ctx, `
		INSERT INTO wallets (id, label, fingerprint)
		VALUES ($1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET label = EXCLUDED.label, updated_at = now()
		RETURNING id, label, fingerprint, created_at
	`, p.WalletID, strings.TrimSpace(p.Label), strings.ToLower(p.Fingerprint)).Scan(&w.ID, &w.Label, &w.Fingerprint, &w.CreatedAt)
	if err != nil {
		return WalletRecord{}, "", fmt.Errorf("upsert wallet: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO wallet_settings (wallet_id, active_network)
		VALUES ($1, $2)
		ON CONFLICT (wallet_id) DO NOTHING
	`, p.WalletID, p.Network); err != nil {
		return WalletRecord{}, "", err
	}

	extDescID, err := upsertDescriptorAndAddresses(ctx, tx, p.WalletID, p.Network, "external", p.AccountXpub, p.ExternalDescriptor, p.GapLimit)
	if err != nil {
		return WalletRecord{}, "", err
	}
	if _, err := upsertDescriptorAndAddresses(ctx, tx, p.WalletID, p.Network, "internal", p.AccountXpub, p.InternalDescriptor, p.GapLimit); err != nil {
		return WalletRecord{}, "", err
	}

	var firstAddress string
	err = tx.QueryRow(ctx, `
		SELECT address FROM addresses
		WHERE descriptor_id = $1 AND network = $2 AND derivation_index = 0
	`, extDescID, p.Network).Scan(&firstAddress)
	if err != nil {
		return WalletRecord{}, "", err
	}

	if err := insertAuditTx(ctx, tx, &p.WalletID, &p.Network, "wallet.registered", map[string]any{
		"fingerprint": w.Fingerprint,
	}); err != nil {
		return WalletRecord{}, "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return WalletRecord{}, "", err
	}
	return w, firstAddress, nil
}

func upsertDescriptorAndAddresses(
	ctx context.Context,
	tx pgx.Tx,
	walletID uuid.UUID,
	network, chain, accountXpub, descriptor string,
	gapLimit int,
) (uuid.UUID, error) {
	var descID uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO wallet_descriptors (id, wallet_id, network, chain, account_xpub, descriptor, gap_limit)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (wallet_id, network, chain) DO UPDATE SET
			account_xpub = EXCLUDED.account_xpub,
			descriptor = EXCLUDED.descriptor,
			gap_limit = GREATEST(wallet_descriptors.gap_limit, EXCLUDED.gap_limit)
		RETURNING id
	`, uuid.New(), walletID, network, chain, accountXpub, descriptor, gapLimit).Scan(&descID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("upsert descriptor %s: %w", chain, err)
	}

	if err := ensureAddressRangeTx(ctx, tx, descID, walletID, network, chain, accountXpub, 0, gapLimit-1); err != nil {
		return uuid.Nil, err
	}
	return descID, nil
}

func ensureAddressRangeTx(
	ctx context.Context,
	tx pgx.Tx,
	descriptorID, walletID uuid.UUID,
	network, chain, accountXpub string,
	startIdx, endIdx int,
) error {
	for i := startIdx; i <= endIdx; i++ {
		derived, err := address.DeriveBIP84Address(accountXpub, network, chain, uint32(i))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO addresses (id, wallet_id, descriptor_id, network, chain, derivation_index, address, script_pubkey)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (network, descriptor_id, derivation_index) DO NOTHING
		`, uuid.New(), walletID, descriptorID, network, chain, i, derived.Address, derived.ScriptPubKey); err != nil {
			return fmt.Errorf("insert derived address %s/%d: %w", chain, i, err)
		}
	}
	return nil
}

func (r *Repository) ListWallets(ctx context.Context) ([]WalletRecord, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, label, fingerprint, created_at FROM wallets ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []WalletRecord
	for rows.Next() {
		var w WalletRecord
		if err := rows.Scan(&w.ID, &w.Label, &w.Fingerprint, &w.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *Repository) WalletExists(ctx context.Context, walletID uuid.UUID) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM wallets WHERE id = $1)`, walletID).Scan(&ok)
	return ok, err
}

func (r *Repository) RenameWallet(ctx context.Context, walletID uuid.UUID, label string) error {
	ct, err := r.pool.Exec(ctx, `UPDATE wallets SET label = $2, updated_at = now() WHERE id = $1`, walletID, strings.TrimSpace(label))
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteWallet(ctx context.Context, walletID uuid.UUID) error {
	ct, err := r.pool.Exec(ctx, `DELETE FROM wallets WHERE id = $1`, walletID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

type BalanceSummary struct {
	WalletID      uuid.UUID `json:"wallet_id"`
	Network       string    `json:"network"`
	TotalSats     int64     `json:"total_sats"`
	AvailableSats int64     `json:"available_sats"`
	PendingSats   int64     `json:"pending_sats"`
	LockedSats    int64     `json:"locked_sats"`
	UtxoCount     int       `json:"utxo_count"`
}

func (r *Repository) GetBalance(ctx context.Context, walletID uuid.UUID, network string) (BalanceSummary, error) {
	var b BalanceSummary
	b.WalletID = walletID
	b.Network = network
	err := r.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(value_sats) FILTER (WHERE is_spent = false AND is_confirmed = true AND is_locked = false), 0) AS available_sats,
			COALESCE(SUM(value_sats) FILTER (WHERE is_spent = false AND is_confirmed = false), 0) AS pending_sats,
			COALESCE(SUM(value_sats) FILTER (WHERE is_spent = false AND is_confirmed = true AND is_locked = true), 0) AS locked_sats,
			COUNT(*) FILTER (WHERE is_spent = false) AS utxo_count
		FROM utxos
		WHERE wallet_id = $1 AND network = $2
	`, walletID, network).Scan(&b.AvailableSats, &b.PendingSats, &b.LockedSats, &b.UtxoCount)
	if err != nil {
		return BalanceSummary{}, err
	}
	b.TotalSats = b.AvailableSats + b.PendingSats + b.LockedSats
	return b, nil
}

type AddressView struct {
	ID              uuid.UUID `json:"id"`
	Network         string    `json:"network"`
	Chain           string    `json:"chain"`
	DerivationIndex int       `json:"derivation_index"`
	Address         string    `json:"address"`
	Path            string    `json:"path"`
	ScriptPubKeyHex string    `json:"script_pubkey_hex"`
	IsUsed          bool      `json:"is_used"`
	TxCount         int       `json:"tx_count"`
	BalanceSats     int64     `json:"balance_sats"`
}

func (r *Repository) ListAddresses(ctx context.Context, walletID uuid.UUID, network, chain string) ([]AddressView, error) {
	coin := 1
	if network == "mainnet" {
		coin = 0
	}
	chainNum := 0
	if chain == "internal" {
		chainNum = 1
	}

	rows, err := r.pool.Query(ctx, `
		SELECT
			a.id,
			a.network,
			a.chain,
			a.derivation_index,
			a.address,
			encode(a.script_pubkey, 'hex'),
			a.is_used,
			(SELECT COUNT(DISTINCT txid) FROM transaction_outputs o WHERE o.network = a.network AND o.address_id = a.id) AS tx_count,
			COALESCE((SELECT SUM(u.value_sats) FROM utxos u WHERE u.address_id = a.id AND u.network = a.network AND u.is_spent = false), 0) AS balance_sats
		FROM addresses a
		WHERE a.wallet_id = $1 AND a.network = $2 AND a.chain = $3
		ORDER BY a.derivation_index ASC
	`, walletID, network, chain)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AddressView
	for rows.Next() {
		var v AddressView
		if err := rows.Scan(&v.ID, &v.Network, &v.Chain, &v.DerivationIndex, &v.Address, &v.ScriptPubKeyHex, &v.IsUsed, &v.TxCount, &v.BalanceSats); err != nil {
			return nil, err
		}
		v.Path = fmt.Sprintf("m/84'/%d'/0'/%d/%d", coin, chainNum, v.DerivationIndex)
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *Repository) GetActiveReceiveAddress(ctx context.Context, walletID uuid.UUID, network string) (*AddressView, error) {
	coin := 1
	if network == "mainnet" {
		coin = 0
	}
	var v AddressView
	err := r.pool.QueryRow(ctx, `
		SELECT a.id, a.network, a.chain, a.derivation_index, a.address, encode(a.script_pubkey, 'hex'), a.is_used
		FROM addresses a
		JOIN wallet_descriptors d ON d.id = a.descriptor_id
		WHERE a.wallet_id = $1 AND a.network = $2 AND a.chain = 'external'
		  AND a.derivation_index >= d.next_index
		  AND a.is_used = false
		ORDER BY a.derivation_index ASC
		LIMIT 1
	`, walletID, network).Scan(&v.ID, &v.Network, &v.Chain, &v.DerivationIndex, &v.Address, &v.ScriptPubKeyHex, &v.IsUsed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v.Path = fmt.Sprintf("m/84'/%d'/0'/0/%d", coin, v.DerivationIndex)
	return &v, nil
}

func (r *Repository) DeriveNextAddress(ctx context.Context, walletID uuid.UUID, network, chain string) (AddressView, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return AddressView{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var descID uuid.UUID
	var accountXpub string
	var gapLimit, nextIdx int
	err = tx.QueryRow(ctx, `
		SELECT id, account_xpub, gap_limit, next_index
		FROM wallet_descriptors
		WHERE wallet_id = $1 AND network = $2 AND chain = $3
		FOR UPDATE
	`, walletID, network, chain).Scan(&descID, &accountXpub, &gapLimit, &nextIdx)
	if err != nil {
		return AddressView{}, err
	}

	nextIdx++
	if _, err := tx.Exec(ctx, `UPDATE wallet_descriptors SET next_index = $2 WHERE id = $1`, descID, nextIdx); err != nil {
		return AddressView{}, err
	}

	if err := ensureAddressRangeTx(ctx, tx, descID, walletID, network, chain, accountXpub, nextIdx, nextIdx+gapLimit); err != nil {
		return AddressView{}, err
	}

	var v AddressView
	err = tx.QueryRow(ctx, `
		SELECT id, network, chain, derivation_index, address, encode(script_pubkey, 'hex'), is_used
		FROM addresses
		WHERE descriptor_id = $1 AND network = $2 AND derivation_index = $3
	`, descID, network, nextIdx).Scan(&v.ID, &v.Network, &v.Chain, &v.DerivationIndex, &v.Address, &v.ScriptPubKeyHex, &v.IsUsed)
	if err != nil {
		return AddressView{}, err
	}

	coin := 1
	if network == "mainnet" {
		coin = 0
	}
	chainNum := 0
	if chain == "internal" {
		chainNum = 1
	}
	v.Path = fmt.Sprintf("m/84'/%d'/0'/%d/%d", coin, chainNum, v.DerivationIndex)

	if err := tx.Commit(ctx); err != nil {
		return AddressView{}, err
	}
	return v, nil
}

type UTXOView struct {
	TxID            string `json:"txid"`
	Vout            int    `json:"vout"`
	ValueSats       int64  `json:"value_sats"`
	Address         string `json:"address"`
	Chain           string `json:"chain"`
	DerivationIndex int    `json:"derivation_index"`
	ScriptPubKeyHex string `json:"script_pubkey_hex"`
	BlockHeight     *int   `json:"block_height"`
	Confirmations   int    `json:"confirmations"`
	IsConfirmed     bool   `json:"is_confirmed"`
	IsSpent         bool   `json:"is_spent"`
	IsLocked        bool   `json:"is_locked"`
}

func (r *Repository) ListUTXOs(ctx context.Context, walletID uuid.UUID, network string, includeSpent bool) ([]UTXOView, error) {
	query := `
		SELECT
			u.txid, u.vout, u.value_sats, a.address, a.chain, a.derivation_index,
			encode(u.script_pubkey, 'hex'), u.block_height,
			COALESCE(t.confirmations, 0), u.is_confirmed, u.is_spent, u.is_locked
		FROM utxos u
		JOIN addresses a ON a.id = u.address_id
		LEFT JOIN transactions t ON t.network = u.network AND t.txid = u.txid
		WHERE u.wallet_id = $1 AND u.network = $2
	`
	if !includeSpent {
		query += ` AND u.is_spent = false`
	}
	query += ` ORDER BY u.created_at DESC`

	rows, err := r.pool.Query(ctx, query, walletID, network)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]UTXOView, 0)
	for rows.Next() {
		var u UTXOView
		if err := rows.Scan(
			&u.TxID, &u.Vout, &u.ValueSats, &u.Address, &u.Chain, &u.DerivationIndex,
			&u.ScriptPubKeyHex, &u.BlockHeight, &u.Confirmations, &u.IsConfirmed, &u.IsSpent, &u.IsLocked,
		); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *Repository) SetUTXOLock(ctx context.Context, walletID uuid.UUID, network, txid string, vout int, locked bool) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ct, err := tx.Exec(ctx, `
		UPDATE utxos SET is_locked = $5, updated_at = now()
		WHERE wallet_id = $1 AND network = $2 AND txid = $3 AND vout = $4 AND is_spent = false
	`, walletID, network, txid, vout, locked)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}

	_ = insertAuditTx(ctx, tx, &walletID, &network, "utxo.locked", map[string]any{
		"txid":      txid,
		"vout":      vout,
		"is_locked": locked,
	})
	return tx.Commit(ctx)
}

type TxSummaryView struct {
	TxID          string    `json:"txid"`
	Network       string    `json:"network"`
	Direction     string    `json:"direction"`
	NetSats       int64     `json:"net_sats"`
	FeeSats       *int64    `json:"fee_sats"`
	Status        string    `json:"status"`
	Confirmations int       `json:"confirmations"`
	BlockHeight   *int      `json:"block_height"`
	Timestamp     time.Time `json:"timestamp"`
}

func (r *Repository) ListWalletTransactions(ctx context.Context, walletID uuid.UUID, network, status string, limit, offset int) ([]TxSummaryView, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	statusFilter := ""
	args := []any{walletID, network, limit, offset}
	if status != "" && status != "all" {
		statusFilter = "AND t.status = $5"
		args = append(args, status)
	}

	query := fmt.Sprintf(`
		WITH wallet_txids AS (
			SELECT DISTINCT o.txid
			FROM transaction_outputs o
			JOIN addresses a ON a.id = o.address_id
			WHERE o.network = $2 AND a.wallet_id = $1
			UNION
			SELECT DISTINCT i.spending_txid AS txid
			FROM transaction_inputs i
			JOIN addresses a ON a.id = i.address_id
			WHERE i.network = $2 AND a.wallet_id = $1
		),
		io_totals AS (
			SELECT
				wt.txid,
				COALESCE((SELECT SUM(o.value_sats) FROM transaction_outputs o JOIN addresses a ON a.id = o.address_id WHERE o.network = $2 AND o.txid = wt.txid AND a.wallet_id = $1), 0) AS mine_out,
				COALESCE((SELECT SUM(i.value_sats) FROM transaction_inputs i JOIN addresses a ON a.id = i.address_id WHERE i.network = $2 AND i.spending_txid = wt.txid AND a.wallet_id = $1), 0) AS mine_in,
				EXISTS(SELECT 1 FROM transaction_inputs i JOIN addresses a ON a.id = i.address_id WHERE i.network = $2 AND i.spending_txid = wt.txid AND a.wallet_id = $1) AS has_mine_in,
				EXISTS(SELECT 1 FROM transaction_outputs o LEFT JOIN addresses a ON a.id = o.address_id WHERE o.network = $2 AND o.txid = wt.txid AND (o.address_id IS NULL OR a.wallet_id <> $1)) AS has_ext_out
			FROM wallet_txids wt
		)
		SELECT
			t.txid,
			t.network,
			CASE
				WHEN io.has_mine_in AND io.has_ext_out THEN 'sent'
				WHEN io.has_mine_in AND NOT io.has_ext_out THEN 'self'
				ELSE 'received'
			END AS direction,
			(io.mine_out - io.mine_in) AS net_sats,
			t.fee_sats,
			t.status,
			t.confirmations,
			t.block_height,
			COALESCE(t.block_time, t.first_seen_at) AS ts
		FROM transactions t
		JOIN io_totals io ON io.txid = t.txid
		WHERE t.network = $2 %s
		ORDER BY COALESCE(t.block_height, 2147483647) DESC, COALESCE(t.block_time, t.first_seen_at) DESC
		LIMIT $3 OFFSET $4
	`, statusFilter)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]TxSummaryView, 0)
	for rows.Next() {
		var v TxSummaryView
		if err := rows.Scan(&v.TxID, &v.Network, &v.Direction, &v.NetSats, &v.FeeSats, &v.Status, &v.Confirmations, &v.BlockHeight, &v.Timestamp); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type TxInputDetail struct {
	Vin      int     `json:"vin"`
	PrevTxID string  `json:"prev_txid"`
	PrevVout int     `json:"prev_vout"`
	ValueSats *int64 `json:"value_sats"`
	Address  *string `json:"address"`
}

type TxOutputDetail struct {
	Vout      int     `json:"vout"`
	ValueSats int64   `json:"value_sats"`
	Address   *string `json:"address"`
	IsMine    bool    `json:"is_mine"`
	IsChange  bool    `json:"is_change"`
}

type TxDetailView struct {
	TxID          string           `json:"txid"`
	Network       string           `json:"network"`
	Direction     string           `json:"direction"`
	NetSats       int64            `json:"net_sats"`
	FeeSats       *int64           `json:"fee_sats"`
	VSize         *int             `json:"vsize"`
	Status        string           `json:"status"`
	Confirmations int              `json:"confirmations"`
	BlockHash     *string          `json:"block_hash"`
	BlockHeight   *int             `json:"block_height"`
	FirstSeenAt   time.Time        `json:"first_seen_at"`
	BlockTime     *time.Time       `json:"block_time"`
	ExplorerURL   *string          `json:"explorer_url"`
	Inputs        []TxInputDetail  `json:"inputs"`
	Outputs       []TxOutputDetail `json:"outputs"`
}

func (r *Repository) GetTransactionDetail(ctx context.Context, walletID uuid.UUID, network, txid string) (TxDetailView, error) {
	var d TxDetailView
	var hasMineIn, hasExtOut bool
	var mineOut, mineIn int64

	err := r.pool.QueryRow(ctx, `
		SELECT
			t.txid, t.network, t.fee_sats, t.vsize, t.status, t.confirmations,
			t.block_hash, t.block_height, t.first_seen_at, t.block_time,
			COALESCE((SELECT SUM(o.value_sats) FROM transaction_outputs o JOIN addresses a ON a.id = o.address_id WHERE o.network = $2 AND o.txid = $3 AND a.wallet_id = $1), 0),
			COALESCE((SELECT SUM(i.value_sats) FROM transaction_inputs i JOIN addresses a ON a.id = i.address_id WHERE i.network = $2 AND i.spending_txid = $3 AND a.wallet_id = $1), 0),
			EXISTS(SELECT 1 FROM transaction_inputs i JOIN addresses a ON a.id = i.address_id WHERE i.network = $2 AND i.spending_txid = $3 AND a.wallet_id = $1),
			EXISTS(SELECT 1 FROM transaction_outputs o LEFT JOIN addresses a ON a.id = o.address_id WHERE o.network = $2 AND o.txid = $3 AND (o.address_id IS NULL OR a.wallet_id <> $1))
		FROM transactions t
		WHERE t.network = $2 AND t.txid = $3
	`, walletID, network, txid).Scan(
		&d.TxID, &d.Network, &d.FeeSats, &d.VSize, &d.Status, &d.Confirmations,
		&d.BlockHash, &d.BlockHeight, &d.FirstSeenAt, &d.BlockTime,
		&mineOut, &mineIn, &hasMineIn, &hasExtOut,
	)
	if err != nil {
		return TxDetailView{}, err
	}

	if hasMineIn && hasExtOut {
		d.Direction = "sent"
	} else if hasMineIn {
		d.Direction = "self"
	} else {
		d.Direction = "received"
	}
	d.NetSats = mineOut - mineIn

	if network == "mainnet" {
		u := "https://mempool.space/tx/" + d.TxID
		d.ExplorerURL = &u
	} else if network == "signet" {
		u := "https://mempool.space/signet/tx/" + d.TxID
		d.ExplorerURL = &u
	}

	inRows, err := r.pool.Query(ctx, `
		SELECT i.vin, i.prev_txid, i.prev_vout, i.value_sats, a.address
		FROM transaction_inputs i
		LEFT JOIN addresses a ON a.id = i.address_id
		WHERE i.network = $1 AND i.spending_txid = $2
		ORDER BY i.vin ASC
	`, network, txid)
	if err != nil {
		return TxDetailView{}, err
	}
	defer inRows.Close()
	d.Inputs = make([]TxInputDetail, 0)
	for inRows.Next() {
		var row TxInputDetail
		if err := inRows.Scan(&row.Vin, &row.PrevTxID, &row.PrevVout, &row.ValueSats, &row.Address); err != nil {
			return TxDetailView{}, err
		}
		d.Inputs = append(d.Inputs, row)
	}

	outRows, err := r.pool.Query(ctx, `
		SELECT o.vout, o.value_sats, o.address,
			COALESCE(a.wallet_id = $1, false) AS is_mine,
			COALESCE(a.wallet_id = $1 AND a.chain = 'internal', false) AS is_change
		FROM transaction_outputs o
		LEFT JOIN addresses a ON a.id = o.address_id
		WHERE o.network = $2 AND o.txid = $3
		ORDER BY o.vout ASC
	`, walletID, network, txid)
	if err != nil {
		return TxDetailView{}, err
	}
	defer outRows.Close()
	d.Outputs = make([]TxOutputDetail, 0)
	for outRows.Next() {
		var row TxOutputDetail
		if err := outRows.Scan(&row.Vout, &row.ValueSats, &row.Address, &row.IsMine, &row.IsChange); err != nil {
			return TxDetailView{}, err
		}
		d.Outputs = append(d.Outputs, row)
	}

	return d, nil
}

type WalletSettingsView struct {
	WalletID            uuid.UUID `json:"wallet_id"`
	ActiveNetwork       string    `json:"active_network"`
	DisplayUnit         string    `json:"display_unit"`
	AutoLockSeconds     int       `json:"auto_lock_seconds"`
	MainnetAcknowledged bool      `json:"mainnet_acknowledged"`
}

func (r *Repository) GetSettings(ctx context.Context, walletID uuid.UUID) (*WalletSettingsView, error) {
	var s WalletSettingsView
	err := r.pool.QueryRow(ctx, `
		SELECT wallet_id, active_network, display_unit, auto_lock_seconds, mainnet_acknowledged
		FROM wallet_settings WHERE wallet_id = $1
	`, walletID).Scan(&s.WalletID, &s.ActiveNetwork, &s.DisplayUnit, &s.AutoLockSeconds, &s.MainnetAcknowledged)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *Repository) UpdateSettings(ctx context.Context, walletID uuid.UUID, activeNet, displayUnit *string, autoLockSec *int, mainnetAck *bool) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE wallet_settings SET
			active_network = COALESCE($2, active_network),
			display_unit = COALESCE($3, display_unit),
			auto_lock_seconds = COALESCE($4, auto_lock_seconds),
			mainnet_acknowledged = COALESCE($5, mainnet_acknowledged),
			updated_at = now()
		WHERE wallet_id = $1
	`, walletID, activeNet, displayUnit, autoLockSec, mainnetAck)
	return err
}

type AuditEventView struct {
	ID        int64          `json:"id"`
	WalletID  *uuid.UUID     `json:"wallet_id"`
	Network   *string        `json:"network"`
	EventType string         `json:"event_type"`
	Metadata  map[string]any `json:"metadata"`
	CreatedAt time.Time      `json:"created_at"`
}

func (r *Repository) ListAuditEvents(ctx context.Context, walletID uuid.UUID, network string, limit int) ([]AuditEventView, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, wallet_id, network, event_type, metadata, created_at
		FROM audit_events
		WHERE wallet_id = $1 AND ($2 = '' OR network = $2)
		ORDER BY created_at DESC
		LIMIT $3
	`, walletID, network, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]AuditEventView, 0)
	for rows.Next() {
		var e AuditEventView
		var metaBytes []byte
		if err := rows.Scan(&e.ID, &e.WalletID, &e.Network, &e.EventType, &metaBytes, &e.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(metaBytes, &e.Metadata)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *Repository) RecordAuditEvent(ctx context.Context, walletID *uuid.UUID, network *string, eventType string, meta map[string]any) error {
	b, _ := json.Marshal(meta)
	_, err := r.pool.Exec(ctx, `
		INSERT INTO audit_events (wallet_id, network, event_type, metadata)
		VALUES ($1, $2, $3, $4::jsonb)
	`, walletID, network, eventType, string(b))
	return err
}

func insertAuditTx(ctx context.Context, tx pgx.Tx, walletID *uuid.UUID, network *string, eventType string, meta map[string]any) error {
	b, _ := json.Marshal(meta)
	_, err := tx.Exec(ctx, `
		INSERT INTO audit_events (wallet_id, network, event_type, metadata)
		VALUES ($1, $2, $3, $4::jsonb)
	`, walletID, network, eventType, string(b))
	return err
}

func (r *Repository) NotifyWalletEvent(ctx context.Context, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `SELECT pg_notify('wallet_events', $1)`, string(b))
	return err
}

func HexScriptKey(script []byte) string {
	return hex.EncodeToString(script)
}
