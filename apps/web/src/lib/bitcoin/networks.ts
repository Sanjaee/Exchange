import { NETWORK, TEST_NETWORK } from '@scure/btc-signer';
import type { Versions } from '@scure/bip32';

export type BtcSignerNetwork = typeof NETWORK;
export type BitcoinNetwork = 'regtest' | 'signet' | 'mainnet';
export type AddressChain = 'external' | 'internal';

export interface NetworkConfig {
	id: BitcoinNetwork;
	label: string;
	subtitle: string;
	coinType: 0 | 1;
	bech32Prefix: 'bc' | 'tb' | 'bcrt';
	xpubPrefix: 'xpub' | 'tpub';
	signerNetwork: BtcSignerNetwork;
	bip32Versions: Versions;
	defaultConfirmationsRequired: number;
	isPublic: boolean;
}

export const REGTEST_SIGNER_NETWORK: BtcSignerNetwork = {
	bech32: 'bcrt',
	pubKeyHash: 0x6f,
	scriptHash: 0xc4,
	wif: 0xef
};

const MAINNET_BIP32: Versions = {
	public: 0x0488b21e,
	private: 0x0488ade4
};

const TESTNET_BIP32: Versions = {
	public: 0x043587cf,
	private: 0x04358394
};

export const NETWORK_CONFIGS: Record<BitcoinNetwork, NetworkConfig> = {
	regtest: {
		id: 'regtest',
		label: 'Regtest',
		subtitle: 'Local blockchain',
		coinType: 1,
		bech32Prefix: 'bcrt',
		xpubPrefix: 'tpub',
		signerNetwork: REGTEST_SIGNER_NETWORK,
		bip32Versions: TESTNET_BIP32,
		defaultConfirmationsRequired: 1,
		isPublic: false
	},
	signet: {
		id: 'signet',
		label: 'Signet',
		subtitle: 'Public testing network',
		coinType: 1,
		bech32Prefix: 'tb',
		xpubPrefix: 'tpub',
		signerNetwork: TEST_NETWORK,
		bip32Versions: TESTNET_BIP32,
		defaultConfirmationsRequired: 1,
		isPublic: true
	},
	mainnet: {
		id: 'mainnet',
		label: 'Mainnet',
		subtitle: 'Real Bitcoin network',
		coinType: 0,
		bech32Prefix: 'bc',
		xpubPrefix: 'xpub',
		signerNetwork: NETWORK,
		bip32Versions: MAINNET_BIP32,
		defaultConfirmationsRequired: 6,
		isPublic: true
	}
};

export const DEFAULT_NETWORK: BitcoinNetwork = 'regtest';

export function getNetworkConfig(network: BitcoinNetwork): NetworkConfig {
	return NETWORK_CONFIGS[network];
}

export function getBip84AccountPath(network: BitcoinNetwork, accountIndex = 0): string {
	const { coinType } = getNetworkConfig(network);
	return `m/84'/${coinType}'/${accountIndex}'`;
}

export function getBip84AddressPath(
	network: BitcoinNetwork,
	chain: AddressChain,
	index: number,
	accountIndex = 0
): string {
	const chainNum = chain === 'external' ? 0 : 1;
	return `${getBip84AccountPath(network, accountIndex)}/${chainNum}/${index}`;
}

export function getExplorerTxUrl(network: BitcoinNetwork, txid: string): string | null {
	if (network === 'mainnet') {
		return `https://mempool.space/tx/${txid}`;
	}
	if (network === 'signet') {
		return `https://mempool.space/signet/tx/${txid}`;
	}
	return null;
}

export function getExplorerAddressUrl(network: BitcoinNetwork, address: string): string | null {
	if (network === 'mainnet') {
		return `https://mempool.space/address/${address}`;
	}
	if (network === 'signet') {
		return `https://mempool.space/signet/address/${address}`;
	}
	return null;
}
