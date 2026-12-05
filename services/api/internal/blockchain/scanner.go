package blockchain

import (
	"context"
	"encoding/hex"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"btc-wallet/api/internal/address"
	"btc-wallet/api/internal/bitcoin"
	"btc-wallet/api/internal/repository"

	"github.com/btcsuite/btcd/txscript/v2"
	"github.com/go-zeromq/zmq4"
)

type Scanner struct {
	network          string
	rpc              *bitcoin.RPCClient
	repo             *repository.Repository
	zmqRawTxAddr     string
	zmqHashBlockAddr string
	pollInterval     time.Duration
	syncMu           sync.Mutex
	inIBD            atomic.Bool
}

func NewScanner(
	network string,
	rpc *bitcoin.RPCClient,
	repo *repository.Repository,
	zmqRawTxAddr string,
	zmqHashBlockAddr string,
	pollInterval time.Duration,
) *Scanner {
	if pollInterval <= 0 {
		pollInterval = 5 * time.Second
	}
	s := &Scanner{
		network:          network,
		rpc:              rpc,
		repo:             repo,
		zmqRawTxAddr:     zmqRawTxAddr,
		zmqHashBlockAddr: zmqHashBlockAddr,
		pollInterval:     pollInterval,
	}
	if network != "regtest" {
		s.inIBD.Store(true)
	}
	return s
}

// Run starts initial checkpoint recovery, periodic sequential polling, and dual ZMQ listeners.
func (s *Scanner) Run(ctx context.Context) {
	if err := s.SyncToTip(ctx); err != nil {
		log.Printf("[scanner:%s] initial sync error: %v", s.network, err)
	}

	blockTrigger := make(chan struct{}, 16)

	go s.runZmqRawTxLoop(ctx)
	go s.runZmqHashBlockLoop(ctx, blockTrigger)

	ticker := time.NewTicker(s.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-blockTrigger:
			if s.inIBD.Load() {
				continue
			}
			if err := s.SyncToTip(ctx); err != nil {
				log.Printf("[scanner:%s] zmq-triggered sync error: %v", s.network, err)
			}
		case <-ticker.C:
			if err := s.SyncToTip(ctx); err != nil {
				log.Printf("[scanner:%s] periodic sync error: %v", s.network, err)
			}
		}
	}
}

