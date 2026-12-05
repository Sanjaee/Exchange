<script lang="ts">
	import { resolve } from '$app/paths';
	import { ArrowLeft } from '@lucide/svelte';
	import { apiClient } from '#lib/api/client.ts';
	import { createSnapshotQuery } from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import AppShell from '#lib/components/wallet/AppShell.svelte';
	import Card from '#lib/components/ui/Card.svelte';

	const snapshotQuery = createSnapshotQuery();

	async function selectUnit(unit: 'btc' | 'sats') {
		walletStore.setDisplayUnit(unit);
		if (walletStore.activeWalletId) {
			try {
				await apiClient.updateSettings(walletStore.activeWalletId, { display_unit: unit });
			} catch {
				// Offline preference saved locally
			}
		}
	}
</script>

<AppShell nodeConnected={snapshotQuery.data?.network_status.node_connected ?? null}>
	<div class="space-y-5">
		<a
			href={resolve('/settings')}
			class="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-white"
		>
			<ArrowLeft class="h-3.5 w-3.5" />
			Back to Settings
		</a>

		<h1 class="text-2xl font-bold text-white">General</h1>

		<Card class="space-y-5 p-5">
			<div class="space-y-2">
				<div class="text-sm font-semibold text-white">Primary Display Unit</div>
				<p class="text-xs text-slate-400">
					Amounts are strictly Bitcoin-denominated (BTC and satoshis). Fiat conversions are disabled
					by design.
				</p>
				<div class="grid grid-cols-2 gap-3 pt-1">
					<button
						type="button"
						onclick={() => void selectUnit('btc')}
						class={`cursor-pointer rounded-xl border p-3.5 text-left ${
							walletStore.displayUnit === 'btc'
								? 'border-amber-400/70 bg-amber-500/10 text-white'
								: 'border-white/10 bg-[#0d1018] text-slate-400'
						}`}
					>
						<div class="text-sm font-semibold">BTC Primary</div>
						<div class="mt-0.5 font-mono text-xs text-slate-400">0.02500000 BTC</div>
					</button>
					<button
						type="button"
						onclick={() => void selectUnit('sats')}
						class={`cursor-pointer rounded-xl border p-3.5 text-left ${
							walletStore.displayUnit === 'sats'
								? 'border-amber-400/70 bg-amber-500/10 text-white'
								: 'border-white/10 bg-[#0d1018] text-slate-400'
						}`}
					>
						<div class="text-sm font-semibold">Satoshis Primary</div>
						<div class="mt-0.5 font-mono text-xs text-slate-400">2,500,000 sats</div>
					</button>
				</div>
			</div>

			<div class="flex items-center justify-between border-t border-white/8 pt-4">
				<div>
					<div class="text-sm font-medium text-white">Regtest Developer Panel</div>
					<div class="text-xs text-slate-400">
						Show faucet & mine shortcuts on Dashboard when on Regtest
					</div>
				</div>
				<input
					type="checkbox"
					checked={walletStore.showRegtestQuickPanel}
					onchange={(e) => walletStore.setShowRegtestQuickPanel(e.currentTarget.checked)}
					class="h-4 w-4 accent-amber-500"
				/>
			</div>
		</Card>
	</div>
</AppShell>
