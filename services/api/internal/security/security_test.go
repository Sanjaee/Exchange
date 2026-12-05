package security

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRejectSecretsMiddleware(t *testing.T) {
	okHandler := RejectSecretsMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	cases := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{
			name:       "allows watch-only xpub descriptor",
			body:       `{"label":"Main","network":"regtest","account_xpub":"tpubDC8msFZM...","external_descriptor":"wpkh([73c5da0a/84'/1'/0']tpubDC8msFZM.../0/*)"}`,
			wantStatus: http.StatusOK,
		},
		{
			name:       "allows signed raw tx hex",
			body:       `{"wallet_id":"11111111-1111-1111-1111-111111111111","network":"regtest","raw_tx_hex":"020000000001"}`,
			wantStatus: http.StatusOK,
		},
		{
			name:       "blocks mnemonic key",
			body:       `{"mnemonic":"abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "blocks tprv extended private key value",
			body:       `{"descriptor":"tprv8ZgxMBicQKsPd7Uf69XL1XwhmjHopUGep8GuEiJDZmbQz6o58LninorQA"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "blocks 12-word phrase in arbitrary field",
			body:       `{"label":"abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"}`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/wallets", bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			okHandler.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("got status %d, want %d (body=%s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestValidateNetworkMainnetGate(t *testing.T) {
	if err := ValidateNetwork("regtest", false); err != nil {
		t.Fatalf("expected regtest valid: %v", err)
	}
	if err := ValidateNetwork("mainnet", false); err == nil {
		t.Fatal("expected mainnet rejected when disabled")
	}
	if err := ValidateNetwork("mainnet", true); err != nil {
		t.Fatalf("expected mainnet allowed when explicitly enabled: %v", err)
	}
	if err := ValidateNetwork("invalidnet", true); err == nil {
		t.Fatal("expected invalid network error")
	}
}