// SyncToTip reconciles any chain reorganizations and sequentially indexes every block from checkpoint to tip.
func (s *Scanner) SyncToTip(ctx context.Context) error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	// Cross-process advisory lock ensures multiple listener/test processes never race on checkpoints.
	lockConn, lockErr := s.repo.Pool().Acquire(ctx)
	if lockErr == nil {
		const syncLockID int64 = 84002001
		if _, err := lockConn.Exec(ctx, `SELECT pg_advisory_lock($1)`, syncLockID); err == nil {
			defer func() {
				_, _ = lockConn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, syncLockID)
				lockConn.Release()
			}()
		} else {
			lockConn.Release()
		}
	}

	info, err := s.rpc.GetBlockchainInfo(ctx)
	if err != nil {
		return fmt.Errorf("getblockchaininfo: %w", err)
	}

	cp, err := s.repo.GetCheckpoint(ctx, s.network)
	if err != nil {
		return fmt.Errorf("getcheckpoint: %w", err)
	}

	isIBD := s.network != "regtest" && (info.InitialBlockDownload || (cp.LastHeight < 0 && info.Headers > 0 && info.Blocks < info.Headers))
	s.inIBD.Store(isIBD)

	startHeight := cp.LastHeight + 1
	if cp.LastHeight < 0 {
		if isIBD {
			log.Printf("[scanner:%s] waiting for initial node block download (%d/%d blocks, %.1f%%)",
				s.network, info.Blocks, info.Headers, info.VerificationProgress*100)
			return nil
		}
		if s.network == "regtest" {
			startHeight = 0
		} else if info.Blocks > 144 {
			// On public chains (Signet/Mainnet), anchor fresh initial start ~24h before tip instead of genesis.
			startHeight = info.Blocks - 144
		} else {
			startHeight = 0
		}
	}

	// Reorg detection: verify stored canonical checkpoint hash still matches Bitcoin Core's active chain.
	if cp.LastHeight >= 0 && cp.LastBlockHash != "" {
		nodeHash, err := s.rpc.GetBlockHash(ctx, cp.LastHeight)
		if err != nil || nodeHash != cp.LastBlockHash {
			ancestorHeight, ancestorHash, err := s.findCommonAncestor(ctx, cp.LastHeight-1)
			if err != nil {
				return fmt.Errorf("find common ancestor during reorg: %w", err)
			}
			impactedWallets, rolledBackTxids, err := s.repo.RollbackToAncestorAtomic(ctx, s.network, ancestorHeight, ancestorHash)
			if err != nil {
				return fmt.Errorf("rollback to ancestor %d: %w", ancestorHeight, err)
			}
			log.Printf("[scanner:%s] REORG reconciled back to height=%d rolled_back=%d", s.network, ancestorHeight, len(rolledBackTxids))
			for _, wid := range impactedWallets {
				s.emitReorgAndBalance(ctx, wid.String(), rolledBackTxids, ancestorHeight, info.Blocks)
			}
			startHeight = ancestorHeight + 1
		}
	}

	if startHeight > info.Blocks {
		return nil
	}

	for height := startHeight; height <= info.Blocks; height++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		blockHash, err := s.rpc.GetBlockHash(ctx, height)
		if err != nil {
			return fmt.Errorf("getblockhash(%d): %w", height, err)
		}
		blkVerbose, err := s.rpc.GetBlockVerbose2(ctx, blockHash)
		if err != nil {
			return fmt.Errorf("getblock(%s): %w", blockHash, err)
		}

		// Verify immediate parent hash against our checkpoint before connecting.
		if height > 0 && cp.LastHeight == height-1 && cp.LastBlockHash != "" && blkVerbose.PreviousBlockHash != cp.LastBlockHash {
			ancestorHeight, ancestorHash, err := s.findCommonAncestor(ctx, height-1)
			if err != nil {
				return err
			}
			impactedWallets, rolledBackTxids, err := s.repo.RollbackToAncestorAtomic(ctx, s.network, ancestorHeight, ancestorHash)
			if err != nil {
				return err
			}
			for _, wid := range impactedWallets {
				s.emitReorgAndBalance(ctx, wid.String(), rolledBackTxids, ancestorHeight, info.Blocks)
			}
			height = ancestorHeight
			cp.LastHeight = ancestorHeight
			cp.LastBlockHash = ancestorHash
			continue
		}

		indexedBlk, err := convertVerboseBlock(s.network, blkVerbose)
		if err != nil {
			return err
		}

		impacts, err := s.repo.ConnectBlockAtomic(ctx, indexedBlk)
		if err != nil {
			return err
		}

		cp.LastHeight = height
		cp.LastBlockHash = blkVerbose.Hash

		notifiedWallets := make(map[string]struct{})
		for _, imp := range impacts {
			wid := imp.WalletID.String()
			eventName := "wallet.transaction.confirming"
			confs := 1
			if imp.Status == "confirmed" {
				eventName = "wallet.transaction.confirmed"
				confs = 6
			}
			_ = s.repo.NotifyWalletEvent(ctx, map[string]any{
				"event":     eventName,
				"network":   s.network,
				"wallet_id": wid,
				"timestamp": time.Now().UTC().Format(time.RFC3339),
				"data": map[string]any{
					"txid":          imp.TxID,
					"block_height":  height,
					"block_hash":    blkVerbose.Hash,
					"confirmations": confs,
					"status":        imp.Status,
				},
			})
			notifiedWallets[wid] = struct{}{}
		}
		for wid := range notifiedWallets {
			s.emitBalanceEvent(ctx, wid)
		}
	}

	_ = s.repo.NotifyWalletEvent(ctx, map[string]any{
		"event":     "wallet.sync.updated",
		"network":   s.network,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"data": map[string]any{
			"indexed_height": info.Blocks,
			"node_height":    info.Blocks,
			"is_syncing":     false,
		},
	})
	return nil
}

