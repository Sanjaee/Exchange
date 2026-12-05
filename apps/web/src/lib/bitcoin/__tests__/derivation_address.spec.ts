import { describe, expect, it } from 'vitest';
import { deriveBip84Address, parseBitcoinQrPayload, validateBitcoinAddress } from '../address.ts';
import { deriveAccountFromSeed } from '../derivation.ts';
import { mnemonicToMasterSeed } from '../mnemonic.ts';

const BIP84_MNEMONIC =
	'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';

describe('derivation.ts & address.ts (BIP84 test vectors)', () => {
	it('matches canonical BIP84 mainnet vectors and descriptors', async () => {
		const seed = await mnemonicToMasterSeed(BIP84_MNEMONIC);
		const account = deriveAccountFromSeed(seed, 'mainnet', 0);

		expect(account.fingerprint).toBe('73c5da0a');
		expect(account.accountPath).toBe("m/84'/0'/0'");
		expect(account.accountXpub.startsWith('xpub')).toBe(true);
		expect(account.externalDescriptor).toContain(
			`wpkh([73c5da0a/84'/0'/0']${account.accountXpub}/0/*)`
		);

		const recv0 = deriveBip84Address(account.accountXpub, 'mainnet', 'external', 0);
		const change0 = deriveBip84Address(account.accountXpub, 'mainnet', 'internal', 0);

		expect(recv0.address).toBe('bc1qcr8te4kr609gcawutmrza0j4xv80jy8z306fyu');
		expect(change0.address).toBe('bc1q8c6fshw2dlwun7ekn9qwf37cu2rn755upcp6el');
	});

	it('derives isolated tb1q (signet) and bcrt1q (regtest) BIP84 addresses', async () => {
		const seed = await mnemonicToMasterSeed(BIP84_MNEMONIC);
		const signetAcct = deriveAccountFromSeed(seed, 'signet', 0);
		const regtestAcct = deriveAccountFromSeed(seed, 'regtest', 0);

		expect(signetAcct.accountPath).toBe("m/84'/1'/0'");
		expect(regtestAcct.accountPath).toBe("m/84'/1'/0'");
		expect(signetAcct.accountXpub.startsWith('tpub')).toBe(true);

		const signet0 = deriveBip84Address(signetAcct.accountXpub, 'signet', 'external', 0);
		const regtest0 = deriveBip84Address(regtestAcct.accountXpub, 'regtest', 'external', 0);

		expect(signet0.address.startsWith('tb1q')).toBe(true);
		expect(regtest0.address.startsWith('bcrt1q')).toBe(true);
		// Same underlying P2WPKH witness program on coin type 1'
		expect(signet0.scriptPubKeyHex).toBe(regtest0.scriptPubKeyHex);
	});

	it('rejects cross-network addresses strictly', async () => {
		const seed = await mnemonicToMasterSeed(BIP84_MNEMONIC);
		const mainnetAddr = deriveBip84Address(
			deriveAccountFromSeed(seed, 'mainnet').accountXpub,
			'mainnet',
			'external',
			0
		).address;
		const regtestAddr = deriveBip84Address(
			deriveAccountFromSeed(seed, 'regtest').accountXpub,
			'regtest',
			'external',
			0
		).address;

		expect(validateBitcoinAddress(mainnetAddr, 'mainnet').valid).toBe(true);
		const crossNet = validateBitcoinAddress(mainnetAddr, 'regtest');
		expect(crossNet.valid).toBe(false);
		expect(crossNet.detectedNetwork).toBe('mainnet');
		expect(crossNet.error).toContain('Cross-network');

		expect(validateBitcoinAddress(regtestAddr, 'mainnet').valid).toBe(false);
		expect(validateBitcoinAddress(regtestAddr, 'signet').valid).toBe(false);
	});

	it('parses BIP21 bitcoin QR payloads cleanly', () => {
		const parsed = parseBitcoinQrPayload('bitcoin:bcrt1qexampleaddr?amount=0.025&label=Test');
		expect(parsed).toEqual({
			address: 'bcrt1qexampleaddr',
			amountBtc: '0.025',
			label: 'Test'
		});
	});
});
