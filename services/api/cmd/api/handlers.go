package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"btc-wallet/api/internal/address"
	"btc-wallet/api/internal/bitcoin"
	"btc-wallet/api/internal/config"
	"btc-wallet/api/internal/repository"
	"btc-wallet/api/internal/security"
	"btc-wallet/api/internal/transaction"
	"btc-wallet/api/internal/utxo"
	"btc-wallet/api/internal/websocket"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Server struct {
	cfg     config.Config
	repo    *repository.Repository
	rpc     *bitcoin.RPCClient
	utxoSvc *utxo.Service
	txSvc   *transaction.Service
	hub     *websocket.Hub
}

func NewServer(
	cfg config.Config,
	repo *repository.Repository,
	rpc *bitcoin.RPCClient,
	utxoSvc *utxo.Service,
	txSvc *transaction.Service,
	hub *websocket.Hub,
) *Server {
	return &Server{
		cfg:     cfg,
		repo:    repo,
		rpc:     rpc,
		utxoSvc: utxoSvc,
		txSvc:   txSvc,
		hub:     hub,
	}
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(security.SecurityHeadersMiddleware(s.cfg.AllowedOrigin))
	r.Use(security.RejectSecretsMiddleware)

	r.Route("/api/v1", func(api chi.Router) {
		api.Get("/health", s.handleHealth)
		api.Get("/network/status", s.handleNetworkStatus)
		api.Get("/fees/estimate", s.handleEstimateFees)
		api.Get("/ws", s.hub.ServeWS)

		api.Post("/wallets", s.handleRegisterWallet)
		api.Get("/wallets", s.handleListWallets)

		api.Route("/wallets/{walletId}", func(wr chi.Router) {
			wr.Post("/descriptors", s.handleAttachDescriptor)
			wr.Patch("/", s.handleRenameWallet)
			wr.Delete("/", s.handleDeleteWallet)
			wr.Get("/snapshot", s.handleSnapshot)
			wr.Get("/balance", s.handleBalance)
			wr.Get("/addresses", s.handleListAddresses)
			wr.Post("/addresses/derive-next", s.handleDeriveNextAddress)
			wr.Get("/utxos", s.handleListUTXOs)
			wr.Patch("/utxos/{txid}/{vout}/lock", s.handleLockUTXO)
			wr.Get("/transactions", s.handleListTransactions)
			wr.Get("/transactions/{txid}", s.handleTransactionDetail)
			wr.Get("/settings", s.handleGetSettings)
			wr.Patch("/settings", s.handlePatchSettings)
			wr.Get("/audit-events", s.handleAuditEvents)
			wr.Post("/rescan", s.handleRescan)
		})

		api.Post("/transactions/broadcast", s.handleBroadcast)

		if s.cfg.Network == "regtest" {
			api.Post("/regtest/faucet", s.handleRegtestFaucet)
			api.Post("/regtest/mine", s.handleRegtestMine)
		}
	})

	return r
}

func (s *Server) requireValidNetwork(w http.ResponseWriter, net string) (string, bool) {
	if net == "" {
		net = s.cfg.Network
	}
	net = strings.ToLower(strings.TrimSpace(net))
	if err := security.ValidateNetwork(net, s.cfg.MainnetEnabled); err != nil {
		status := http.StatusBadRequest
		code := "INVALID_NETWORK"
		if errors.Is(err, security.ErrMainnetDisabled) {
			status = http.StatusForbidden
			code = "MAINNET_DISABLED"
		}
		security.WriteJSONError(w, status, code, err.Error())
		return "", false
	}
	if net != s.cfg.Network {
		security.WriteJSONError(w, http.StatusConflict, "NETWORK_MISMATCH",
			"This backend node runs on "+s.cfg.Network+" and cannot serve isolated "+net+" requests.")
		return "", false
	}
	return net, true
}

func parseWalletUUID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	raw := chi.URLParam(r, "walletId")
	id, err := uuid.Parse(raw)
	if err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_WALLET_ID", "Invalid wallet UUID.")
		return uuid.Nil, false
	}
	return id, true
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	dbStatus := "up"
	if err := s.repo.Ping(ctx); err != nil {
		dbStatus = "down"
	}

	rpcStatus := "up"
	if _, err := s.rpc.GetBlockchainInfo(ctx); err != nil {
		rpcStatus = "down"
	}

	security.WriteJSON(w, http.StatusOK, map[string]any{
		"status":          "ok",
		"db":              dbStatus,
		"bitcoin_rpc":     rpcStatus,
		"zmq":             "configured",
		"active_networks": []string{s.cfg.Network},
	})
}

