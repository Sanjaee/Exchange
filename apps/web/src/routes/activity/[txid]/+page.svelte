<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { ArrowLeft, Copy, Check, ExternalLink, Server } from '@lucide/svelte';
	import { getExplorerTxUrl } from '#lib/bitcoin/networks.ts';
	import { createSnapshotQuery, createTxDetailQuery } from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import { formatBtc, formatSats, formatTimestamp, truncateMiddle } from '#lib/utils.ts';
	import AppShell from '#lib/components/wallet/AppShell.svelte';
	import AmountDisplay from '#lib/components/wallet/AmountDisplay.svelte';
	import TxStatusBadge from '#lib/components/wallet/TxStatusBadge.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';

	const txid = $derived(page.params.txid ?? '');
	const snapshotQuery = createSnapshotQuery();
	const detailQuery = createTxDetailQuery(() => txid);
	const explorerUrl = $derived(getExplorerTxUrl(walletStore.activeNetwork, txid));

	let copiedTxid = $state(false);

	async function copyTxid() {
		await navigator.clipboard.writeText(txid);
		copiedTxid = true;
		setTimeout(() => {
			copiedTxid = false;
		}, 2000);
	}
</script>

<AppShell nodeConnected={snapshotQuery.data?.network_status.node_connected ?? null}>
	<div class="space-y-5">
		<a
			href={resolve('/activity')}
			class="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-white"
		>
			<ArrowLeft class="h-3.5 w-3.5" />
			Back to Activity
		</a>

		{#if detailQuery.isPending}
			<Card class="space-y-4 p-6">
				<Skeleton class="h-8 w-48" />
				<Skeleton class="h-24 w-full" />
			</Card>
		{:else if detailQuery.isError}
			<Alert variant="destructive">{detailQuery.error.message}</Alert>
		{:else if detailQuery.data}
			{@const tx = detailQuery.data}
			<Card class="space-y-5 p-6">
				<div class="flex flex-wrap items-start justify-between gap-4">
					<div>
						<div class="text-xs font-medium text-slate-400 uppercase">{tx.direction}</div>
						<div class="mt-1">
							<AmountDisplay sats={tx.net_sats} size="hero" signed />
						</div>
					</div>
					<TxStatusBadge status={tx.status} confirmations={tx.confirmations} />
				</div>

				<div class="space-y-2.5 rounded-xl border border-white/8 bg-[#0d1018] p-4 text-xs">
					<div class="flex items-start justify-between gap-3">
						<span class="text-slate-400">Transaction ID</span>
						<button
							type="button"
							onclick={() => void copyTxid()}
							class="inline-flex cursor-pointer items-center gap-1.5 text-right font-mono break-all text-slate-100 hover:text-amber-300"
						>
							<span>{tx.txid}</span>
							{#if copiedTxid}
								<Check class="h-3.5 w-3.5 shrink-0 text-emerald-400" />
							{:else}
								<Copy class="h-3.5 w-3.5 shrink-0 text-slate-400" />
							{/if}
						</button>
					</div>
					<div class="flex justify-between">
						<span class="text-slate-400">Block Height</span>
						<span class="font-mono text-slate-200">
							{tx.block_height ?? 'Unconfirmed (Mempool)'}
						</span>
					</div>
					<div class="flex justify-between">
						<span class="text-slate-400">Confirmations</span>
						<span class="font-mono text-slate-200">{tx.confirmations}</span>
					</div>
					<div class="flex justify-between">
						<span class="text-slate-400">Timestamp</span>
						<span class="text-slate-200">{formatTimestamp(tx.block_time ?? tx.first_seen_at)}</span>
					</div>
					{#if tx.fee_sats !== null}
						<div class="flex justify-between">
							<span class="text-slate-400">Network Fee</span>
							<span class="font-mono text-slate-200">
								{formatBtc(tx.fee_sats)} BTC ({formatSats(tx.fee_sats)})
							</span>
						</div>
					{/if}
				</div>

				{#if explorerUrl}
					<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
					<a
						href={explorerUrl}
						target="_blank"
						rel="external noopener noreferrer"
						class="inline-flex items-center gap-2 rounded-xl border border-white/10 bg-white/4 px-4 py-2 text-xs font-medium text-amber-300 hover:bg-white/8"
					>
						<ExternalLink class="h-3.5 w-3.5" />
						View on Public Block Explorer ({walletStore.activeNetwork})
					</a>
				{:else}
					<div
						class="flex items-start gap-2.5 rounded-xl border border-emerald-500/20 bg-emerald-500/8 p-3.5 text-xs text-emerald-200"
					>
						<Server class="mt-0.5 h-4 w-4 shrink-0" />
						<div>
							<div class="font-semibold">Local Regtest Node Verification</div>
							<div class="mt-0.5 font-mono text-[11px] text-emerald-300/90">
								Block Hash: {tx.block_hash ?? 'Pending in local bitcoind mempool'}
							</div>
						</div>
					</div>
				{/if}

				<div class="grid grid-cols-1 gap-4 md:grid-cols-2">
					<div class="space-y-2">
						<h3 class="text-xs font-semibold text-slate-300 uppercase">
							Inputs ({tx.inputs.length})
						</h3>
						<div class="space-y-1.5">
							{#each tx.inputs as inp (inp.vin)}
								<div class="rounded-xl border border-white/8 bg-[#0d1018] p-3 text-xs">
									<div class="font-mono text-slate-300">
										{truncateMiddle(inp.prev_txid, 8, 6)}:{inp.prev_vout}
									</div>
									{#if inp.value_sats !== null}
										<div class="mt-0.5 font-mono text-slate-400">{formatSats(inp.value_sats)}</div>
									{/if}
								</div>
							{/each}
						</div>
					</div>

					<div class="space-y-2">
						<h3 class="text-xs font-semibold text-slate-300 uppercase">
							Outputs ({tx.outputs.length})
						</h3>
						<div class="space-y-1.5">
							{#each tx.outputs as out (out.vout)}
								<div class="rounded-xl border border-white/8 bg-[#0d1018] p-3 text-xs">
									<div class="flex items-center justify-between gap-2">
										<span class="font-mono text-slate-200">
											{out.address ? truncateMiddle(out.address, 10, 8) : 'Script Output'}
										</span>
										{#if out.is_change}
											<Badge>Change</Badge>
										{:else if out.is_mine}
											<Badge variant="success">Mine</Badge>
										{/if}
									</div>
									<div class="mt-0.5 font-mono text-slate-400">{formatSats(out.value_sats)}</div>
								</div>
							{/each}
						</div>
					</div>
				</div>
			</Card>
		{/if}
	</div>
</AppShell>
