package address

import (
	"encoding/hex"
	"testing"

	"github.com/btcsuite/btcd/btcutil/v2/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg/v2"
)

// BIP39 seed for "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about" (no passphrase).
const bip39AbandonSeedHex = "5eb00bbddcf069084889a8ab9155568165f5c453ccb85e70811aaed6f6da5fc19a5ac40b389cd370d086206dec8aa6c43daea6690f20ad3d8d48b2d2ce9e38e4"

func deriveTestAccountXpub(t *testing.T, params *chaincfg.Params, coinType uint32) (string, string) {
	t.Helper()
	seed, err := hex.DecodeString(bip39AbandonSeedHex)
	if err != nil {
		t.Fatalf("decode seed: %v", err)
	}
	master, err := hdkeychain.NewMaster(seed, params)
	if err != nil {
		t.Fatalf("new master: %v", err)
	}
	fpHex := hex.EncodeToString([]byte{
		byte(master.ParentFingerprint()), // unused; derive fingerprint from pubkey hash below
	})
	_ = fpHex

	purpose, err := master.Derive(hdkeychain.HardenedKeyStart + 84)
	if err != nil {
		t.Fatal(err)
	}
	coin, err := purpose.Derive(hdkeychain.HardenedKeyStart + coinType)
	if err != nil {
		t.Fatal(err)
	}
	acct, err := coin.Derive(hdkeychain.HardenedKeyStart + 0)
	if err != nil {
		t.Fatal(err)
	}
	pubAcct, err := acct.Neuter()
	if err != nil {
		t.Fatal(err)
	}
	return pubAcct.String(), acct.String()
}

func TestBIP84DerivationMatchesStandardVectors(t *testing.T) {
	mainnetXpub, mainnetXpriv := deriveTestAccountXpub(t, &chaincfg.MainNetParams, 0)
	regtestTpub, regtestTpriv := deriveTestAccountXpub(t, &chaincfg.RegressionNetParams, 1)

	recv0, err := DeriveBIP84Address(mainnetXpub, "mainnet", "external", 0)
	if err != nil {
		t.Fatalf("derive mainnet external/0: %v", err)
	}
	if recv0.Address != "bc1qcr8te4kr609gcawutmrza0j4xv80jy8z306fyu" {
		t.Fatalf("unexpected mainnet addr 0: %s", recv0.Address)
	}

	chg0, err := DeriveBIP84Address(mainnetXpub, "mainnet", "internal", 0)
	if err != nil {
		t.Fatalf("derive mainnet internal/0: %v", err)
	}
	if chg0.Address != "bc1q8c6fshw2dlwun7ekn9qwf37cu2rn755upcp6el" {
		t.Fatalf("unexpected mainnet change addr 0: %s", chg0.Address)
	}

	reg0, err := DeriveBIP84Address(regtestTpub, "regtest", "external", 0)
	if err != nil {
		t.Fatalf("derive regtest external/0: %v", err)
	}
	if reg0.Address[:5] != "bcrt1" {
		t.Fatalf("expected bcrt1 address, got %s", reg0.Address)
	}

	sig0, err := DeriveBIP84Address(regtestTpub, "signet", "external", 0)
	if err != nil {
		t.Fatalf("derive signet external/0: %v", err)
	}
	if sig0.Address[:3] != "tb1" {
		t.Fatalf("expected tb1 address, got %s", sig0.Address)
	}

	// Descriptor validation checks: valid vs private key vs wrong network
	extDesc := "wpkh([73c5da0a/84'/1'/0']" + regtestTpub + "/0/*)"
	if err := ValidateAccountDescriptor(extDesc, regtestTpub, "regtest", "external"); err != nil {
		t.Fatalf("expected valid regtest descriptor: %v", err)
	}

	if err := ValidateAccountDescriptor("wpkh([73c5da0a/84'/0'/0']"+mainnetXpriv+"/0/*)", mainnetXpriv, "mainnet", "external"); err == nil {
		t.Fatal("expected error when passing xprv")
	}
	if err := ValidateAccountDescriptor("wpkh([73c5da0a/84'/1'/0']"+regtestTpriv+"/0/*)", regtestTpriv, "regtest", "external"); err == nil {
		t.Fatal("expected error when passing tprv")
	}
	if err := ValidateAccountDescriptor(extDesc, regtestTpub, "mainnet", "external"); err == nil {
		t.Fatal("expected error on cross-network xpub")
	}

	// Cross-network address validation
	if err := ValidateAddressForNetwork(recv0.Address, "regtest"); err == nil {
		t.Fatal("expected cross-network validation error for mainnet address on regtest")
	}
	if err := ValidateAddressForNetwork(reg0.Address, "regtest"); err != nil {
		t.Fatalf("expected valid regtest address: %v", err)
	}
}
