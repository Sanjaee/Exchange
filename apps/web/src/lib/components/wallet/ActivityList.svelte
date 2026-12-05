<script lang="ts">
	import { resolve } from '$app/paths';
	import { ArrowDownLeft, ArrowUpRight, RefreshCw } from '@lucide/svelte';
	import type { TxSummaryDto } from '#lib/api/schemas.ts';
	import { formatTimestamp, truncateMiddle } from '#lib/utils.ts';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import AmountDisplay from './AmountDisplay.svelte';
	import TxStatusBadge from './TxStatusBadge.svelte';

	interface Props {
		transactions: TxSummaryDto[];
		loading?: boolean;
		emptyMessage?: string;
	}

	let {
		transactions,
		loading = false,
		emptyMessage = 'No Bitcoin transactions on this network yet.'
	}: Props = $props();
</script>

{#if loading}
	<div class="space-y-2.5">
		{#each [0, 1, 2] as idx (idx)}
			<div
				class="flex items-center justify-between rounded-xl border border-white/6 bg-[#0d1018] p-3.5"
			>
				<div class="flex items-center gap-3">
					<Skeleton class="h-9 w-9 rounded-full" />
					<div class="space-y-1.5">
						<Skeleton class="h-4 w-28" />
						<Skeleton class="h-3 w-36" />
					</div>
				</div>
				<Skeleton class="h-5 w-24" />
			</div>
		{/each}
	</div>
{:else if transactions.length === 0}
	<div
		class="rounded-xl border border-dashed border-white/10 bg-[#0d1018]/60 px-4 py-8 text-center"
	>
		<p class="text-sm text-slate-400">{emptyMessage}</p>
	</div>
{:else}
	<div class="space-y-2">
		{#each transactions as tx (tx.txid)}
			<a
				href={resolve('/activity/[txid]', { txid: tx.txid })}
				class="flex items-center justify-between gap-3 rounded-xl border border-white/8 bg-[#0d1018] px-4 py-3 transition-colors hover:border-amber-400/35 hover:bg-[#141926]"
			>
				<div class="flex min-w-0 items-center gap-3">
					<div
						class={`flex h-9 w-9 shrink-0 items-center justify-center rounded-full border ${
							tx.direction === 'received'
								? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-400'
								: tx.direction === 'sent'
									? 'border-amber-500/30 bg-amber-500/10 text-amber-400'
									: 'border-sky-500/30 bg-sky-500/10 text-sky-400'
						}`}
					>
						{#if tx.direction === 'received'}
							<ArrowDownLeft class="h-4 w-4" />
						{:else if tx.direction === 'sent'}
							<ArrowUpRight class="h-4 w-4" />
						{:else}
							<RefreshCw class="h-4 w-4" />
						{/if}
					</div>
					<div class="min-w-0">
						<div class="flex flex-wrap items-center gap-2">
							<span class="text-sm font-medium text-white capitalize">{tx.direction}</span>
							<TxStatusBadge status={tx.status} confirmations={tx.confirmations} />
						</div>
						<div class="mt-0.5 flex items-center gap-2 font-mono text-xs text-slate-500">
							<span>{truncateMiddle(tx.txid, 8, 8)}</span>
							<span>•</span>
							<span class="font-sans">{formatTimestamp(tx.timestamp)}</span>
						</div>
					</div>
				</div>

				<div class="shrink-0 text-right">
					<AmountDisplay sats={tx.net_sats} size="md" signed />
				</div>
			</a>
		{/each}
	</div>
{/if}