func (s *Scanner) findCommonAncestor(ctx context.Context, startCheckHeight int) (int, string, error) {
	for h := startCheckHeight; h >= 0; h-- {
		storedHash, exists, err := s.repo.GetCanonicalBlockHashAtHeight(ctx, s.network, h)
		if err != nil {
			return -1, "", err
		}
		if !exists {
			continue
		}
		nodeHash, err := s.rpc.GetBlockHash(ctx, h)
		if err == nil && nodeHash == storedHash {
			return h, storedHash, nil
		}
	}
	return -1, "", nil
}

func convertVerboseBlock(network string, blk bitcoin.BlockVerbose) (repository.IndexedBlock, error) {
	out := repository.IndexedBlock{
		Network:   network,
		Hash:      blk.Hash,
		Height:    blk.Height,
		PrevHash:  blk.PreviousBlockHash,
		BlockTime: time.Unix(blk.Time, 0).UTC(),
		Txs:       make([]repository.IndexedTx, 0, len(blk.Tx)),
	}
	for _, tx := range blk.Tx {
		var feePtr *int64
		if tx.Fee > 0 {
			f := bitcoin.BtcFloatToSats(tx.Fee)
			feePtr = &f
		}
		itx := repository.IndexedTx{
			TxID:    tx.TxID,
			RawHex:  tx.Hex,
			FeeSats: feePtr,
			VSize:   tx.VSize,
			Inputs:  make([]repository.IndexedInput, 0, len(tx.Vin)),
			Outputs: make([]repository.IndexedOutput, 0, len(tx.Vout)),
		}
		for vinIdx, vin := range tx.Vin {
			if vin.Coinbase != "" || vin.TxID == "" {
				continue
			}
			var valPtr *int64
			if vin.PrevOut != nil {
				v := bitcoin.BtcFloatToSats(vin.PrevOut.Value)
				valPtr = &v
			}
			itx.Inputs = append(itx.Inputs, repository.IndexedInput{
				Vin:       vinIdx,
				PrevTxID:  vin.TxID,
				PrevVout:  int(vin.Vout),
				ValueSats: valPtr,
			})
		}
		for _, vout := range tx.Vout {
			spk, err := hex.DecodeString(vout.ScriptPubKey.Hex)
			if err != nil {
				spk = nil
			}
			itx.Outputs = append(itx.Outputs, repository.IndexedOutput{
				Vout:         int(vout.N),
				ValueSats:    bitcoin.BtcFloatToSats(vout.Value),
				ScriptPubKey: spk,
				Address:      vout.ScriptPubKey.Address,
			})
		}
		out.Txs = append(out.Txs, itx)
	}
	return out, nil
}

