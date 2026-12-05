<script lang="ts">
	import { resolve } from '$app/paths';
	import { Hammer, Coins, RefreshCw, AlertTriangle, ArrowRight } from '@lucide/svelte';
	import { apiClient, ApiUnavailableError } from '#lib/api/client.ts';
	import { createSnapshotQuery, invalidateWalletQueries } from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import AppShell from '#lib/components/wallet/AppShell.svelte';
	import BalanceCard from '#lib/components/wallet/BalanceCard.svelte';
	import ActivityList from '#lib/components/wallet/ActivityList.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';

	const snapshotQuery = createSnapshotQuery();

	const localReceiveAddr = $derived(
		walletStore.deriveLocalAddress('external', walletStore.getLocalReceiveIndex())
	);

	const activeReceiveAddress = $derived(
		snapshotQuery.data?.active_receive_address?.address ?? localReceiveAddr?.address ?? null
	);

	const totalSats = $derived(BigInt(snapshotQuery.data?.balance.total_sats ?? 0));
	const availableSats = $derived(BigInt(snapshotQuery.data?.balance.available_sats ?? 0));
	const pendingSats = $derived(BigInt(snapshotQuery.data?.balance.pending_sats ?? 0));
	const lockedSats = $derived(BigInt(snapshotQuery.data?.balance.locked_sats ?? 0));

	const isBackendOffline = $derived(
		snapshotQuery.isError && snapshotQuery.error instanceof ApiUnavailableError
	);

	let regtestBusy = $state(false);
	let regtestNotice = $state<string | null>(null);
	let regtestError = $state<string | null>(null);

	async function handleRegtestFaucet() {
		if (!activeReceiveAddress) return;
		regtestBusy = true;
		regtestError = null;
		regtestNotice = null;
		try {
			const res = await apiClient.regtestFaucet(activeReceiveAddress, '0.25', 1);
			regtestNotice = `Funded 0.25000000 BTC (TXID ${res.txid.slice(0, 12)}...) and mined ${res.mined_blocks} block.`;
			invalidateWalletQueries(walletStore.activeWalletId, walletStore.activeNetwork);
		} catch (err) {
			regtestError = err instanceof Error ? err.message : 'Regtest faucet request failed.';
		} finally {
			regtestBusy = false;
		}
	}

	async function handleRegtestMine() {
		regtestBusy = true;
		regtestError = null;
		regtestNotice = null;
		try {
			const res = await apiClient.regtestMine(1);
			regtestNotice = `Mined 1 Regtest block (${res.block_hashes[0]?.slice(0, 14) ?? 'ok'}...).`;
			invalidateWalletQueries(walletStore.activeWalletId, walletStore.activeNetwork);
		} catch (err) {
			regtestError = err instanceof Error ? err.message : 'Regtest mine request failed.';
		} finally {
			regtestBusy = false;
		}
	}
</script>

