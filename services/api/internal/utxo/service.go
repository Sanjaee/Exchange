package utxo

import (
	"context"
	"time"

	"btc-wallet/api/internal/repository"

	"github.com/google/uuid"
)

type Service struct {
	repo *repository.Repository
}

func NewService(repo *repository.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetBalance(ctx context.Context, walletID uuid.UUID, network string) (repository.BalanceSummary, error) {
	return s.repo.GetBalance(ctx, walletID, network)
}

func (s *Service) ListUTXOs(ctx context.Context, walletID uuid.UUID, network string, includeSpent bool) ([]repository.UTXOView, error) {
	return s.repo.ListUTXOs(ctx, walletID, network, includeSpent)
}

func (s *Service) SetLock(ctx context.Context, walletID uuid.UUID, network, txid string, vout int, locked bool) error {
	if err := s.repo.SetUTXOLock(ctx, walletID, network, txid, vout, locked); err != nil {
		return err
	}
	bal, err := s.repo.GetBalance(ctx, walletID, network)
	if err == nil {
		_ = s.repo.NotifyWalletEvent(ctx, map[string]any{
			"event":     "wallet.balance.updated",
			"network":   network,
			"wallet_id": walletID.String(),
			"timestamp": time.Now().UTC().Format(time.RFC3339),
			"data": map[string]any{
				"total_sats":     bal.TotalSats,
				"available_sats": bal.AvailableSats,
				"pending_sats":   bal.PendingSats,
				"locked_sats":    bal.LockedSats,
			},
		})
	}
	return nil
}
