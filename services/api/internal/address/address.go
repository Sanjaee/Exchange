package address

import (
	"fmt"
	"regexp"
	"strings"

	btcaddr "github.com/btcsuite/btcd/address/v2"
	"github.com/btcsuite/btcd/btcutil/v2/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg/v2"
	"github.com/btcsuite/btcd/txscript/v2"
)

type DerivedAddress struct {
	Network         string
	Chain           string
	Index           uint32
	Path            string
	Address         string
	ScriptPubKey    []byte
	CompressedPubKey []byte
}

var descriptorRegex = regexp.MustCompile(`^wpkh\(\[([0-9a-fA-F]{8})/84'/([01])'/0'\]([xt]pub[1-9A-HJ-NP-Za-km-z]+)/(0|1)/\*\)(?:#[0-9a-z]{8})?$`)

func NetworkParams(network string) (*chaincfg.Params, uint32, error) {
	switch network {
	case "mainnet":
		return &chaincfg.MainNetParams, 0, nil
	case "signet":
		return &chaincfg.SigNetParams, 1, nil
	case "regtest":
		return &chaincfg.RegressionNetParams, 1, nil
	default:
		return nil, 0, fmt.Errorf("unsupported network: %s", network)
	}
}

// ValidateAccountDescriptor verifies a watch-only BIP84 descriptor and ensures no private key is present.
func ValidateAccountDescriptor(descriptor, accountXpub, network, expectedChain string) error {
	params, expectedCoin, err := NetworkParams(network)
	if err != nil {
		return err
	}

	extKey, err := hdkeychain.NewKeyFromString(strings.TrimSpace(accountXpub))
	if err != nil {
		return fmt.Errorf("invalid account extended public key: %w", err)
	}
	if extKey.IsPrivate() {
		return fmt.Errorf("custody violation: private extended keys are forbidden")
	}
	if !extKey.IsForNet(params) {
		return fmt.Errorf("account xpub does not match network %s", network)
	}

	matches := descriptorRegex.FindStringSubmatch(strings.TrimSpace(descriptor))
	if matches == nil {
		return fmt.Errorf("invalid BIP84 descriptor format: expected wpkh([fp/84'/coin'/0']xpub/{0|1}/*)")
	}

	coinStr := matches[2]
	descXpub := matches[3]
	chainNum := matches[4]

	if (expectedCoin == 0 && coinStr != "0") || (expectedCoin == 1 && coinStr != "1") {
		return fmt.Errorf("descriptor coin type %s does not match network %s", coinStr, network)
	}
	if descXpub != strings.TrimSpace(accountXpub) {
		return fmt.Errorf("descriptor xpub mismatch with account_xpub")
	}
	if expectedChain == "external" && chainNum != "0" {
		return fmt.Errorf("external descriptor must use chain /0/*")
	}
	if expectedChain == "internal" && chainNum != "1" {
		return fmt.Errorf("internal descriptor must use chain /1/*")
	}

	return nil
}

// DeriveBIP84Address derives a Native SegWit P2WPKH address and scriptPubKey from a watch-only account xpub/tpub.
func DeriveBIP84Address(accountXpub, network, chain string, index uint32) (DerivedAddress, error) {
	params, coinType, err := NetworkParams(network)
	if err != nil {
		return DerivedAddress{}, err
	}

	var chainIndex uint32
	switch chain {
	case "external":
		chainIndex = 0
	case "internal":
		chainIndex = 1
	default:
		return DerivedAddress{}, fmt.Errorf("invalid chain %q", chain)
	}

	acctKey, err := hdkeychain.NewKeyFromString(strings.TrimSpace(accountXpub))
	if err != nil {
		return DerivedAddress{}, fmt.Errorf("parse account xpub: %w", err)
	}
	if acctKey.IsPrivate() {
		return DerivedAddress{}, fmt.Errorf("custody violation: private key refused")
	}
	if !acctKey.IsForNet(params) {
		return DerivedAddress{}, fmt.Errorf("xpub network mismatch for %s", network)
	}

	chainKey, err := acctKey.Derive(chainIndex)
	if err != nil {
		return DerivedAddress{}, fmt.Errorf("derive chain key: %w", err)
	}
	leafKey, err := chainKey.Derive(index)
	if err != nil {
		return DerivedAddress{}, fmt.Errorf("derive leaf key: %w", err)
	}

	ecPub, err := leafKey.ECPubKey()
	if err != nil {
		return DerivedAddress{}, fmt.Errorf("extract ec pubkey: %w", err)
	}
	pubBytes := ecPub.SerializeCompressed()
	pkhAddr, err := leafKey.Address(params)
	if err != nil {
		return DerivedAddress{}, fmt.Errorf("compute pubkey hash: %w", err)
	}

	segwitAddr, err := btcaddr.NewAddressWitnessPubKeyHash(pkhAddr.Hash160()[:], params)
	if err != nil {
		return DerivedAddress{}, fmt.Errorf("encode p2wpkh address: %w", err)
	}
	scriptPubKey, err := txscript.PayToAddrScript(segwitAddr)
	if err != nil {
		return DerivedAddress{}, fmt.Errorf("build scriptPubKey: %w", err)
	}

	return DerivedAddress{
		Network:          network,
		Chain:            chain,
		Index:            index,
		Path:             fmt.Sprintf("m/84'/%d'/0'/%d/%d", coinType, chainIndex, index),
		Address:          segwitAddr.EncodeAddress(),
		ScriptPubKey:     scriptPubKey,
		CompressedPubKey: pubBytes,
	}, nil
}

func ValidateAddressForNetwork(addrStr, network string) error {
	params, _, err := NetworkParams(network)
	if err != nil {
		return err
	}
	addr, err := btcaddr.DecodeAddress(strings.TrimSpace(addrStr), params)
	if err != nil {
		return fmt.Errorf("invalid address for %s: %w", network, err)
	}
	if !addr.IsForNet(params) {
		return fmt.Errorf("address %s is not valid on %s", addrStr, network)
	}
	return nil
}
