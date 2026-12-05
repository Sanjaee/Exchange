import { hex } from '@scure/base';
import { Transaction } from '@scure/btc-signer';
import { describe, expect, it } from 'vitest';
import { deriveBip84Address } from '../address.ts';
import { deriveAccountFromSeed } from '../derivation.ts';
import { mnemonicToMasterSeed } from '../mnemonic.ts';
import {
	DUST_THRESHOLD_SATS,
	buildUnsignedPsbt,
	selectCoins,
	type SpendableUtxo
} from '../psbt.ts';
import { signAndFinalizePsbt } from '../signer.ts';

const TEST_MNEMONIC =
	'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';

describe('psbt.ts & signer.ts', () => {
	it('builds, locally verifies change ownership, signs, and finalizes a SegWit PSBT', async () => {
		const seed = await mnemonicToMasterSeed(TEST_MNEMONIC);
		const account = deriveAccountFromSeed(seed, 'regtest', 0);
		const recv0 = deriveBip84Address(account.accountXpub, 'regtest', 'external', 0);
		const change0 = deriveBip84Address(account.accountXpub, 'regtest', 'internal', 0);
		const recipient = deriveBip84Address(account.accountXpub, 'regtest', 'external', 5).address;

		const utxos: SpendableUtxo[] = [
			{
				txid: '11'.repeat(32),
				vout: 0,
				valueSats: 200_000n,
				address: recv0.address,
				chain: 'external',
				derivationIndex: 0,
				scriptPubKeyHex: recv0.scriptPubKeyHex,
				isConfirmed: true,
				isLocked: false,
				isSpent: false
			},
			{
				txid: '22'.repeat(32),
				vout: 1,
				valueSats: 500_000n,
				address: recv0.address,
				chain: 'external',
				derivationIndex: 0,
				scriptPubKeyHex: recv0.scriptPubKeyHex,
				isConfirmed: true,
				isLocked: true, // Must be skipped!
				isSpent: false
			}
		];

		const plan = selectCoins({
			utxos,
			recipientAddress: recipient,
			amountSats: 100_000n,
			feeRateSatVb: 2,
			changeAddress: change0.address,
			changeIndex: 0,
			network: 'regtest'
		});

		expect(plan.selectedUtxos).toHaveLength(1);
		expect(plan.selectedUtxos[0]?.txid).toBe('11'.repeat(32));
		expect(plan.changeAddress).toBe(change0.address);
		expect(plan.changeAmountSats).toBeGreaterThan(DUST_THRESHOLD_SATS);

		const built = buildUnsignedPsbt(plan, seed);
		const signed = signAndFinalizePsbt({
			psbtBytes: built.psbtBytes,
			seed,
			network: 'regtest',
			inputRefs: plan.selectedUtxos.map((u) => ({
				chain: u.chain,
				derivationIndex: u.derivationIndex
			})),
			expectedRecipient: {
				address: recipient,
				amountSats: 100_000n
			},
			expectedChange: {
				address: change0.address,
				index: 0,
				amountSats: plan.changeAmountSats
			}
		});

		const parsedTx = Transaction.fromRaw(hex.decode(signed.signedTxHex));
		expect(parsedTx.hasWitnesses).toBe(true);
		expect(parsedTx.id).toBe(signed.txid);
		expect(parsedTx.outputsLength).toBe(2);
	});

	it('absorbs sub-dust change into miner fee and supports clean max sweep', async () => {
		const seed = await mnemonicToMasterSeed(TEST_MNEMONIC);
		const account = deriveAccountFromSeed(seed, 'regtest', 0);
		const recv0 = deriveBip84Address(account.accountXpub, 'regtest', 'external', 0);
		const change0 = deriveBip84Address(account.accountXpub, 'regtest', 'internal', 0);
		const recipient = deriveBip84Address(account.accountXpub, 'regtest', 'external', 3).address;

		// 1 input + 1 output = 11 + 68 + 31 = 110 vB @ 1 sat/vB = 110 sats fee.
		// With 10_500n total and 10_000n send, leftover is 390n (< 546n dust), absorbed into fee.
		const utxos: SpendableUtxo[] = [
			{
				txid: '33'.repeat(32),
				vout: 0,
				valueSats: 10_500n,
				address: recv0.address,
				chain: 'external',
				derivationIndex: 0,
				scriptPubKeyHex: recv0.scriptPubKeyHex,
				isConfirmed: true,
				isLocked: false,
				isSpent: false
			}
		];

		const dustPlan = selectCoins({
			utxos,
			recipientAddress: recipient,
			amountSats: 10_000n,
			feeRateSatVb: 1,
			changeAddress: change0.address,
			changeIndex: 0,
			network: 'regtest'
		});
		expect(dustPlan.changeAddress).toBeNull();
		expect(dustPlan.dustAbsorbedSats).toBe(390n);
		expect(dustPlan.feeSats).toBe(500n);

		const sweepPlan = selectCoins({
			utxos,
			recipientAddress: recipient,
			amountSats: 0n,
			feeRateSatVb: 2,
			changeAddress: change0.address,
			changeIndex: 0,
			network: 'regtest',
			isMaxSweep: true
		});
		expect(sweepPlan.changeAddress).toBeNull();
		expect(sweepPlan.sendAmountSats + sweepPlan.feeSats).toBe(10_500n);
	});

	it('refuses to sign if change address is tampered and not owned by local wallet', async () => {
		const seed = await mnemonicToMasterSeed(TEST_MNEMONIC);
		const account = deriveAccountFromSeed(seed, 'regtest', 0);
		const recv0 = deriveBip84Address(account.accountXpub, 'regtest', 'external', 0);
		const attackerAddr = deriveBip84Address(account.accountXpub, 'regtest', 'external', 99).address;
		const recipient = deriveBip84Address(account.accountXpub, 'regtest', 'external', 4).address;

		const plan = selectCoins({
			utxos: [
				{
					txid: '44'.repeat(32),
					vout: 0,
					valueSats: 100_000n,
					address: recv0.address,
					chain: 'external',
					derivationIndex: 0,
					scriptPubKeyHex: recv0.scriptPubKeyHex,
					isConfirmed: true,
					isLocked: false,
					isSpent: false
				}
			],
			recipientAddress: recipient,
			amountSats: 20_000n,
			feeRateSatVb: 1,
			changeAddress: attackerAddr,
			changeIndex: 0,
			network: 'regtest'
		});

		const built = buildUnsignedPsbt(plan, seed);
		expect(() =>
			signAndFinalizePsbt({
				psbtBytes: built.psbtBytes,
				seed,
				network: 'regtest',
				inputRefs: [{ chain: 'external', derivationIndex: 0 }],
				expectedRecipient: { address: recipient, amountSats: 20_000n },
				expectedChange: {
					address: attackerAddr,
					index: 0,
					amountSats: plan.changeAmountSats
				}
			})
		).toThrow(/change address is not owned/i);
	});
});
