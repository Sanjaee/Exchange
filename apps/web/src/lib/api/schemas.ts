import { z } from 'zod';

export const NetworkSchema = z.enum(['regtest', 'signet', 'mainnet']);
export const ChainSchema = z.enum(['external', 'internal']);
export const TxStatusSchema = z.enum(['pending', 'confirming', 'confirmed', 'failed', 'reorged']);

export const BalanceSchema = z.object({
	wallet_id: z.string(),
	network: NetworkSchema,
	total_sats: z.number().int().nonnegative(),
	available_sats: z.number().int().nonnegative(),
	pending_sats: z.number().int().nonnegative(),
	locked_sats: z.number().int().nonnegative(),
	utxo_count: z.number().int().nonnegative()
});

export const AddressRecordSchema = z.object({
	id: z.string(),
	network: NetworkSchema,
	chain: ChainSchema,
	derivation_index: z.number().int().nonnegative(),
	address: z.string(),
	path: z.string().optional(),
	script_pubkey_hex: z.string().optional(),
	is_used: z.boolean(),
	tx_count: z.number().int().nonnegative().default(0),
	balance_sats: z.number().int().nonnegative().default(0)
});

export const UtxoSchema = z.object({
	txid: z.string(),
	vout: z.number().int().nonnegative(),
	value_sats: z.number().int().positive(),
	address: z.string(),
	chain: ChainSchema,
	derivation_index: z.number().int().nonnegative(),
	script_pubkey_hex: z.string(),
	block_height: z.number().int().nullable(),
	confirmations: z.number().int().nonnegative(),
	is_confirmed: z.boolean(),
	is_spent: z.boolean(),
	is_locked: z.boolean()
});

export const FeeEstimateSchema = z.object({
	network: NetworkSchema,
	slow_sat_vb: z.number().int().positive(),
	normal_sat_vb: z.number().int().positive(),
	fast_sat_vb: z.number().int().positive(),
	min_relay_sat_vb: z.number().int().positive()
});

export const TxSummarySchema = z.object({
	txid: z.string(),
	network: NetworkSchema,
	direction: z.enum(['received', 'sent', 'self']),
	net_sats: z.number().int(),
	fee_sats: z.number().int().nullable(),
	status: TxStatusSchema,
	confirmations: z.number().int().nonnegative(),
	block_height: z.number().int().nullable(),
	timestamp: z.string()
});

export const TxDetailIoInputSchema = z.object({
	vin: z.number().int().nonnegative(),
	prev_txid: z.string(),
	prev_vout: z.number().int().nonnegative(),
	value_sats: z.number().int().nullable(),
	address: z.string().nullable()
});

export const TxDetailIoOutputSchema = z.object({
	vout: z.number().int().nonnegative(),
	value_sats: z.number().int().nonnegative(),
	address: z.string().nullable(),
	is_mine: z.boolean(),
	is_change: z.boolean()
});

export const TxDetailSchema = z.object({
	txid: z.string(),
	network: NetworkSchema,
	direction: z.enum(['received', 'sent', 'self']),
	net_sats: z.number().int(),
	fee_sats: z.number().int().nullable(),
	vsize: z.number().int().nullable(),
	status: TxStatusSchema,
	confirmations: z.number().int().nonnegative(),
	block_hash: z.string().nullable(),
	block_height: z.number().int().nullable(),
	first_seen_at: z.string(),
	block_time: z.string().nullable(),
	explorer_url: z.string().nullable(),
	inputs: z.array(TxDetailIoInputSchema),
	outputs: z.array(TxDetailIoOutputSchema)
});

export const HealthSchema = z.object({
	status: z.string(),
	db: z.string(),
	bitcoin_rpc: z.string(),
	zmq: z.string().optional(),
	active_networks: z.array(NetworkSchema).default(['regtest'])
});

export const NetworkStatusSchema = z.object({
	network: NetworkSchema,
	node_connected: z.boolean(),
	chain: z.string(),
	node_blocks: z.number().int().nonnegative(),
	node_headers: z.number().int().nonnegative(),
	verification_progress: z.number(),
	indexed_height: z.number().int(),
	indexed_block_hash: z.string().nullable(),
	zmq_connected: z.boolean(),
	mainnet_enabled: z.boolean()
});

