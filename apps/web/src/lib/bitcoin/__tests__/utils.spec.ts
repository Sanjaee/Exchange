import { describe, expect, it } from 'vitest';
import { formatBtc, formatSats, parseBtcToSats, parseSatsInput } from '#lib/utils.ts';

describe('BTC / Satoshi formatting & strict parsing', () => {
	it('formats exact 8-decimal BTC and satoshis without floating-point errors', () => {
		expect(formatBtc(2_500_000n)).toBe('0.02500000');
		expect(formatBtc(1n)).toBe('0.00000001');
		expect(formatSats(2_500_000n)).toBe('2,500,000 sats');
	});

	it('parses BTC and satoshi inputs strictly and rejects >8 decimals', () => {
		expect(parseBtcToSats('0.025')).toBe(2_500_000n);
		expect(parseBtcToSats('1.00000001')).toBe(100_000_001n);
		expect(() => parseBtcToSats('0.000000001')).toThrow();
		expect(parseSatsInput('2,500,000')).toBe(2_500_000n);
	});
});
