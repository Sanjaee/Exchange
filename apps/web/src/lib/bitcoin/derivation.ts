import { HDKey } from '@scure/bip32';
import {
	type AddressChain,
	type BitcoinNetwork,
	getBip84AccountPath,
	getBip84AddressPath,
	getNetworkConfig
} from './networks.ts';

export interface AccountPublicMetadata {
	network: BitcoinNetwork;
	fingerprint: string;
	accountIndex: number;
	accountPath: string;
	accountXpub: string;
	externalDescriptor: string;
	internalDescriptor: string;
}

export interface DerivedPrivateLeaf {
	privateKey: Uint8Array;
	publicKey: Uint8Array;
	fingerprintNumber: number;
	fingerprintHex: string;
	path: string;
}

export function formatFingerprintHex(fingerprintNumber: number): string {
	return (fingerprintNumber >>> 0).toString(16).padStart(8, '0');
}

export function zeroBytes(buffer: Uint8Array | null | undefined): void {
	if (buffer) {
		buffer.fill(0);
	}
}

/**
 * Derives strictly public BIP84 account metadata & descriptors from a master seed.
 * Private keys are immediately wiped before returning.
 */
export function deriveAccountFromSeed(
	seed: Uint8Array,
	network: BitcoinNetwork,
	accountIndex = 0
): AccountPublicMetadata {
	const config = getNetworkConfig(network);
	const root = HDKey.fromMasterSeed(seed, config.bip32Versions);
	const accountPath = getBip84AccountPath(network, accountIndex);
	const accountNode = root.derive(accountPath);

	try {
		const fingerprint = formatFingerprintHex(root.fingerprint);
		const accountXpub = accountNode.publicExtendedKey;
		const origin = `${fingerprint}/84'/${config.coinType}'/${accountIndex}'`;

		return {
			network,
			fingerprint,
			accountIndex,
			accountPath,
			accountXpub,
			externalDescriptor: `wpkh([${origin}]${accountXpub}/0/*)`,
			internalDescriptor: `wpkh([${origin}]${accountXpub}/1/*)`
		};
	} finally {
		accountNode.wipePrivateData();
		root.wipePrivateData();
	}
}

/**
 * Derives a child compressed public key from a watch-only account xpub/tpub.
 */
export function derivePublicKeyFromXpub(
	accountXpub: string,
	network: BitcoinNetwork,
	chain: AddressChain,
	index: number
): Uint8Array {
	if (!Number.isInteger(index) || index < 0) {
		throw new Error(`Invalid derivation index: ${index}`);
	}
	const config = getNetworkConfig(network);
	const accountNode = HDKey.fromExtendedKey(accountXpub, config.bip32Versions);
	const chainIndex = chain === 'external' ? 0 : 1;
	const child = accountNode.deriveChild(chainIndex).deriveChild(index);
	if (!child.publicKey) {
		throw new Error('Failed to derive compressed public key from account xpub.');
	}
	return child.publicKey;
}

/**
 * Derives a leaf private key solely for immediate local PSBT signing.
 * Caller MUST invoke `zeroBytes(leaf.privateKey)` in a `finally` block.
 */
export function derivePrivateLeafFromSeed(
	seed: Uint8Array,
	network: BitcoinNetwork,
	chain: AddressChain,
	index: number,
	accountIndex = 0
): DerivedPrivateLeaf {
	if (!Number.isInteger(index) || index < 0) {
		throw new Error(`Invalid derivation index: ${index}`);
	}
	const config = getNetworkConfig(network);
	const root = HDKey.fromMasterSeed(seed, config.bip32Versions);
	const path = getBip84AddressPath(network, chain, index, accountIndex);
	const child = root.derive(path);

	try {
		if (!child.privateKey || !child.publicKey) {
			throw new Error(`Unable to derive private key at ${path}`);
		}
		return {
			privateKey: new Uint8Array(child.privateKey),
			publicKey: new Uint8Array(child.publicKey),
			fingerprintNumber: root.fingerprint >>> 0,
			fingerprintHex: formatFingerprintHex(root.fingerprint),
			path
		};
	} finally {
		child.wipePrivateData();
		root.wipePrivateData();
	}
}
