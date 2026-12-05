import { z } from 'zod';
import type { AddressChain, BitcoinNetwork } from '#lib/bitcoin/networks.ts';
import {
	AddressRecordSchema,
	AuditEventSchema,
	BalanceSchema,
	BroadcastResultSchema,
	FeeEstimateSchema,
	HealthSchema,
	NetworkStatusSchema,
	TxDetailSchema,
	TxSummarySchema,
	UtxoSchema,
	WalletSnapshotSchema,
	assertNoSecretInPayload,
	type AddressRecordDto,
	type AuditEventDto,
	type BalanceDto,
	type BroadcastResultDto,
	type FeeEstimateDto,
	type NetworkStatusDto,
	type TxDetailDto,
	type TxSummaryDto,
	type UtxoDto,
	type WalletSnapshotDto
} from './schemas.ts';

export class ApiError extends Error {
	constructor(
		message: string,
		public readonly status: number,
		public readonly code?: string
	) {
		super(message);
		this.name = 'ApiError';
	}
}

export class ApiUnavailableError extends Error {
	constructor(message = 'Go API backend is unreachable. Start the local stack to sync live data.') {
		super(message);
		this.name = 'ApiUnavailableError';
	}
}

const API_BASE =
	(import.meta.env.VITE_API_BASE_URL as string | undefined)?.replace(/\/$/, '') ?? '/api/v1';

async function requestJson<T>(
	path: string,
	schema: z.ZodType<T>,
	init?: RequestInit & { jsonBody?: unknown }
): Promise<T> {
	const headers = new Headers(init?.headers);
	headers.set('Accept', 'application/json');

	let body: BodyInit | undefined = init?.body ?? undefined;
	if (init?.jsonBody !== undefined) {
		assertNoSecretInPayload(init.jsonBody);
		headers.set('Content-Type', 'application/json');
		body = JSON.stringify(init.jsonBody);
	}

	let res: Response;
	try {
		res = await fetch(`${API_BASE}${path}`, {
			...init,
			headers,
			body
		});
	} catch {
		throw new ApiUnavailableError();
	}

	const text = await res.text();
	let parsedBody: unknown = null;
	if (text) {
		try {
			parsedBody = JSON.parse(text);
		} catch {
			if (!res.ok) {
				throw new ApiUnavailableError(
					`Backend returned non-JSON HTTP ${res.status}. Ensure Go API is running.`
				);
			}
			throw new ApiError('Invalid JSON response from server.', res.status);
		}
	}

	if (!res.ok) {
		if (res.status === 502 || res.status === 503 || res.status === 504) {
			throw new ApiUnavailableError();
		}
		const errObj = (parsedBody ?? {}) as { error?: string; message?: string; error_code?: string };
		throw new ApiError(
			errObj.error ?? errObj.message ?? `Request failed with status ${res.status}`,
			res.status,
			errObj.error_code
		);
	}

	return schema.parse(parsedBody);
}

export interface RegisterWalletInput {
	wallet_id: string;
	label: string;
	fingerprint: string;
	network: BitcoinNetwork;
	account_xpub: string;
	external_descriptor: string;
	internal_descriptor: string;
	gap_limit?: number;
}

const RegisterWalletResponseSchema = z.object({
	wallet: z.object({
		id: z.string(),
		label: z.string(),
		fingerprint: z.string()
	}),
	initial_receive_address: z.string()
});

const OkSchema = z.object({ ok: z.boolean() }).passthrough();