export const WalletSettingsSchema = z.object({
	wallet_id: z.string(),
	active_network: NetworkSchema,
	display_unit: z.enum(['btc', 'sats']),
	auto_lock_seconds: z.number().int().nonnegative(),
	mainnet_acknowledged: z.boolean()
});

export const WalletSnapshotSchema = z.object({
	balance: BalanceSchema,
	active_receive_address: AddressRecordSchema.nullable(),
	utxos: z.array(UtxoSchema),
	recent_transactions: z.array(TxSummarySchema),
	network_status: NetworkStatusSchema,
	settings: WalletSettingsSchema.nullable().optional()
});

export const BroadcastResultSchema = z.object({
	txid: z.string(),
	status: TxStatusSchema,
	network: NetworkSchema
});

export const AuditEventSchema = z.object({
	id: z.number().int(),
	wallet_id: z.string().nullable(),
	network: NetworkSchema.nullable(),
	event_type: z.string(),
	metadata: z.record(z.string(), z.unknown()),
	created_at: z.string()
});

export const WsEventSchema = z.object({
	event: z.enum([
		'wallet.balance.updated',
		'wallet.transaction.detected',
		'wallet.transaction.confirming',
		'wallet.transaction.confirmed',
		'wallet.transaction.reorged',
		'wallet.sync.updated',
		'network.status.updated'
	]),
	network: NetworkSchema,
	wallet_id: z.string().optional(),
	seq: z.number().int().optional(),
	timestamp: z.string(),
	data: z.record(z.string(), z.unknown())
});

export type BalanceDto = z.infer<typeof BalanceSchema>;
export type AddressRecordDto = z.infer<typeof AddressRecordSchema>;
export type UtxoDto = z.infer<typeof UtxoSchema>;
export type FeeEstimateDto = z.infer<typeof FeeEstimateSchema>;
export type TxSummaryDto = z.infer<typeof TxSummarySchema>;
export type TxDetailDto = z.infer<typeof TxDetailSchema>;
export type NetworkStatusDto = z.infer<typeof NetworkStatusSchema>;
export type WalletSnapshotDto = z.infer<typeof WalletSnapshotSchema>;
export type BroadcastResultDto = z.infer<typeof BroadcastResultSchema>;
export type AuditEventDto = z.infer<typeof AuditEventSchema>;
export type WsEventDto = z.infer<typeof WsEventSchema>;

const FORBIDDEN_SECRET_KEYS = new Set([
	'mnemonic',
	'seed',
	'xprv',
	'tprv',
	'zprv',
	'vprv',
	'private_key',
	'privatekey',
	'wif'
]);

const EXT_PRIV_PATTERN = /\b[xtzv]prv[1-9A-HJ-NP-Za-km-z]{20,}\b/i;

/**
 * Enforces non-custodial security invariant on the client side: no seed, mnemonic,
 * or private extended key may ever enter any outbound HTTP payload.
 */
export function assertNoSecretInPayload(payload: unknown): void {
	if (payload === null || payload === undefined) return;

	if (typeof payload === 'string') {
		if (EXT_PRIV_PATTERN.test(payload)) {
			throw new Error('SECURITY BLOCK: Refusing to transmit extended private key material.');
		}
		const wordCount = payload.trim().split(/\s+/).length;
		if (
			(wordCount === 12 || wordCount === 24) &&
			/^[a-z]+(\s+[a-z]+){11,23}$/i.test(payload.trim())
		) {
			throw new Error('SECURITY BLOCK: Refusing to transmit mnemonic-like word sequence.');
		}
		return;
	}

	if (Array.isArray(payload)) {
		for (const item of payload) {
			assertNoSecretInPayload(item);
		}
		return;
	}

	if (typeof payload === 'object') {
		for (const [key, value] of Object.entries(payload as Record<string, unknown>)) {
			if (FORBIDDEN_SECRET_KEYS.has(key.toLowerCase())) {
				throw new Error(`SECURITY BLOCK: Forbidden secret field "${key}" in outbound API payload.`);
			}
			assertNoSecretInPayload(value);
		}
	}
}
