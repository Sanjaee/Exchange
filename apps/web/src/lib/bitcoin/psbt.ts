import { hex, base64 } from '@scure/base';
import { Transaction, bip32Path } from '@scure/btc-signer';
import { validateBitcoinAddress } from './address.ts';
import { derivePrivateLeafFromSeed, zeroBytes } from './derivation.ts';
import {
	type AddressChain,
	type BitcoinNetwork,
	getBip84AddressPath,
	getNetworkConfig
} from './networks.ts';

export const DUST_THRESHOLD_SATS = 546n;
export const P2WPKH_OVERHEAD_VBYTES = 11;
export const P2WPKH_INPUT_VBYTES = 68;
export const P2WPKH_OUTPUT_VBYTES = 31;
export const RBF_OPT_IN_SEQUENCE = 0xfffffffd;

export interface SpendableUtxo {
	txid: string;
	vout: number;
	valueSats: bigint;
	address: string;
	chain: AddressChain;
	derivationIndex: number;
	scriptPubKeyHex: string;
	publicKeyHex?: string;
	isConfirmed: boolean;
	isLocked: boolean;
	isSpent: boolean;
}

export interface CoinSelectionInput {
	utxos: SpendableUtxo[];
	recipientAddress: string;
	amountSats: bigint;
	feeRateSatVb: number;
	changeAddress: string;
	changeIndex: number;
	network: BitcoinNetwork;
	isMaxSweep?: boolean;
	selectedOutpoints?: string[];
	allowUnconfirmed?: boolean;
}

export interface CoinSelectionPlan {
	network: BitcoinNetwork;
	selectedUtxos: SpendableUtxo[];
	recipientAddress: string;
	sendAmountSats: bigint;
	changeAddress: string | null;
	changeIndex: number | null;
	changeAmountSats: bigint;
	feeSats: bigint;
	feeRateSatVb: number;
	estimatedVsize: number;
	totalInputSats: bigint;
	dustAbsorbedSats: bigint;
}

export interface BuiltPsbtResult {
	psbtBytes: Uint8Array;
	psbtBase64: string;
	txidPreview: string;
	plan: CoinSelectionPlan;
}

export function outpointKey(txid: string, vout: number): string {
	return `${txid}:${vout}`;
}

export function estimateP2wpkhVsize(inputCount: number, outputCount: number): number {
	return (
		P2WPKH_OVERHEAD_VBYTES + inputCount * P2WPKH_INPUT_VBYTES + outputCount * P2WPKH_OUTPUT_VBYTES
	);
}

/**
 * Selects confirmed, unlocked UTXOs and computes exact fees, change outputs, and dust absorption.
 */
