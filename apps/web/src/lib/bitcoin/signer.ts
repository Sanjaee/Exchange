import { hex } from '@scure/base';
import { Transaction } from '@scure/btc-signer';
import { deriveBip84AddressFromPubkey } from './address.ts';
import { derivePrivateLeafFromSeed, zeroBytes } from './derivation.ts';
import { type AddressChain, type BitcoinNetwork, getNetworkConfig } from './networks.ts';

export interface SigningInputRef {
	chain: AddressChain;
	derivationIndex: number;
}

export interface SignPsbtParams {
	psbtBytes: Uint8Array;
	seed: Uint8Array;
	network: BitcoinNetwork;
	inputRefs: SigningInputRef[];
	expectedRecipient: {
		address: string;
		amountSats: bigint;
	};
	expectedChange?: {
		address: string;
		index: number;
		amountSats: bigint;
	} | null;
	maxFeeSats?: bigint;
	accountIndex?: number;
}

export interface SignedTransactionResult {
	signedTxHex: string;
	txid: string;
	vsize: number;
	weight: number;
	feeSats: bigint;
}

/**
 * Verifies PSBT outputs, re-derives change ownership locally, signs each SegWit input,
 * wipes ephemeral private keys, finalizes, and extracts raw transaction hex.
 */
export function signAndFinalizePsbt(params: SignPsbtParams): SignedTransactionResult {
	const accountIndex = params.accountIndex ?? 0;
	const signerNet = getNetworkConfig(params.network).signerNetwork;
	const tx = Transaction.fromPSBT(params.psbtBytes);

	if (tx.inputsLength === 0) {
		throw new Error('Cannot sign a transaction with zero inputs.');
	}
	if (tx.inputsLength !== params.inputRefs.length) {
		throw new Error('Input derivation metadata count does not match PSBT inputs.');
	}

	// 1. Verify recipient output matches user-reviewed amount & address on active network.
	const out0Addr = tx.getOutputAddress(0, signerNet);
	const out0 = tx.getOutput(0);
	if (
		out0Addr !== params.expectedRecipient.address ||
		out0.amount !== params.expectedRecipient.amountSats
	) {
		throw new Error('PSBT recipient output does not match reviewed transaction details.');
	}

	// 2. Verify optional change output belongs to THIS wallet's locally derived internal key.
	if (params.expectedChange) {
		if (tx.outputsLength < 2) {
			throw new Error('Expected change output missing from PSBT.');
		}
		const changeAddr = tx.getOutputAddress(1, signerNet);
		const out1 = tx.getOutput(1);
		if (
			changeAddr !== params.expectedChange.address ||
			out1.amount !== params.expectedChange.amountSats
		) {
			throw new Error('PSBT change output mismatch.');
		}

		const localChangeLeaf = derivePrivateLeafFromSeed(
			params.seed,
			params.network,
			'internal',
			params.expectedChange.index,
			accountIndex
		);
		try {
			const expectedLocalChange = deriveBip84AddressFromPubkey(
				localChangeLeaf.publicKey,
				params.network,
				'internal',
				params.expectedChange.index,
				accountIndex
			);
			if (expectedLocalChange.address !== params.expectedChange.address) {
				throw new Error('Refusing to sign: change address is not owned by local wallet seed.');
			}
		} finally {
			zeroBytes(localChangeLeaf.privateKey);
		}
	} else if (tx.outputsLength > 1) {
		throw new Error('Unexpected extra output present in PSBT.');
	}

	// 3. Fee sanity guard.
	const feeSats = tx.fee;
	if (feeSats <= 0n) {
		throw new Error('Transaction fee must be greater than zero.');
	}
	if (params.maxFeeSats !== undefined && feeSats > params.maxFeeSats) {
		throw new Error(
			`Transaction fee (${feeSats} sats) exceeds safety ceiling (${params.maxFeeSats} sats).`
		);
	}

	// 4. Sign each input with an ephemeral leaf private key and wipe immediately after signing.
	for (let i = 0; i < tx.inputsLength; i++) {
		const ref = params.inputRefs[i];
		if (!ref) {
			throw new Error(`Missing input derivation metadata for input #${i}.`);
		}
		const leaf = derivePrivateLeafFromSeed(
			params.seed,
			params.network,
			ref.chain,
			ref.derivationIndex,
			accountIndex
		);
		try {
			const signed = tx.signIdx(leaf.privateKey, i);
			if (!signed) {
				throw new Error(`Failed to sign input #${i} (${ref.chain}/${ref.derivationIndex}).`);
			}
		} finally {
			zeroBytes(leaf.privateKey);
		}
	}

	// 5. Finalize & extract raw bytes, then round-trip parse to verify witness completeness.
	tx.finalize();
	const rawBytes = tx.extract();
	const verifiedTx = Transaction.fromRaw(rawBytes);
	if (!verifiedTx.hasWitnesses) {
		throw new Error('Finalized transaction is missing SegWit witness data.');
	}

	return {
		signedTxHex: hex.encode(rawBytes),
		txid: verifiedTx.id,
		vsize: verifiedTx.vsize,
		weight: verifiedTx.weight,
		feeSats
	};
}
