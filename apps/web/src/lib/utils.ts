import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';

export function cn(...inputs: ClassValue[]): string {
	return twMerge(clsx(inputs));
}

const SATS_PER_BTC = 100_000_000n;

/**
 * Formats an integer satoshi amount into an exact 8-decimal BTC string without floating-point rounding.
 */
export function formatBtc(sats: bigint | number): string {
	const value = typeof sats === 'bigint' ? sats : BigInt(Math.trunc(sats));
	const negative = value < 0n;
	const abs = negative ? -value : value;
	const whole = abs / SATS_PER_BTC;
	const frac = (abs % SATS_PER_BTC).toString().padStart(8, '0');
	return `${negative ? '-' : ''}${whole.toString()}.${frac}`;
}

/**
 * Formats satoshis with locale thousands separators and unit suffix.
 */
export function formatSats(sats: bigint | number): string {
	const value = typeof sats === 'bigint' ? sats : BigInt(Math.trunc(sats));
	const formatted = value.toLocaleString('en-US');
	return `${formatted} sats`;
}

/**
 * Parses a decimal BTC input string (up to 8 decimal places) strictly into integer satoshis.
 */
export function parseBtcToSats(raw: string): bigint {
	const cleaned = raw.trim();
	if (!/^\d+(\.\d{1,8})?$/.test(cleaned)) {
		throw new Error('Enter a valid BTC amount with at most 8 decimal places.');
	}
	const [wholePart, fracPart = ''] = cleaned.split('.');
	const paddedFrac = fracPart.padEnd(8, '0');
	return BigInt(wholePart) * SATS_PER_BTC + BigInt(paddedFrac);
}

/**
 * Parses a positive integer satoshi string into bigint satoshis.
 */
export function parseSatsInput(raw: string): bigint {
	const cleaned = raw.trim().replaceAll(',', '');
	if (!/^\d+$/.test(cleaned)) {
		throw new Error('Enter a whole-number satoshi amount.');
	}
	return BigInt(cleaned);
}

export function truncateMiddle(value: string, head = 10, tail = 8): string {
	if (value.length <= head + tail + 3) return value;
	return `${value.slice(0, head)}...${value.slice(-tail)}`;
}

export function formatTimestamp(iso: string | null | undefined): string {
	if (!iso) return 'Pending';
	const d = new Date(iso);
	if (Number.isNaN(d.getTime())) return iso;
	return d.toLocaleString('en-US', {
		month: 'short',
		day: 'numeric',
		hour: '2-digit',
		minute: '2-digit'
	});
}