func (s *Server) buildNetworkStatus(ctx context.Context, network string) map[string]any {
	cp, err := s.repo.GetCheckpoint(ctx, network)
	indexedHeight := -1
	var indexedHash *string
	if err == nil {
		indexedHeight = cp.LastHeight
		if cp.LastBlockHash != "" {
			h := cp.LastBlockHash
			indexedHash = &h
		}
	}

	info, rpcErr := s.rpc.GetBlockchainInfo(ctx)
	if rpcErr != nil {
		return map[string]any{
			"network":               network,
			"node_connected":        false,
			"chain":                 network,
			"node_blocks":           0,
			"node_headers":          0,
			"verification_progress": 0.0,
			"indexed_height":        indexedHeight,
			"indexed_block_hash":    indexedHash,
			"zmq_connected":         false,
			"mainnet_enabled":       s.cfg.MainnetEnabled,
		}
	}

	return map[string]any{
		"network":               network,
		"node_connected":        true,
		"chain":                 info.Chain,
		"node_blocks":           info.Blocks,
		"node_headers":          info.Headers,
		"verification_progress": info.VerificationProgress,
		"indexed_height":        indexedHeight,
		"indexed_block_hash":    indexedHash,
		"zmq_connected":         true,
		"mainnet_enabled":       s.cfg.MainnetEnabled,
	}
}

func (s *Server) handleNetworkStatus(w http.ResponseWriter, r *http.Request) {
	net, ok := s.requireValidNetwork(w, r.URL.Query().Get("network"))
	if !ok {
		return
	}
	security.WriteJSON(w, http.StatusOK, s.buildNetworkStatus(r.Context(), net))
}

func (s *Server) handleEstimateFees(w http.ResponseWriter, r *http.Request) {
	net, ok := s.requireValidNetwork(w, r.URL.Query().Get("network"))
	if !ok {
		return
	}
	res := s.txSvc.EstimateFees(r.Context(), net)
	security.WriteJSON(w, http.StatusOK, res)
}

type registerWalletReq struct {
	WalletID           string `json:"wallet_id"`
	Label              string `json:"label"`
	Fingerprint        string `json:"fingerprint"`
	Network            string `json:"network"`
	AccountXpub        string `json:"account_xpub"`
	ExternalDescriptor string `json:"external_descriptor"`
	InternalDescriptor string `json:"internal_descriptor"`
	GapLimit           int    `json:"gap_limit"`
}

func (s *Server) handleRegisterWallet(w http.ResponseWriter, r *http.Request) {
	var req registerWalletReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request JSON.")
		return
	}
	net, ok := s.requireValidNetwork(w, req.Network)
	if !ok {
		return
	}

	if err := address.ValidateAccountDescriptor(req.ExternalDescriptor, req.AccountXpub, net, "external"); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_DESCRIPTOR", err.Error())
		return
	}
	if err := address.ValidateAccountDescriptor(req.InternalDescriptor, req.AccountXpub, net, "internal"); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_DESCRIPTOR", err.Error())
		return
	}

	walletID := uuid.New()
	if strings.TrimSpace(req.WalletID) != "" {
		parsed, err := uuid.Parse(strings.TrimSpace(req.WalletID))
		if err != nil {
			security.WriteJSONError(w, http.StatusBadRequest, "INVALID_WALLET_ID", "Invalid wallet_id UUID.")
			return
		}
		walletID = parsed
	}
	if strings.TrimSpace(req.Label) == "" {
		req.Label = "Main Wallet"
	}

	rec, firstAddr, err := s.repo.RegisterWallet(r.Context(), repository.RegisterWalletParams{
		WalletID:           walletID,
		Label:              req.Label,
		Fingerprint:        req.Fingerprint,
		Network:            net,
		AccountXpub:        req.AccountXpub,
		ExternalDescriptor: req.ExternalDescriptor,
		InternalDescriptor: req.InternalDescriptor,
		GapLimit:           req.GapLimit,
	})
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	// Notify listener to trigger checkpoint rescan on regtest for restored wallets.
	_ = s.repo.NotifyWalletEvent(r.Context(), map[string]any{
		"event":     "wallet.rescan.requested",
		"network":   net,
		"wallet_id": rec.ID.String(),
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"data":      map[string]any{},
	})

	security.WriteJSON(w, http.StatusCreated, map[string]any{
		"wallet": map[string]any{
			"id":          rec.ID.String(),
			"label":       rec.Label,
			"fingerprint": rec.Fingerprint,
		},
		"initial_receive_address": firstAddr,
	})
}

