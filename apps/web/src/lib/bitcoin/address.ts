import { hex } from '@scure/base';
import { Address, p2wpkh } from '@scure/btc-signer';
import { derivePublicKeyFromXpub } from './derivation.ts';
import {
	type AddressChain,
	type BitcoinNetwork,
	NETWORK_CONFIGS,
	getBip84AddressPath,
	getNetworkConfig
} from './networks.ts';

export interface DerivedAddressInfo {
	network: BitcoinNetwork;
	chain: AddressChain;
	index: number;
	path: string;
	address: string;
	scriptPubKeyHex: string;
	publicKeyHex: string;
}

export interface AddressValidationResult {
	valid: boolean;
	address: string;
	detectedNetwork?: BitcoinNetwork;
	scriptType?: string;
	error?: string;
}

export interface ParsedBitcoinUri {
	address: string;
	amountBtc?: string;
	label?: string;
}

export function deriveBip84AddressFromPubkey(
	publicKey: Uint8Array,
	network: BitcoinNetwork,
	chain: AddressChain,
	index: number,
	accountIndex = 0
): DerivedAddressInfo {
	const config = getNetworkConfig(network);
	const payment = p2wpkh(publicKey, config.signerNetwork);

	return {
		network,
		chain,
		index,
		path: getBip84AddressPath(network, chain, index, accountIndex),
		address: payment.address,
		scriptPubKeyHex: hex.encode(payment.script),
		publicKeyHex: hex.encode(publicKey)
	};
}

export function deriveBip84Address(
	accountXpub: string,
	network: BitcoinNetwork,
	chain: AddressChain,
	index: number,
	accountIndex = 0
): DerivedAddressInfo {
	const pubkey = derivePublicKeyFromXpub(accountXpub, network, chain, index);
	return deriveBip84AddressFromPubkey(pubkey, network, chain, index, accountIndex);
}

/**
 * Validates a Bitcoin address strictly against the expected network and rejects cross-network addresses.
 */
export function validateBitcoinAddress(
	rawAddress: string,
	expectedNetwork: BitcoinNetwork
): AddressValidationResult {
	const address = rawAddress.trim();
	if (!address) {
		return { valid: false, address, error: 'Recipient Bitcoin address is required.' };
	}

	const expectedCfg = getNetworkConfig(expectedNetwork);
	try {
		const decoded = Address(expectedCfg.signerNetwork).decode(address);
		return {
			valid: true,
			address,
			detectedNetwork: expectedNetwork,
			scriptType: decoded.type
		};
	} catch {
		// Check if the address is valid on another Bitcoin network to surface a clear cross-network warning.
		for (const net of Object.keys(NETWORK_CONFIGS) as BitcoinNetwork[]) {
			if (net === expectedNetwork) continue;
			try {
				const otherCfg = NETWORK_CONFIGS[net];
				const decodedOther = Address(otherCfg.signerNetwork).decode(address);
				return {
					valid: false,
					address,
					detectedNetwork: net,
					scriptType: decodedOther.type,
					error: `Cross-network address rejected: this address belongs to ${otherCfg.label}, not ${expectedCfg.label}.`
				};
			} catch {
				// Continue probing other networks
			}
		}

		return {
			valid: false,
			address,
			error: `Invalid Bitcoin address for ${expectedCfg.label} (expected ${expectedCfg.bech32Prefix}1... Native SegWit or standard format).`
		};
	}
}

/**
 * Parses a plain address or BIP21 `bitcoin:<address>?amount=...` QR string.
 */
export function parseBitcoinQrPayload(raw: string): ParsedBitcoinUri {
	const trimmed = raw.trim();
	if (!trimmed.toLowerCase().startsWith('bitcoin:')) {
		return { address: trimmed };
	}

	const withoutScheme = trimmed.slice('bitcoin:'.length);
	const [addrPart, queryPart] = withoutScheme.split('?');
	const params = new URLSearchParams(queryPart ?? '');
	const amountBtc = params.get('amount') ?? undefined;
	const label = params.get('label') ?? undefined;

	return {
		address: addrPart.trim(),
		amountBtc,
		label
	};
}