<AppShell nodeConnected={snapshotQuery.data?.network_status.node_connected ?? null}>
	<div class="space-y-6">
		{#if isBackendOffline}
			<Alert variant="warning">
				<div class="flex items-start gap-2.5">
					<AlertTriangle class="mt-0.5 h-4 w-4 shrink-0" />
					<div class="text-xs leading-relaxed">
						<strong>Bitcoin Core & Go API offline (Local Custody Mode):</strong> Your local BIP84 addresses
						and vault work locally. Start the Regtest stack (Phase 4) to fetch live UTXOs, mine blocks,
						and broadcast transactions.
					</div>
				</div>
			</Alert>
		{:else if snapshotQuery.isError}
			<Alert variant="destructive">
				{snapshotQuery.error.message}
			</Alert>
		{/if}

		<BalanceCard
			{totalSats}
			{availableSats}
			{pendingSats}
			{lockedSats}
			receiveAddress={activeReceiveAddress}
			loading={snapshotQuery.isPending}
		/>

		<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
			<Card class="p-4">
				<div class="flex items-center justify-between">
					<div>
						<div class="text-xs text-slate-400">Node & Indexer Status</div>
						<div class="mt-1 text-sm font-semibold text-white">
							{#if snapshotQuery.data?.network_status.node_connected}
								Block #{snapshotQuery.data.network_status.node_blocks}
								<span class="text-xs font-normal text-slate-400">
									{#if snapshotQuery.data.network_status.node_headers > snapshotQuery.data.network_status.node_blocks || snapshotQuery.data.network_status.verification_progress < 0.995}
										(Syncing #{snapshotQuery.data.network_status.node_headers} • {(
											snapshotQuery.data.network_status.verification_progress * 100
										).toFixed(1)}%)
									{:else}
										(Indexed #{snapshotQuery.data.network_status.indexed_height})
									{/if}
								</span>
							{:else if isBackendOffline}
								Waiting for Go API
							{:else}
								Checking node...
							{/if}
						</div>
					</div>
					<Button
						variant="ghost"
						size="icon"
						onclick={() =>
							invalidateWalletQueries(walletStore.activeWalletId, walletStore.activeNetwork)}
						title="Refresh wallet snapshot"
					>
						<RefreshCw class={`h-4 w-4 ${snapshotQuery.isFetching ? 'animate-spin' : ''}`} />
					</Button>
				</div>
			</Card>

			<Card class="p-4">
				<div class="flex items-center justify-between">
					<div>
						<div class="text-xs text-slate-400">Wallet Standard</div>
						<div class="mt-1 font-mono text-xs font-semibold text-slate-200">
							BIP84 Native SegWit (P2WPKH)
						</div>
					</div>
					<a href={resolve('/settings/addresses')} class="text-xs text-amber-400 hover:underline">
						Addresses & UTXOs
					</a>
				</div>
			</Card>
		</div>

		{#if walletStore.activeNetwork === 'regtest' && walletStore.showRegtestQuickPanel}
			<Card class="border-emerald-500/20 bg-emerald-950/15 p-4">
				<div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
					<div>
						<div class="text-xs font-semibold text-emerald-300">Regtest Developer Controls</div>
						<p class="mt-0.5 text-xs text-slate-400">
							Fund active address or mine a deterministic Regtest block on your local Bitcoin Core
							node.
						</p>
					</div>
					<div class="flex items-center gap-2">
						<Button
							variant="secondary"
							size="sm"
							disabled={regtestBusy || isBackendOffline || !activeReceiveAddress}
							onclick={() => void handleRegtestFaucet()}
						>
							<Coins class="h-3.5 w-3.5 text-emerald-400" />
							Fund 0.25 BTC
						</Button>
						<Button
							variant="outline"
							size="sm"
							disabled={regtestBusy || isBackendOffline}
							onclick={() => void handleRegtestMine()}
						>
							<Hammer class="h-3.5 w-3.5 text-amber-400" />
							Mine 1 Block
						</Button>
					</div>
				</div>
				{#if regtestNotice}
					<p class="mt-2.5 text-xs text-emerald-300">{regtestNotice}</p>
				{/if}
				{#if regtestError}
					<p class="mt-2.5 text-xs text-red-300">{regtestError}</p>
				{/if}
			</Card>
		{/if}

		<section class="space-y-3">
			<div class="flex items-center justify-between">
				<h2 class="text-base font-semibold text-white">Recent Activity</h2>
				<a
					href={resolve('/activity')}
					class="inline-flex items-center gap-1 text-xs font-medium text-amber-400 hover:text-amber-300"
				>
					View all
					<ArrowRight class="h-3.5 w-3.5" />
				</a>
			</div>

			<ActivityList
				transactions={snapshotQuery.data?.recent_transactions ?? []}
				loading={snapshotQuery.isPending}
				emptyMessage="No transactions yet. Receive BTC on your BIP84 address to get started."
			/>
		</section>
	</div>
</AppShell>