// ProcessRawTxBytes decodes a raw Bitcoin transaction (e.g. from ZMQ rawtx) and indexes mempool impact atomically.
func (s *Scanner) ProcessRawTxBytes(ctx context.Context, rawBytes []byte) error {
	msgTx, err := bitcoin.DecodeWireTx(rawBytes)
	if err != nil {
		return err
	}
	params, _, err := address.NetworkParams(s.network)
	if err != nil {
		return err
	}

	txid := msgTx.TxHash().String()
	itx := repository.IndexedTx{
		TxID:    txid,
		RawHex:  hex.EncodeToString(rawBytes),
		VSize:   msgTx.SerializeSize(),
		Inputs:  make([]repository.IndexedInput, 0, len(msgTx.TxIn)),
		Outputs: make([]repository.IndexedOutput, 0, len(msgTx.TxOut)),
	}
	for idx, in := range msgTx.TxIn {
		if in.PreviousOutPoint.Hash.String() == "0000000000000000000000000000000000000000000000000000000000000000" {
			continue
		}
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

	impacts, err := s.repo.IndexMempoolTxAtomic(ctx, s.network, itx)
	if err != nil {
		return err
	}
	for _, imp := range impacts {
		wid := imp.WalletID.String()
		if imp.Status == "pending" {
			_ = s.repo.NotifyWalletEvent(ctx, map[string]any{
				"event":     "wallet.transaction.detected",
				"network":   s.network,
				"wallet_id": wid,
				"timestamp": time.Now().UTC().Format(time.RFC3339),
				"data": map[string]any{
					"txid":          txid,
					"status":        "pending",
					"confirmations": 0,
				},
			})
		}
		s.emitBalanceEvent(ctx, wid)
	}
	return nil
}

func (s *Scanner) runZmqRawTxLoop(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		sub := zmq4.NewSub(ctx)
		if err := sub.Dial(s.zmqRawTxAddr); err != nil {
			_ = sub.Close()
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
				continue
			}
		}
		if err := sub.SetOption(zmq4.OptionSubscribe, "rawtx"); err != nil {
			_ = sub.Close()
			continue
		}
		log.Printf("[zmq:%s] subscribed to rawtx at %s", s.network, s.zmqRawTxAddr)

		for {
			msg, err := sub.Recv()
			if err != nil {
				_ = sub.Close()
				break
			}
			if len(msg.Frames) >= 2 {
				if s.inIBD.Load() {
					continue
				}
				if procErr := s.ProcessRawTxBytes(ctx, msg.Frames[1]); procErr != nil {
					log.Printf("[zmq:%s] rawtx process error: %v", s.network, procErr)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (s *Scanner) runZmqHashBlockLoop(ctx context.Context, trigger chan<- struct{}) {
	for {
		if ctx.Err() != nil {
			return
		}
		sub := zmq4.NewSub(ctx)
		if err := sub.Dial(s.zmqHashBlockAddr); err != nil {
			_ = sub.Close()
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
				continue
			}
		}
		if err := sub.SetOption(zmq4.OptionSubscribe, "hashblock"); err != nil {
			_ = sub.Close()
			continue
		}
		log.Printf("[zmq:%s] subscribed to hashblock at %s", s.network, s.zmqHashBlockAddr)

		for {
			_, err := sub.Recv()
			if err != nil {
				_ = sub.Close()
				break
			}
			select {
			case trigger <- struct{}{}:
			default:
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (s *Scanner) emitBalanceEvent(ctx context.Context, walletIDStr string) {
	// Lookup balance via uuid helper
	var total, avail, pend, locked int64
	err := s.repo.Pool().QueryRow(ctx, `
		SELECT
			COALESCE(SUM(value_sats) FILTER (WHERE is_spent = false AND is_confirmed = true AND is_locked = false), 0),
			COALESCE(SUM(value_sats) FILTER (WHERE is_spent = false AND is_confirmed = false), 0),
			COALESCE(SUM(value_sats) FILTER (WHERE is_spent = false AND is_confirmed = true AND is_locked = true), 0)
		FROM utxos WHERE wallet_id = $1::uuid AND network = $2
	`, walletIDStr, s.network).Scan(&avail, &pend, &locked)
	if err != nil {
		return
	}
	total = avail + pend + locked
	_ = s.repo.NotifyWalletEvent(ctx, map[string]any{
		"event":     "wallet.balance.updated",
		"network":   s.network,
		"wallet_id": walletIDStr,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"data": map[string]any{
			"total_sats":     total,
			"available_sats": avail,
			"pending_sats":   pend,
			"locked_sats":    locked,
		},
	})
}

func (s *Scanner) emitReorgAndBalance(ctx context.Context, walletIDStr string, affectedTxids []string, rollbackHeight, newTip int) {
	_ = s.repo.NotifyWalletEvent(ctx, map[string]any{
		"event":     "wallet.transaction.reorged",
		"network":   s.network,
		"wallet_id": walletIDStr,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"data": map[string]any{
			"affected_txids":  affectedTxids,
			"rollback_height": rollbackHeight,
			"new_tip_height":  newTip,
		},
	})
	s.emitBalanceEvent(ctx, walletIDStr)
}