func (s *Server) handleAttachDescriptor(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	var req registerWalletReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request JSON.")
		return
	}
	net, ok := s.requireValidNetwork(w, req.Network)
	if !ok {
		return
	}
	if err := address.ValidateAccountDescriptor(req.ExternalDescriptor, req.AccountXpub, net, "external"); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_DESCRIPTOR", err.Error())
		return
	}
	if err := address.ValidateAccountDescriptor(req.InternalDescriptor, req.AccountXpub, net, "internal"); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_DESCRIPTOR", err.Error())
		return
	}

	exists, err := s.repo.WalletExists(r.Context(), walletID)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if !exists {
		security.WriteJSONError(w, http.StatusNotFound, "WALLET_NOT_FOUND", "Wallet not registered.")
		return
	}

	_, _, err = s.repo.RegisterWallet(r.Context(), repository.RegisterWalletParams{
		WalletID:           walletID,
		Label:              "Wallet",
		Fingerprint:        "00000000",
		Network:            net,
		AccountXpub:        req.AccountXpub,
		ExternalDescriptor: req.ExternalDescriptor,
		InternalDescriptor: req.InternalDescriptor,
		GapLimit:           req.GapLimit,
	})
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListWallets(w http.ResponseWriter, r *http.Request) {
	list, err := s.repo.ListWallets(r.Context())
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, map[string]any{"wallets": list})
}

func (s *Server) handleRenameWallet(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	var body struct {
		Label string `json:"label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Label) == "" {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_LABEL", "Wallet label is required.")
		return
	}
	if err := s.repo.RenameWallet(r.Context(), walletID, body.Label); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			security.WriteJSONError(w, http.StatusNotFound, "WALLET_NOT_FOUND", "Wallet not found.")
			return
		}
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteWallet(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	if err := s.repo.DeleteWallet(r.Context(), walletID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			security.WriteJSONError(w, http.StatusNotFound, "WALLET_NOT_FOUND", "Wallet not found.")
			return
		}
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	net, ok := s.requireValidNetwork(w, r.URL.Query().Get("network"))
	if !ok {
		return
	}

	exists, err := s.repo.WalletExists(r.Context(), walletID)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if !exists {
		security.WriteJSONError(w, http.StatusNotFound, "WALLET_NOT_FOUND", "Wallet not registered on backend.")
		return
	}

	bal, err := s.utxoSvc.GetBalance(r.Context(), walletID, net)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	recvAddr, err := s.repo.GetActiveReceiveAddress(r.Context(), walletID, net)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	utxos, err := s.utxoSvc.ListUTXOs(r.Context(), walletID, net, false)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	txs, err := s.repo.ListWalletTransactions(r.Context(), walletID, net, "all", 20, 0)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	settings, err := s.repo.GetSettings(r.Context(), walletID)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	security.WriteJSON(w, http.StatusOK, map[string]any{
		"balance":                bal,
		"active_receive_address": recvAddr,
		"utxos":                  utxos,
		"recent_transactions":    txs,
		"network_status":         s.buildNetworkStatus(r.Context(), net),
		"settings":               settings,
	})
}

func (s *Server) handleBalance(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	net, ok := s.requireValidNetwork(w, r.URL.Query().Get("network"))
	if !ok {
		return
	}
	bal, err := s.utxoSvc.GetBalance(r.Context(), walletID, net)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, bal)
}

func (s *Server) handleListAddresses(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	net, ok := s.requireValidNetwork(w, r.URL.Query().Get("network"))
	if !ok {
		return
	}
	chain := r.URL.Query().Get("chain")
	if chain == "" {
		chain = "external"
	}
	if chain != "external" && chain != "internal" {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_CHAIN", "chain must be external or internal")
		return
	}
	list, err := s.repo.ListAddresses(r.Context(), walletID, net, chain)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, map[string]any{"addresses": list})
}

func (s *Server) handleDeriveNextAddress(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	var body struct {
		Network string `json:"network"`
		Chain   string `json:"chain"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON.")
		return
	}
	net, ok := s.requireValidNetwork(w, body.Network)
	if !ok {
		return
	}
	if body.Chain == "" {
		body.Chain = "external"
	}
	addrView, err := s.repo.DeriveNextAddress(r.Context(), walletID, net, body.Chain)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, addrView)
}

