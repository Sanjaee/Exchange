import 'fake-indexeddb/auto';
import { describe, expect, it } from 'vitest';
import { assertNoSecretInPayload } from '#lib/api/schemas.ts';
import {
	changeVaultPassword,
	createAndStoreVault,
	deleteVault,
	listVaultMetadata,
	unlockVault
} from '../vault.ts';

const TEST_MNEMONIC =
	'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';

describe('vault.ts & client secret isolation', () => {
	it('encrypts mnemonic in IndexedDB, rejects wrong password, and rotates password', async () => {
		const meta = await createAndStoreVault({
			label: 'Test Regtest Vault',
			mnemonic: TEST_MNEMONIC,
			password: 'CorrectHorsePassword1!',
			defaultNetwork: 'regtest',
			kdfIterations: 100_000
		});

		expect(meta.fingerprint).toBe('73c5da0a');
		expect(Object.keys(meta)).not.toContain('ciphertextBase64');
		expect(Object.keys(meta)).not.toContain('mnemonic');

		const list = await listVaultMetadata();
		expect(list.some((v) => v.walletId === meta.walletId)).toBe(true);

		await expect(unlockVault(meta.walletId, 'WrongPassword1!')).rejects.toThrow(
			/Incorrect wallet password/i
		);

		const unlocked = await unlockVault(meta.walletId, 'CorrectHorsePassword1!');
		expect(unlocked).toBe(TEST_MNEMONIC);

		await changeVaultPassword(meta.walletId, 'CorrectHorsePassword1!', 'NewStrongPass2026!');
		await expect(unlockVault(meta.walletId, 'CorrectHorsePassword1!')).rejects.toThrow();
		expect(await unlockVault(meta.walletId, 'NewStrongPass2026!')).toBe(TEST_MNEMONIC);

		await deleteVault(meta.walletId);
		const afterDelete = await listVaultMetadata();
		expect(afterDelete.some((v) => v.walletId === meta.walletId)).toBe(false);
	});

	it('blocks any outbound API payload containing mnemonic, seed, or xprv/tprv secrets', () => {
		expect(() =>
			assertNoSecretInPayload({
				label: 'Main',
				account_xpub: 'tpubDC8msFZM...',
				external_descriptor: "wpkh([73c5da0a/84'/1'/0']tpub.../0/*)"
			})
		).not.toThrow();

		expect(() => assertNoSecretInPayload({ mnemonic: TEST_MNEMONIC })).toThrow(/SECURITY BLOCK/);
		expect(() =>
			assertNoSecretInPayload({
				nested: { key: 'tprv8ZgxMBicQKsPd7Uf69XL1XwhmjHopUGep8GuEiJDZmbQz6o58LninorQA' }
			})
		).toThrow(/SECURITY BLOCK/);
		expect(() => assertNoSecretInPayload({ note: TEST_MNEMONIC })).toThrow(/SECURITY BLOCK/);
	});
});
