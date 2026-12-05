package transaction

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"btc-wallet/api/internal/address"
	"btc-wallet/api/internal/bitcoin"
	"btc-wallet/api/internal/repository"

	"github.com/btcsuite/btcd/txscript/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrInvalidTransaction = errors.New("invalid signed transaction")
	ErrMempoolRejected    = errors.New("transaction rejected by Bitcoin Core mempool")
)

type Service struct {
	repo *repository.Repository
	rpc  *bitcoin.RPCClient
}

func NewService(repo *repository.Repository, rpc *bitcoin.RPCClient) *Service {
	return &Service{repo: repo, rpc: rpc}
}

type FeeEstimate struct {
	Network      string `json:"network"`
	SlowSatVB    int    `json:"slow_sat_vb"`
	NormalSatVB  int    `json:"normal_sat_vb"`
	FastSatVB    int    `json:"fast_sat_vb"`
	MinRelaySatVB int   `json:"min_relay_sat_vb"`
}

func (s *Service) EstimateFees(ctx context.Context, network string) FeeEstimate {
	slow, errSlow := s.rpc.EstimateSmartFeeSatPerVB(ctx, 12)
	normal, errNorm := s.rpc.EstimateSmartFeeSatPerVB(ctx, 6)
	fast, errFast := s.rpc.EstimateSmartFeeSatPerVB(ctx, 2)

	if errSlow != nil || slow < 1 {
		slow = 1
	}
	if errNorm != nil || normal < slow {
		normal = max(2, slow)
	}
	if errFast != nil || fast < normal {
		fast = max(5, normal)
	}

	return FeeEstimate{
		Network:       network,
		SlowSatVB:     slow,
		NormalSatVB:   normal,
		FastSatVB:     fast,
		MinRelaySatVB: 1,
	}
}

type BroadcastResult struct {
	TxID    string `json:"txid"`
	Status  string `json:"status"`
	Network string `json:"network"`
}

// Broadcast validates a locally-signed SegWit transaction against active network rules and Bitcoin Core before broadcasting.
func (s *Service) Broadcast(ctx context.Context, walletID uuid.UUID, network, rawTxHex string) (BroadcastResult, error) {
	cleanedHex := strings.TrimSpace(rawTxHex)
	msgTx, err := bitcoin.DecodeWireTxHex(cleanedHex)
	if err != nil {
		return BroadcastResult{}, fmt.Errorf("%w: %v", ErrInvalidTransaction, err)
	}
	if len(msgTx.TxIn) == 0 || len(msgTx.TxOut) == 0 {
		return BroadcastResult{}, fmt.Errorf("%w: transaction must have inputs and outputs", ErrInvalidTransaction)
	}

	hasWitness := false
	for _, in := range msgTx.TxIn {
		if len(in.Witness) > 0 {
			hasWitness = true
			break
		}
	}
	if !hasWitness {
		return BroadcastResult{}, fmt.Errorf("%w: unsigned or non-SegWit witness transaction rejected", ErrInvalidTransaction)
	}

	params, _, err := address.NetworkParams(network)
	if err != nil {
		return BroadcastResult{}, err
	}

	txid := msgTx.TxHash().String()

	// Idempotency check: if already accepted and tracked on this network, return existing status cleanly.
	var existingStatus string
	err = s.repo.Pool().QueryRow(ctx, `
		SELECT status FROM transactions WHERE network = $1 AND txid = $2
	`, network, txid).Scan(&existingStatus)
	if err == nil && (existingStatus == "pending" || existingStatus == "confirming" || existingStatus == "confirmed") {
		return BroadcastResult{TxID: txid, Status: existingStatus, Network: network}, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return BroadcastResult{}, err
	}

	accept, err := s.rpc.TestMempoolAccept(ctx, cleanedHex)
	if err != nil {
		return BroadcastResult{}, fmt.Errorf("testmempoolaccept failed: %w", err)
	}
	if !accept.Allowed {
		return BroadcastResult{}, fmt.Errorf("%w: %s", ErrMempoolRejected, accept.RejectReason)
	}

	broadcastTxid, err := s.rpc.SendRawTransaction(ctx, cleanedHex)
	if err != nil {
		return BroadcastResult{}, fmt.Errorf("sendrawtransaction failed: %w", err)
	}

	itx := repository.IndexedTx{
		TxID:    broadcastTxid,
		RawHex:  cleanedHex,
		VSize:   len(cleanedHex) / 2,
		Inputs:  make([]repository.IndexedInput, 0, len(msgTx.TxIn)),
		Outputs: make([]repository.IndexedOutput, 0, len(msgTx.TxOut)),
	}
	for idx, in := range msgTx.TxIn {
		itx.Inputs = append(itx.Inputs, repository.IndexedInput{
			Vin:      idx,
			PrevTxID: in.PreviousOutPoint.Hash.String(),
			PrevVout: int(in.PreviousOutPoint.Index),
		})
	}
	for idx, out := range msgTx.TxOut {
		addrStr := ""
		_, addrs, _, extractErr := txscript.ExtractPkScriptAddrs(out.PkScript, params)
		if extractErr == nil && len(addrs) > 0 {
			addrStr = addrs[0].EncodeAddress()
		}
		itx.Outputs = append(itx.Outputs, repository.IndexedOutput{
			Vout:         idx,
			ValueSats:    out.Value,
			ScriptPubKey: out.PkScript,
			Address:      addrStr,
		})
	}

	impacts, err := s.repo.IndexMempoolTxAtomic(ctx, network, itx)
	if err != nil {
		return BroadcastResult{}, err
	}

	_ = s.repo.RecordAuditEvent(ctx, &walletID, &network, "tx.broadcast", map[string]any{
		"txid":       broadcastTxid,
		"raw_hex_kb": len(hex.EncodeToString([]byte(cleanedHex))) / 2048,
	})

	for _, imp := range impacts {
		_ = s.repo.NotifyWalletEvent(ctx, map[string]any{
			"event":     "wallet.transaction.detected",
			"network":   network,
			"wallet_id": imp.WalletID.String(),
			"timestamp": time.Now().UTC().Format(time.RFC3339),
			"data": map[string]any{
				"txid":          broadcastTxid,
				"status":        "pending",
				"confirmations": 0,
			},
		})
		if bal, balErr := s.repo.GetBalance(ctx, imp.WalletID, network); balErr == nil {
			_ = s.repo.NotifyWalletEvent(ctx, map[string]any{
				"event":     "wallet.balance.updated",
				"network":   network,
				"wallet_id": imp.WalletID.String(),
				"timestamp": time.Now().UTC().Format(time.RFC3339),
				"data": map[string]any{
					"total_sats":     bal.TotalSats,
					"available_sats": bal.AvailableSats,
					"pending_sats":   bal.PendingSats,
					"locked_sats":    bal.LockedSats,
				},
			})
		}
	}

	return BroadcastResult{
		TxID:    broadcastTxid,
		Status:  "pending",
		Network: network,
	}, nil
}