func (s *Server) handleListUTXOs(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	net, ok := s.requireValidNetwork(w, r.URL.Query().Get("network"))
	if !ok {
		return
	}
	includeSpent := r.URL.Query().Get("include_spent") == "true"
	list, err := s.utxoSvc.ListUTXOs(r.Context(), walletID, net, includeSpent)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, map[string]any{"utxos": list})
}

func (s *Server) handleLockUTXO(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	txid := chi.URLParam(r, "txid")
	vout, err := strconv.Atoi(chi.URLParam(r, "vout"))
	if err != nil || vout < 0 {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_VOUT", "Invalid vout.")
		return
	}
	var body struct {
		Network  string `json:"network"`
		IsLocked bool   `json:"is_locked"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON.")
		return
	}
	net, ok := s.requireValidNetwork(w, body.Network)
	if !ok {
		return
	}

	if err := s.utxoSvc.SetLock(r.Context(), walletID, net, txid, vout, body.IsLocked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			security.WriteJSONError(w, http.StatusNotFound, "UTXO_NOT_FOUND", "Unspent UTXO not found.")
			return
		}
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListTransactions(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	net, ok := s.requireValidNetwork(w, r.URL.Query().Get("network"))
	if !ok {
		return
	}
	status := r.URL.Query().Get("status")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	txs, err := s.repo.ListWalletTransactions(r.Context(), walletID, net, status, limit, offset)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, map[string]any{"transactions": txs})
}

func (s *Server) handleTransactionDetail(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	net, ok := s.requireValidNetwork(w, r.URL.Query().Get("network"))
	if !ok {
		return
	}
	txid := chi.URLParam(r, "txid")
	detail, err := s.repo.GetTransactionDetail(r.Context(), walletID, net, txid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			security.WriteJSONError(w, http.StatusNotFound, "TX_NOT_FOUND", "Transaction not found.")
			return
		}
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, detail)
}

func (s *Server) handleBroadcast(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WalletID string `json:"wallet_id"`
		Network  string `json:"network"`
		RawTxHex string `json:"raw_tx_hex"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid broadcast payload.")
		return
	}
	net, ok := s.requireValidNetwork(w, body.Network)
	if !ok {
		return
	}
	walletID, err := uuid.Parse(strings.TrimSpace(body.WalletID))
	if err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_WALLET_ID", "Invalid wallet_id UUID.")
		return
	}

	res, err := s.txSvc.Broadcast(r.Context(), walletID, net, body.RawTxHex)
	if err != nil {
		switch {
		case errors.Is(err, transaction.ErrInvalidTransaction):
			security.WriteJSONError(w, http.StatusBadRequest, "INVALID_TX", err.Error())
		case errors.Is(err, transaction.ErrMempoolRejected):
			security.WriteJSONError(w, http.StatusUnprocessableEntity, "MEMPOOL_REJECTED", err.Error())
		default:
			security.WriteJSONError(w, http.StatusBadGateway, "BROADCAST_FAILED", err.Error())
		}
		return
	}
	security.WriteJSON(w, http.StatusCreated, res)
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	settings, err := s.repo.GetSettings(r.Context(), walletID)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if settings == nil {
		security.WriteJSONError(w, http.StatusNotFound, "SETTINGS_NOT_FOUND", "Wallet settings not found.")
		return
	}
	security.WriteJSON(w, http.StatusOK, settings)
}

