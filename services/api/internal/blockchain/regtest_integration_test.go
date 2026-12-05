//go:build integration

package blockchain

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"testing"
	"time"

	"btc-wallet/api/internal/address"
	"btc-wallet/api/internal/bitcoin"
	"btc-wallet/api/internal/repository"

	"github.com/btcsuite/btcd/btcutil/v2/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func deriveFreshRegtestAccount(t *testing.T) (string, string) {
	t.Helper()
	seed := make([]byte, 64)
	if _, err := rand.Read(seed); err != nil {
		t.Fatal(err)
	}
	master, err := hdkeychain.NewMaster(seed, &chaincfg.RegressionNetParams)
	if err != nil {
		t.Fatal(err)
	}
	purpose, _ := master.Derive(hdkeychain.HardenedKeyStart + 84)
	coin, _ := purpose.Derive(hdkeychain.HardenedKeyStart + 1)
	acct, _ := coin.Derive(hdkeychain.HardenedKeyStart + 0)
	pubAcct, _ := acct.Neuter()
	tpub := pubAcct.String()
	fpBytes := make([]byte, 4)
	_, _ = rand.Read(fpBytes)
	fp := hex.EncodeToString(fpBytes)
	return fp, tpub
}

func TestRegtestSyncDuplicateRestartAndReorgIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	rpcURL := os.Getenv("TEST_BITCOIN_RPC_URL")
	if dbURL == "" || rpcURL == "" {
		t.Skip("Set TEST_DATABASE_URL and TEST_BITCOIN_RPC_URL to run Regtest integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	repo := repository.New(pool)
	if err := repo.ApplyMigrations(ctx, "../../migrations"); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	rpc := bitcoin.NewRPCClient(rpcURL, "btcwallet", "regtest-local-dev-pass")
	minerAddr, err := rpc.EnsureRegtestMinerWallet(ctx, "regtest_miner")
	if err != nil {
		t.Fatalf("ensure regtest miner: %v", err)
	}

	fpA, tpubA := deriveFreshRegtestAccount(t)
	walletAID := uuid.New()
	walletRec, addrA0, err := repo.RegisterWallet(ctx, repository.RegisterWalletParams{
		WalletID:           walletAID,
		Label:              "Integration Wallet A",
		Fingerprint:        fpA,
		Network:            "regtest",
		AccountXpub:        tpubA,
		ExternalDescriptor: fmt.Sprintf("wpkh([%s/84'/1'/0']%s/0/*)", fpA, tpubA),
		InternalDescriptor: fmt.Sprintf("wpkh([%s/84'/1'/0']%s/1/*)", fpA, tpubA),
		GapLimit:           20,
	})
	if err != nil {
		t.Fatalf("register wallet A: %v", err)
	}
	walletAID = walletRec.ID
	if err := address.ValidateAddressForNetwork(addrA0, "regtest"); err != nil {
		t.Fatalf("invalid derived address: %v", err)
	}

	scanner := NewScanner("regtest", rpc, repo, "tcp://127.0.0.1:28332", "tcp://127.0.0.1:28333", 2*time.Second)
	if err := scanner.SyncToTip(ctx); err != nil {
		t.Fatalf("initial sync: %v", err)
	}

	balBefore, err := repo.GetBalance(ctx, walletAID, "regtest")
	if err != nil {
		t.Fatal(err)
	}

	// Fund Wallet A in mempool and verify ZMQ/rawtx mempool indexing + duplicate idempotency
	txid, err := rpc.SendToAddress(ctx, "regtest_miner", addrA0, "0.5")
	if err != nil {
		t.Fatalf("sendtoaddress: %v", err)
	}
	rawInfo, err := rpc.GetRawTransactionVerbose(ctx, txid)
	if err != nil {
		t.Fatalf("getrawtransaction: %v", err)
	}
	rawBytes, _ := hex.DecodeString(rawInfo.Hex)
	if err := scanner.ProcessRawTxBytes(ctx, rawBytes); err != nil {
		t.Fatalf("process rawtx #1: %v", err)
	}
	if err := scanner.ProcessRawTxBytes(ctx, rawBytes); err != nil {
		t.Fatalf("process duplicate rawtx #2: %v", err)
	}

	balPending, err := repo.GetBalance(ctx, walletAID, "regtest")
	if err != nil {
		t.Fatal(err)
	}
	if balPending.PendingSats != balBefore.PendingSats+50_000_000 {
		t.Fatalf("expected +%d pending sats without double count, got %+v (before=%+v)", 50_000_000, balPending, balBefore)
	}

	// Mine block (simulating restart gap recovery by calling SyncToTip after mining)
	hashes, err := rpc.GenerateToAddress(ctx, 1, minerAddr)
	if err != nil {
		t.Fatal(err)
	}
	if err := scanner.SyncToTip(ctx); err != nil {
		t.Fatal(err)
	}
	// Duplicate block sync check
	if err := scanner.SyncToTip(ctx); err != nil {
		t.Fatal(err)
	}

	balConfirmed, err := repo.GetBalance(ctx, walletAID, "regtest")
	if err != nil {
		t.Fatal(err)
	}
	if balConfirmed.AvailableSats != balBefore.AvailableSats+50_000_000 || balConfirmed.PendingSats != balBefore.PendingSats {
		t.Fatalf("expected +50,000,000 available sats, got %+v (before=%+v)", balConfirmed, balBefore)
	}

	// Simulate real Bitcoin Core reorg using invalidateblock + competing branch mined to a distinct address
	altMinerRaw, err := rpc.Call(ctx, "regtest_miner", "getnewaddress", "alt_miner", "bech32")
	if err != nil {
		t.Fatalf("get alt miner address: %v", err)
	}
	altMinerAddr := string(altMinerRaw)
	if len(altMinerAddr) >= 2 && altMinerAddr[0] == '"' {
		altMinerAddr = altMinerAddr[1 : len(altMinerAddr)-1]
	}

	if _, err := rpc.Call(ctx, "", "invalidateblock", hashes[0]); err != nil {
		t.Fatalf("invalidateblock: %v", err)
	}
	if _, err := rpc.GenerateToAddress(ctx, 2, altMinerAddr); err != nil {
		t.Fatalf("mine competing branch: %v", err)
	}
	if err := scanner.SyncToTip(ctx); err != nil {
		t.Fatalf("reorg sync: %v", err)
	}

	balAfterReorg, err := repo.GetBalance(ctx, walletAID, "regtest")
	if err != nil {
		t.Fatal(err)
	}
	if balAfterReorg.AvailableSats != balBefore.AvailableSats+50_000_000 {
		t.Fatalf("expected +50,000,000 sats reconciled on competing chain, got %+v", balAfterReorg)
	}

	// Verify checkpoint persisted at current node tip (simulating listener restart recovery)
	infoTip, err := rpc.GetBlockchainInfo(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cp, err := repo.GetCheckpoint(ctx, "regtest")
	if err != nil {
		t.Fatal(err)
	}
	if cp.LastHeight != infoTip.Blocks || cp.LastBlockHash != infoTip.BestBlockHash {
		t.Fatalf("checkpoint mismatch after reorg: got height=%d hash=%s, want height=%d hash=%s",
			cp.LastHeight, cp.LastBlockHash, infoTip.Blocks, infoTip.BestBlockHash)
	}
}
