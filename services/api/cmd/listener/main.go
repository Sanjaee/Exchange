package main

import (
	"context"
	"encoding/json"
	"log"
	"os/signal"
	"syscall"
	"time"

	"btc-wallet/api/internal/bitcoin"
	"btc-wallet/api/internal/blockchain"
	"btc-wallet/api/internal/config"
	"btc-wallet/api/internal/repository"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect postgres pool: %v", err)
	}
	defer pool.Close()

	repo := repository.New(pool)
	if err := repo.ApplyMigrations(ctx, cfg.MigrationsDir); err != nil {
		log.Fatalf("apply migrations: %v", err)
	}

	rpc := bitcoin.NewRPCClient(cfg.BitcoinRPCURL, cfg.BitcoinRPCUser, cfg.BitcoinRPCPass)
	scanner := blockchain.NewScanner(
		cfg.Network,
		rpc,
		repo,
		cfg.ZmqRawTxAddr,
		cfg.ZmqHashBlockAddr,
		time.Duration(cfg.ScannerPollSeconds)*time.Second,
	)

	if cfg.Network == "regtest" {
		go listenRegtestRescan(ctx, cfg.DatabaseURL, cfg.Network, repo, scanner)
	}

	log.Printf("[listener] starting blockchain scanner & ZMQ listener (network=%s)", cfg.Network)
	scanner.Run(ctx)
}

func listenRegtestRescan(
	ctx context.Context,
	databaseURL string,
	network string,
	repo *repository.Repository,
	scanner *blockchain.Scanner,
) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return
	}
	defer pool.Close()

	for {
		if ctx.Err() != nil {
			return
		}
		conn, err := pool.Acquire(ctx)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		if _, err := conn.Exec(ctx, "LISTEN wallet_events"); err != nil {
			conn.Release()
			time.Sleep(2 * time.Second)
			continue
		}

		for {
			notif, err := conn.Conn().WaitForNotification(ctx)
			if err != nil {
				conn.Release()
				break
			}
			var payload struct {
				Event   string `json:"event"`
				Network string `json:"network"`
			}
			if json.Unmarshal([]byte(notif.Payload), &payload) == nil &&
				payload.Event == "wallet.rescan.requested" &&
				payload.Network == network {
				_, _ = repo.Pool().Exec(ctx, `UPDATE sync_checkpoints SET last_height = -1, last_block_hash = NULL WHERE network = $1`, network)
				if err := scanner.SyncToTip(ctx); err != nil {
					log.Printf("[listener:%s] rescan error: %v", network, err)
				}
			}
		}
	}
}