export const apiClient = {
	getNetworkStatus(network: BitcoinNetwork): Promise<NetworkStatusDto> {
		return requestJson(
			`/network/status?network=${encodeURIComponent(network)}`,
			NetworkStatusSchema
		);
	},

	registerWallet(input: RegisterWalletInput) {
		return requestJson('/wallets', RegisterWalletResponseSchema, {
			method: 'POST',
			jsonBody: input
		});
	},

	attachNetworkDescriptor(
		walletId: string,
		input: Omit<RegisterWalletInput, 'wallet_id' | 'label' | 'fingerprint'>
	) {
		return requestJson(`/wallets/${encodeURIComponent(walletId)}/descriptors`, OkSchema, {
			method: 'POST',
			jsonBody: input
		});
	},

	renameWallet(walletId: string, label: string) {
		return requestJson(`/wallets/${encodeURIComponent(walletId)}`, OkSchema, {
			method: 'PATCH',
			jsonBody: { label }
		});
	},

	deleteWallet(walletId: string) {
		return requestJson(`/wallets/${encodeURIComponent(walletId)}`, OkSchema, {
			method: 'DELETE'
		});
	},

	getSnapshot(walletId: string, network: BitcoinNetwork): Promise<WalletSnapshotDto> {
		return requestJson(
			`/wallets/${encodeURIComponent(walletId)}/snapshot?network=${encodeURIComponent(network)}`,
			WalletSnapshotSchema
		);
	},

	getBalance(walletId: string, network: BitcoinNetwork): Promise<BalanceDto> {
		return requestJson(
			`/wallets/${encodeURIComponent(walletId)}/balance?network=${encodeURIComponent(network)}`,
			BalanceSchema
		);
	},

	getAddresses(
		walletId: string,
		network: BitcoinNetwork,
		chain: AddressChain = 'external'
	): Promise<AddressRecordDto[]> {
		return requestJson(
			`/wallets/${encodeURIComponent(walletId)}/addresses?network=${encodeURIComponent(network)}&chain=${encodeURIComponent(chain)}`,
			z.object({ addresses: z.array(AddressRecordSchema) })
		).then((r) => r.addresses);
	},

	deriveNextAddress(
		walletId: string,
		network: BitcoinNetwork,
		chain: AddressChain = 'external'
	): Promise<AddressRecordDto> {
		return requestJson(
			`/wallets/${encodeURIComponent(walletId)}/addresses/derive-next`,
			AddressRecordSchema,
			{
				method: 'POST',
				jsonBody: { network, chain }
			}
		);
	},

	getUtxos(walletId: string, network: BitcoinNetwork): Promise<UtxoDto[]> {
		return requestJson(
			`/wallets/${encodeURIComponent(walletId)}/utxos?network=${encodeURIComponent(network)}`,
			z.object({ utxos: z.array(UtxoSchema) })
		).then((r) => r.utxos);
	},

	setUtxoLock(
		walletId: string,
		txid: string,
		vout: number,
		network: BitcoinNetwork,
		isLocked: boolean
	) {
		return requestJson(
			`/wallets/${encodeURIComponent(walletId)}/utxos/${encodeURIComponent(txid)}/${vout}/lock`,
			OkSchema,
			{
				method: 'PATCH',
				jsonBody: { network, is_locked: isLocked }
			}
		);
	},

	estimateFees(network: BitcoinNetwork): Promise<FeeEstimateDto> {
		return requestJson(`/fees/estimate?network=${encodeURIComponent(network)}`, FeeEstimateSchema);
	},

	getTransactions(
		walletId: string,
		network: BitcoinNetwork,
		status = 'all',
		limit = 50
	): Promise<TxSummaryDto[]> {
		return requestJson(
			`/wallets/${encodeURIComponent(walletId)}/transactions?network=${encodeURIComponent(network)}&status=${encodeURIComponent(status)}&limit=${limit}`,
			z.object({ transactions: z.array(TxSummarySchema) })
		).then((r) => r.transactions);
	},

	getTransactionDetail(
		walletId: string,
		txid: string,
		network: BitcoinNetwork
	): Promise<TxDetailDto> {
		return requestJson(
			`/wallets/${encodeURIComponent(walletId)}/transactions/${encodeURIComponent(txid)}?network=${encodeURIComponent(network)}`,
			TxDetailSchema
		);
	},

	broadcastTransaction(input: {
		wallet_id: string;
		network: BitcoinNetwork;
		raw_tx_hex: string;
	}): Promise<BroadcastResultDto> {
		return requestJson('/transactions/broadcast', BroadcastResultSchema, {
			method: 'POST',
			jsonBody: input
		});
	},

	updateSettings(
		walletId: string,
		input: {
			active_network?: BitcoinNetwork;
			display_unit?: 'btc' | 'sats';
			auto_lock_seconds?: number;
			confirm_mainnet?: boolean;
		}
	) {
		return requestJson(`/wallets/${encodeURIComponent(walletId)}/settings`, OkSchema, {
			method: 'PATCH',
			jsonBody: input
		});
	},

	getAuditEvents(walletId: string, network: BitcoinNetwork): Promise<AuditEventDto[]> {
		return requestJson(
			`/wallets/${encodeURIComponent(walletId)}/audit-events?network=${encodeURIComponent(network)}`,
			z.object({ events: z.array(AuditEventSchema) })
		).then((r) => r.events);
	},

	regtestFaucet(address: string, amountBtc = '0.5', mineBlocks = 1) {
		return requestJson(
			'/regtest/faucet',
			z.object({ txid: z.string(), mined_blocks: z.number().int() }),
			{
				method: 'POST',
				jsonBody: { address, amount_btc: amountBtc, mine_blocks: mineBlocks }
			}
		);
	},

	regtestMine(blocks = 1, address?: string) {
		return requestJson('/regtest/mine', z.object({ block_hashes: z.array(z.string()) }), {
			method: 'POST',
			jsonBody: { blocks, address }
		});
	},

	getHealth(timeoutMs = 2500) {
		return requestJson('/health', HealthSchema, {
			signal: typeof AbortSignal !== 'undefined' ? AbortSignal.timeout(timeoutMs) : undefined
		});
	}
};
