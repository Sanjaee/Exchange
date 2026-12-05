package websocket

import (
	"testing"
)

func TestHubBroadcastFiltersByNetworkAndWallet(t *testing.T) {
	hub := NewHub("http://localhost:8080")

	subRegA := &clientSub{network: "regtest", walletID: "wallet-a", send: make(chan []byte, 4)}
	subRegB := &clientSub{network: "regtest", walletID: "wallet-b", send: make(chan []byte, 4)}
	subSigA := &clientSub{network: "signet", walletID: "wallet-a", send: make(chan []byte, 4)}

	hub.mu.Lock()
	hub.clients[subRegA] = struct{}{}
	hub.clients[subRegB] = struct{}{}
	hub.clients[subSigA] = struct{}{}
	hub.mu.Unlock()

	hub.Broadcast(EventEnvelope{
		Event:    "wallet.balance.updated",
		Network:  "regtest",
		WalletID: "wallet-a",
		Data:     map[string]any{"total_sats": 1000},
	})

	if len(subRegA.send) != 1 {
		t.Fatalf("expected subRegA to receive 1 event, got %d", len(subRegA.send))
	}
	if len(subRegB.send) != 0 {
		t.Fatalf("expected subRegB to receive 0 events, got %d", len(subRegB.send))
	}
	if len(subSigA.send) != 0 {
		t.Fatalf("expected subSigA to receive 0 cross-network events, got %d", len(subSigA.send))
	}
}