func (s *Server) handlePatchSettings(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	var body struct {
		ActiveNetwork   *string `json:"active_network"`
		DisplayUnit     *string `json:"display_unit"`
		AutoLockSeconds *int    `json:"auto_lock_seconds"`
		ConfirmMainnet  *bool   `json:"confirm_mainnet"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON.")
		return
	}

	if body.ActiveNetwork != nil {
		if err := security.ValidateNetwork(*body.ActiveNetwork, s.cfg.MainnetEnabled); err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, security.ErrMainnetDisabled) {
				status = http.StatusForbidden
			}
			security.WriteJSONError(w, status, "NETWORK_NOT_ALLOWED", err.Error())
			return
		}
		if *body.ActiveNetwork == "mainnet" && (body.ConfirmMainnet == nil || !*body.ConfirmMainnet) {
			security.WriteJSONError(w, http.StatusForbidden, "MAINNET_CONFIRMATION_REQUIRED",
				"confirm_mainnet=true is required to switch active_network to mainnet.")
			return
		}
	}

	if err := s.repo.UpdateSettings(r.Context(), walletID, body.ActiveNetwork, body.DisplayUnit, body.AutoLockSeconds, body.ConfirmMainnet); err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAuditEvents(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	net := r.URL.Query().Get("network")
	events, err := s.repo.ListAuditEvents(r.Context(), walletID, net, 30)
	if err != nil {
		security.WriteJSONError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, map[string]any{"events": events})
}

func (s *Server) handleRescan(w http.ResponseWriter, r *http.Request) {
	walletID, ok := parseWalletUUID(w, r)
	if !ok {
		return
	}
	if s.cfg.Network != "regtest" {
		security.WriteJSONError(w, http.StatusForbidden, "RESCAN_RESTRICTED", "Full rescan trigger via HTTP is limited to Regtest.")
		return
	}
	_ = s.repo.NotifyWalletEvent(r.Context(), map[string]any{
		"event":     "wallet.rescan.requested",
		"network":   s.cfg.Network,
		"wallet_id": walletID.String(),
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"data":      map[string]any{},
	})
	security.WriteJSON(w, http.StatusAccepted, map[string]any{"ok": true})
}

func (s *Server) handleRegtestFaucet(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Address    string `json:"address"`
		AmountBTC  string `json:"amount_btc"`
		MineBlocks int    `json:"mine_blocks"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON.")
		return
	}
	if err := address.ValidateAddressForNetwork(body.Address, "regtest"); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_REGTEST_ADDRESS", err.Error())
		return
	}
	if body.AmountBTC == "" {
		body.AmountBTC = "0.5"
	}
	if body.MineBlocks <= 0 {
		body.MineBlocks = 1
	}

	minerAddr, err := s.rpc.EnsureRegtestMinerWallet(r.Context(), s.cfg.RegtestMinerWallet)
	if err != nil {
		security.WriteJSONError(w, http.StatusBadGateway, "REGTEST_MINER_ERROR", err.Error())
		return
	}
	txid, err := s.rpc.SendToAddress(r.Context(), s.cfg.RegtestMinerWallet, body.Address, body.AmountBTC)
	if err != nil {
		security.WriteJSONError(w, http.StatusBadGateway, "REGTEST_SEND_ERROR", err.Error())
		return
	}
	hashes, err := s.rpc.GenerateToAddress(r.Context(), body.MineBlocks, minerAddr)
	if err != nil {
		security.WriteJSONError(w, http.StatusBadGateway, "REGTEST_MINE_ERROR", err.Error())
		return
	}

	security.WriteJSON(w, http.StatusOK, map[string]any{
		"txid":         txid,
		"mined_blocks": len(hashes),
		"block_hashes": hashes,
	})
}

func (s *Server) handleRegtestMine(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Blocks  int    `json:"blocks"`
		Address string `json:"address"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON.")
		return
	}
	if body.Blocks <= 0 || body.Blocks > 200 {
		body.Blocks = 1
	}
	targetAddr := strings.TrimSpace(body.Address)
	if targetAddr == "" {
		minerAddr, err := s.rpc.EnsureRegtestMinerWallet(r.Context(), s.cfg.RegtestMinerWallet)
		if err != nil {
			security.WriteJSONError(w, http.StatusBadGateway, "REGTEST_MINER_ERROR", err.Error())
			return
		}
		targetAddr = minerAddr
	} else if err := address.ValidateAddressForNetwork(targetAddr, "regtest"); err != nil {
		security.WriteJSONError(w, http.StatusBadRequest, "INVALID_REGTEST_ADDRESS", err.Error())
		return
	}

	hashes, err := s.rpc.GenerateToAddress(r.Context(), body.Blocks, targetAddr)
	if err != nil {
		security.WriteJSONError(w, http.StatusBadGateway, "REGTEST_MINE_ERROR", err.Error())
		return
	}
	security.WriteJSON(w, http.StatusOK, map[string]any{"block_hashes": hashes})
}