export function selectCoins(input: CoinSelectionInput): CoinSelectionPlan {
	const addrCheck = validateBitcoinAddress(input.recipientAddress, input.network);
	if (!addrCheck.valid) {
		throw new Error(addrCheck.error ?? 'Invalid recipient address.');
	}
	const changeCheck = validateBitcoinAddress(input.changeAddress, input.network);
	if (!changeCheck.valid) {
		throw new Error(changeCheck.error ?? 'Invalid change address.');
	}

	if (!Number.isFinite(input.feeRateSatVb) || input.feeRateSatVb < 1) {
		throw new Error('Fee rate must be at least 1 sat/vB.');
	}

	const feeRateInt = BigInt(Math.ceil(input.feeRateSatVb));
	const eligible = input.utxos.filter((u) => {
		if (u.isSpent || u.isLocked) return false;
		if (!input.allowUnconfirmed && !u.isConfirmed) return false;
		if (input.selectedOutpoints && input.selectedOutpoints.length > 0) {
			return input.selectedOutpoints.includes(outpointKey(u.txid, u.vout));
		}
		return true;
	});

	if (eligible.length === 0) {
		throw new Error('No spendable unlocked UTXOs available on this network.');
	}

	// Sort largest-first for deterministic minimal-input coin selection when auto-selecting.
	const candidates = [...eligible].sort((a, b) =>
		a.valueSats > b.valueSats ? -1 : a.valueSats < b.valueSats ? 1 : 0
	);

	if (input.isMaxSweep) {
		const totalInputSats = candidates.reduce((acc, u) => acc + u.valueSats, 0n);
		const vsize = estimateP2wpkhVsize(candidates.length, 1);
		const feeSats = BigInt(vsize) * feeRateInt;
		const sendAmountSats = totalInputSats - feeSats;
		if (sendAmountSats < DUST_THRESHOLD_SATS) {
			throw new Error(
				`Total spendable balance (${totalInputSats} sats) cannot cover fee (${feeSats} sats) above dust limit.`
			);
		}
		return {
			network: input.network,
			selectedUtxos: candidates,
			recipientAddress: addrCheck.address,
			sendAmountSats,
			changeAddress: null,
			changeIndex: null,
			changeAmountSats: 0n,
			feeSats,
			feeRateSatVb: Number(feeRateInt),
			estimatedVsize: vsize,
			totalInputSats,
			dustAbsorbedSats: 0n
		};
	}

	if (input.amountSats < DUST_THRESHOLD_SATS) {
		throw new Error(`Send amount must be at least ${DUST_THRESHOLD_SATS} sats (dust threshold).`);
	}

	const chosen: SpendableUtxo[] = [];
	let accumulated = 0n;

	for (const utxo of candidates) {
		chosen.push(utxo);
		accumulated += utxo.valueSats;

		const feeWithChange = BigInt(estimateP2wpkhVsize(chosen.length, 2)) * feeRateInt;
		const leftoverWithChange = accumulated - input.amountSats - feeWithChange;

		if (leftoverWithChange >= DUST_THRESHOLD_SATS) {
			return {
				network: input.network,
				selectedUtxos: chosen,
				recipientAddress: addrCheck.address,
				sendAmountSats: input.amountSats,
				changeAddress: changeCheck.address,
				changeIndex: input.changeIndex,
				changeAmountSats: leftoverWithChange,
				feeSats: feeWithChange,
				feeRateSatVb: Number(feeRateInt),
				estimatedVsize: estimateP2wpkhVsize(chosen.length, 2),
				totalInputSats: accumulated,
				dustAbsorbedSats: 0n
			};
		}

		const feeWithoutChange = BigInt(estimateP2wpkhVsize(chosen.length, 1)) * feeRateInt;
		const leftoverNoChange = accumulated - input.amountSats - feeWithoutChange;
		if (leftoverNoChange >= 0n) {
			// Change would be below dust threshold: absorb leftover safely into miner fee.
			return {
				network: input.network,
				selectedUtxos: chosen,
				recipientAddress: addrCheck.address,
				sendAmountSats: input.amountSats,
				changeAddress: null,
				changeIndex: null,
				changeAmountSats: 0n,
				feeSats: feeWithoutChange + leftoverNoChange,
				feeRateSatVb: Number(feeRateInt),
				estimatedVsize: estimateP2wpkhVsize(chosen.length, 1),
				totalInputSats: accumulated,
				dustAbsorbedSats: leftoverNoChange
			};
		}
	}

	const neededMinFee = BigInt(estimateP2wpkhVsize(chosen.length, 1)) * feeRateInt;
	throw new Error(
		`Insufficient spendable funds. Available ${accumulated} sats, need at least ${input.amountSats + neededMinFee} sats including fee.`
	);
}

/**
 * Constructs an unsigned PSBT (BIP174) with witnessUtxo, BIP32 derivation metadata, and RBF sequence.
 * Optionally accepts master seed ONLY to attach BIP32 derivation pubkeys (never signs here).
 */
export function buildUnsignedPsbt(
	plan: CoinSelectionPlan,
	seed?: Uint8Array,
	accountIndex = 0
): BuiltPsbtResult {
	const tx = new Transaction({ version: 2, lockTime: 0 });
	const networkCfg = validateBitcoinAddress(plan.recipientAddress, plan.network);
	if (!networkCfg.valid) {
		throw new Error(networkCfg.error ?? 'Recipient address failed network validation.');
	}

	for (const utxo of plan.selectedUtxos) {
		const path = getBip84AddressPath(plan.network, utxo.chain, utxo.derivationIndex, accountIndex);
		let bip32Derivation: [Uint8Array, { fingerprint: number; path: number[] }][] | undefined;

		if (seed) {
			const leaf = derivePrivateLeafFromSeed(
				seed,
				plan.network,
				utxo.chain,
				utxo.derivationIndex,
				accountIndex
			);
			try {
				bip32Derivation = [
					[
						leaf.publicKey,
						{
							fingerprint: leaf.fingerprintNumber,
							path: bip32Path(path)
						}
					]
				];
			} finally {
				zeroBytes(leaf.privateKey);
			}
		}

		tx.addInput({
			txid: utxo.txid,
			index: utxo.vout,
			sequence: RBF_OPT_IN_SEQUENCE,
			witnessUtxo: {
				amount: utxo.valueSats,
				script: hex.decode(utxo.scriptPubKeyHex)
			},
			bip32Derivation
		});
	}

	const signerNet = getSignerNetwork(plan.network);
	tx.addOutputAddress(plan.recipientAddress, plan.sendAmountSats, signerNet);

	if (plan.changeAddress && plan.changeAmountSats >= DUST_THRESHOLD_SATS) {
		tx.addOutputAddress(plan.changeAddress, plan.changeAmountSats, signerNet);
	}

	const psbtBytes = tx.toPSBT();
	return {
		psbtBytes,
		psbtBase64: base64.encode(psbtBytes),
		txidPreview: tx.id,
		plan
	};
}

function getSignerNetwork(network: BitcoinNetwork) {
	return getNetworkConfig(network).signerNetwork;
}
