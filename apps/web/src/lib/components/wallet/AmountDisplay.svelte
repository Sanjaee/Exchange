<script lang="ts">
	import { formatBtc, formatSats, cn } from '#lib/utils.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';

	interface Props {
		sats: bigint | number;
		size?: 'hero' | 'md' | 'sm';
		signed?: boolean;
		class?: string;
	}

	let { sats, size = 'md', signed = false, class: className = '' }: Props = $props();

	const numericSats = $derived(typeof sats === 'bigint' ? sats : BigInt(Math.trunc(sats)));
	const prefix = $derived(signed && numericSats > 0n ? '+' : '');
	const btcText = $derived(`${prefix}${formatBtc(numericSats)} BTC`);
	const satsText = $derived(`${prefix}${formatSats(numericSats)}`);
</script>

{#if size === 'hero'}
	<div class={cn('space-y-1', className)}>
		<div class="font-mono text-3xl font-bold tracking-tight text-white tabular-nums sm:text-4xl">
			{walletStore.displayUnit === 'btc' ? btcText : satsText}
		</div>
		<div class="font-mono text-xs text-slate-400 tabular-nums">
			Equivalent {walletStore.displayUnit === 'btc' ? satsText : btcText}
		</div>
	</div>
{:else if size === 'md'}
	<div class={cn('space-y-0.5', className)}>
		<div class="font-mono text-sm font-semibold text-slate-100 tabular-nums">
			{walletStore.displayUnit === 'btc' ? btcText : satsText}
		</div>
		<div class="font-mono text-[11px] text-slate-400 tabular-nums">
			{walletStore.displayUnit === 'btc' ? satsText : btcText}
		</div>
	</div>
{:else}
	<span class={cn('font-mono text-xs text-slate-200 tabular-nums', className)}>
		{btcText} <span class="text-slate-500">({satsText})</span>
	</span>
{/if}
