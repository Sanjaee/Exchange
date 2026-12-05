import { describe, expect, it } from 'vitest';
import {
	generateWalletMnemonic,
	getMnemonicWordSuggestions,
	normalizeMnemonic,
	pickVerificationIndices,
	validateWalletMnemonic
} from '../mnemonic.ts';

const BIP39_VECTOR_12 =
	'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';

describe('mnemonic.ts', () => {
	it('generates valid 12-word and 24-word BIP39 mnemonics', () => {
		const m12 = generateWalletMnemonic(12);
		const m24 = generateWalletMnemonic(24);

		expect(validateWalletMnemonic(m12)).toMatchObject({ valid: true, wordCount: 12 });
		expect(validateWalletMnemonic(m24)).toMatchObject({ valid: true, wordCount: 24 });
		expect(m12).not.toBe(m24);
	});

	it('validates canonical BIP39 vector and normalizes whitespace/casing', () => {
		const messy =
			'  ABANDON  abandon\tabandon abandon abandon abandon abandon abandon abandon abandon abandon ABOUT ';
		const normalized = normalizeMnemonic(messy);
		expect(normalized).toBe(BIP39_VECTOR_12);
		expect(validateWalletMnemonic(messy).valid).toBe(true);
	});

	it('rejects invalid word counts, unknown words, and bad checksums', () => {
		expect(validateWalletMnemonic('abandon abandon about').valid).toBe(false);
		expect(
			validateWalletMnemonic(
				'notaword abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about'
			).invalidWords
		).toContain('notaword');

		const badChecksum =
			'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon';
		expect(validateWalletMnemonic(badChecksum).valid).toBe(false);
	});

	it('returns BIP39 autocomplete suggestions and sorted verification indices', () => {
		const matches = getMnemonicWordSuggestions('aban', 5);
		expect(matches).toContain('abandon');

		const indices = pickVerificationIndices(12, 3);
		expect(indices).toHaveLength(3);
		expect(new Set(indices).size).toBe(3);
		expect((indices[0] ?? -1) < (indices[1] ?? -1) && (indices[1] ?? -1) < (indices[2] ?? -1)).toBe(
			true
		);
	});
});
