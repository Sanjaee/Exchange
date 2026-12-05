<script lang="ts">
	import { resolve } from '$app/paths';
	import { ArrowLeft, Lock, Unlock } from '@lucide/svelte';
	import { apiClient } from '#lib/api/client.ts';
	import {
		createAddressesQuery,
		createSnapshotQuery,
		invalidateWalletQueries
	} from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import { formatSats, truncateMiddle } from '#lib/utils.ts';
	import AppShell from '#lib/components/wallet/AppShell.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import Button from '#lib/components/ui/Button.svelte';

	const snapshotQuery = createSnapshotQuery();
	let chain = $state<'external' | 'internal'>('external');
	const addressesQuery = createAddressesQuery(() => chain);

	const addresses = $derived.by(() => {
		if (addressesQuery.data && addressesQuery.data.length > 0) return addressesQuery.data;
		return walletStore.deriveLocalAddressBatch(chain, 20).map((d) => ({
			id: `local-${chain}-${d.index}`,
			network: d.network,
			chain: d.chain,
			derivation_index: d.index,
			address: d.address,
			path: d.path,
			is_used: false,
			tx_count: 0,
			balance_sats: 0
		}));
	});

	async function toggleUtxoLock(txid: string, vout: number, currentLocked: boolean) {
		if (!walletStore.activeWalletId) return;
		await apiClient.setUtxoLock(
			walletStore.activeWalletId,
			txid,
			vout,
			walletStore.activeNetwork,
			!currentLocked
		);
		invalidateWalletQueries(walletStore.activeWalletId, walletStore.activeNetwork);
	}
</script>

<AppShell nodeConnected={snapshotQuery.data?.network_status.node_connected ?? null}>
	<div class="space-y-6">
		<a
			href={resolve('/settings')}
			class="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-white"
		>
			<ArrowLeft class="h-3.5 w-3.5" />
			Back to Settings
		</a>

		<h1 class="text-2xl font-bold text-white">Addresses & UTXOs</h1>

		<Card class="space-y-4 p-5">
			<div class="flex flex-wrap items-center justify-between gap-3">
				<div>
					<div class="text-sm font-semibold text-white">Derived BIP84 Addresses</div>
					<div class="text-xs text-slate-400">Gap limit: 20 consecutive unused indices</div>
				</div>
				<div class="flex gap-1.5">
					<button
						type="button"
						onclick={() => (chain = 'external')}
						class={`cursor-pointer rounded-xl px-3 py-1.5 text-xs font-medium ${
							chain === 'external' ? 'bg-amber-500 text-slate-950' : 'bg-white/6 text-slate-300'
						}`}
					>
						Receive (0/*)
					</button>
					<button
						type="button"
						onclick={() => (chain = 'internal')}
						class={`cursor-pointer rounded-xl px-3 py-1.5 text-xs font-medium ${
							chain === 'internal' ? 'bg-amber-500 text-slate-950' : 'bg-white/6 text-slate-300'
						}`}
					>
						Change (1/*)
					</button>
				</div>
			</div>

			<div class="divide-y divide-white/6 text-xs">
				{#each addresses as addr (addr.derivation_index)}
					<div class="flex flex-wrap items-center justify-between gap-2 py-2.5">
						<div class="flex items-center gap-2.5">
							<span class="w-7 font-mono text-slate-500">#{addr.derivation_index}</span>
							<span class="font-mono text-slate-200">{truncateMiddle(addr.address, 14, 10)}</span>
						</div>
						<Badge variant={addr.is_used ? 'default' : 'success'}>
							{addr.is_used ? 'Used' : 'Unused'}
						</Badge>
					</div>
				{/each}
			</div>
		</Card>

		<Card class="space-y-4 p-5">
			<div>
				<div class="text-sm font-semibold text-white">UTXO Ledger & Coin Freeze</div>
				<div class="text-xs text-slate-400">
					Locking a UTXO excludes it from automatic coin selection.
				</div>
			</div>

			{#if (snapshotQuery.data?.utxos.length ?? 0) === 0}
				<p class="text-xs text-slate-400">No active UTXOs on {walletStore.activeNetwork}.</p>
			{:else}
				<div class="space-y-2">
					{#each snapshotQuery.data?.utxos ?? [] as utxo (`${utxo.txid}:${utxo.vout}`)}
						<div
							class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-white/8 bg-[#0d1018] p-3 text-xs"
						>
							<div>
								<div class="font-mono text-slate-200">
									{truncateMiddle(utxo.txid, 10, 8)}:{utxo.vout}
								</div>
								<div class="mt-0.5 font-mono text-slate-400">
									{formatSats(utxo.value_sats)} • {utxo.is_confirmed
										? `${utxo.confirmations} conf`
										: 'Pending'}
								</div>
							</div>

							<Button
								variant={utxo.is_locked ? 'secondary' : 'outline'}
								size="sm"
								onclick={() => void toggleUtxoLock(utxo.txid, utxo.vout, utxo.is_locked)}
							>
								{#if utxo.is_locked}
									<Unlock class="h-3.5 w-3.5 text-amber-400" />
									Unlock
								{:else}
									<Lock class="h-3.5 w-3.5" />
									Lock
								{/if}
							</Button>
						</div>
					{/each}
				</div>
			{/if}
		</Card>
	</div>
</AppShell>
