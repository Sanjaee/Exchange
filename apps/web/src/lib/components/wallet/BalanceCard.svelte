<script lang="ts">
	import { resolve } from '$app/paths';
	import { ArrowUpRight, ArrowDownLeft, Copy, Check, Lock } from '@lucide/svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import AmountDisplay from './AmountDisplay.svelte';
	import { formatBtc, truncateMiddle } from '#lib/utils.ts';

	interface Props {
		totalSats: bigint;
		availableSats: bigint;
		pendingSats: bigint;
		lockedSats: bigint;
		receiveAddress: string | null;
		loading?: boolean;
	}

	let {
		totalSats,
		availableSats,
		pendingSats,
		lockedSats,
		receiveAddress,
		loading = false
	}: Props = $props();

	let copied = $state(false);

	async function copyAddress() {
		if (!receiveAddress) return;
		await navigator.clipboard.writeText(receiveAddress);
		copied = true;
		setTimeout(() => {
			copied = false;
		}, 2000);
	}
</script>

<Card
	class="relative overflow-hidden border-white/10 bg-gradient-to-br from-[#141927] via-[#121621] to-[#0e121b] p-6"
>
	<div class="flex flex-col gap-5 sm:flex-row sm:items-start sm:justify-between">
		<div class="space-y-2">
			<div class="text-xs font-medium tracking-wider text-slate-400 uppercase">Total Balance</div>
			{#if loading}
				<Skeleton class="h-9 w-56" />
				<Skeleton class="h-4 w-36" />
			{:else}
				<AmountDisplay sats={totalSats} size="hero" />
			{/if}
		</div>

		{#if receiveAddress}
			<button
				type="button"
				onclick={() => void copyAddress()}
				class="inline-flex cursor-pointer items-center gap-2 self-start rounded-xl border border-white/10 bg-white/4 px-3 py-1.5 font-mono text-xs text-slate-300 transition-colors hover:border-amber-400/40 hover:text-white"
				title="Copy active receive address"
			>
				<span>{truncateMiddle(receiveAddress, 10, 8)}</span>
				{#if copied}
					<Check class="h-3.5 w-3.5 text-emerald-400" />
				{:else}
					<Copy class="h-3.5 w-3.5 text-slate-400" />
				{/if}
			</button>
		{/if}
	</div>

	<div class="mt-6 grid grid-cols-1 gap-3 sm:grid-cols-3">
		<div class="rounded-xl border border-white/6 bg-black/25 px-3.5 py-2.5">
			<div class="text-[11px] text-slate-400">Available</div>
			<div
				data-testid="available-balance-btc"
				class="mt-0.5 font-mono text-sm font-semibold text-emerald-300 tabular-nums"
			>
				{formatBtc(availableSats)} BTC
			</div>
		</div>
		<div class="rounded-xl border border-white/6 bg-black/25 px-3.5 py-2.5">
			<div class="text-[11px] text-slate-400">Pending (0-conf)</div>
			<div
				data-testid="pending-balance-btc"
				class="mt-0.5 font-mono text-sm font-semibold text-amber-300 tabular-nums"
			>
				{formatBtc(pendingSats)} BTC
			</div>
		</div>
		<div class="rounded-xl border border-white/6 bg-black/25 px-3.5 py-2.5">
			<div class="flex items-center gap-1 text-[11px] text-slate-400">
				<Lock class="h-3 w-3" />
				Locked UTXOs
			</div>
			<div class="mt-0.5 font-mono text-sm font-semibold text-slate-300 tabular-nums">
				{formatBtc(lockedSats)} BTC
			</div>
		</div>
	</div>

	<div class="mt-6 grid grid-cols-2 gap-3">
		<a href={resolve('/receive')} class="block">
			<Button variant="secondary" size="lg" class="w-full">
				<ArrowDownLeft class="h-4 w-4 text-emerald-400" />
				Receive
			</Button>
		</a>
		<a href={resolve('/send')} class="block">
			<Button variant="default" size="lg" class="w-full">
				<ArrowUpRight class="h-4 w-4" />
				Send
			</Button>
		</a>
	</div>
</Card>
