package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"btc-wallet/api/internal/bitcoin"
	"btc-wallet/api/internal/config"
	"btc-wallet/api/internal/repository"
	"btc-wallet/api/internal/transaction"
	"btc-wallet/api/internal/utxo"
	"btc-wallet/api/internal/websocket"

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
	utxoSvc := utxo.NewService(repo)
	txSvc := transaction.NewService(repo, rpc)
	hub := websocket.NewHub(cfg.AllowedOrigin)

	go listenPostgresEvents(ctx, cfg.DatabaseURL, hub)

	srv := NewServer(cfg, repo, rpc, utxoSvc, txSvc, hub)
	httpServer := &http.Server{
		Addr:              cfg.APIListenAddr,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("[api] listening on %s (network=%s)", cfg.APIListenAddr, cfg.Network)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}

func listenPostgresEvents(ctx context.Context, databaseURL string, hub *websocket.Hub) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		log.Printf("[pg-listen] init error: %v", err)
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
			var evt websocket.EventEnvelope
			if json.Unmarshal([]byte(notif.Payload), &evt) == nil {
				if evt.Event != "wallet.rescan.requested" {
					hub.Broadcast(evt)
				}
			}
		}
	}
}
