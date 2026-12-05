package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Network            string
	MainnetEnabled     bool
	DatabaseURL        string
	BitcoinRPCURL      string
	BitcoinRPCUser     string
	BitcoinRPCPass     string
	RegtestMinerWallet string
	ZmqRawTxAddr       string
	ZmqHashBlockAddr   string
	APIListenAddr      string
	AllowedOrigin      string
	ScannerPollSeconds int
	MigrationsDir      string
}

func Load() (Config, error) {
	network := strings.ToLower(strings.TrimSpace(getEnv("APP_ENV_NETWORK", "regtest")))
	if network != "regtest" && network != "signet" && network != "mainnet" {
		return Config{}, fmt.Errorf("invalid APP_ENV_NETWORK %q: must be regtest, signet, or mainnet", network)
	}

	mainnetEnabled := strings.EqualFold(getEnv("MAINNET_ENABLED", "false"), "true")
	pollSeconds, err := strconv.Atoi(getEnv("SCANNER_POLL_INTERVAL_SECONDS", "5"))
	if err != nil || pollSeconds < 1 {
		pollSeconds = 5
	}

	cfg := Config{
		Network:            network,
		MainnetEnabled:     mainnetEnabled,
		DatabaseURL:        getEnv("DATABASE_URL", "postgres://btcwallet:regtest-pg-pass@localhost:5432/btcwallet_regtest?sslmode=disable"),
		BitcoinRPCURL:      strings.TrimRight(getEnv("BITCOIN_RPC_URL", "http://127.0.0.1:18443"), "/"),
		BitcoinRPCUser:     getEnv("BITCOIN_RPC_USER", "btcwallet"),
		BitcoinRPCPass:     getEnv("BITCOIN_RPC_PASS", "regtest-local-dev-pass"),
		RegtestMinerWallet: getEnv("BITCOIN_REGTEST_WALLET", "regtest_miner"),
		ZmqRawTxAddr:       getEnv("ZMQ_RAWTX_ADDR", "tcp://127.0.0.1:28332"),
		ZmqHashBlockAddr:   getEnv("ZMQ_HASHBLOCK_ADDR", "tcp://127.0.0.1:28333"),
		APIListenAddr:      getEnv("API_LISTEN_ADDR", ":8081"),
		AllowedOrigin:      getEnv("ALLOWED_ORIGIN", "http://localhost:8080"),
		ScannerPollSeconds: pollSeconds,
		MigrationsDir:      getEnv("MIGRATIONS_DIR", "migrations"),
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	return val
}
