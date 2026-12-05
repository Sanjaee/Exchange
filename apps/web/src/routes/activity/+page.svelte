<script lang="ts">
	import { Search } from '@lucide/svelte';
	import { createSnapshotQuery, createTransactionsQuery } from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import AppShell from '#lib/components/wallet/AppShell.svelte';
	import ActivityList from '#lib/components/wallet/ActivityList.svelte';
	import Input from '#lib/components/ui/Input.svelte';

	type FilterTab = 'all' | 'received' | 'sent' | 'pending' | 'confirmed' | 'failed';

	const snapshotQuery = createSnapshotQuery();
	let activeTab = $state<FilterTab>('all');
	let searchQuery = $state('');

	const backendStatus = $derived(
		activeTab === 'pending' || activeTab === 'confirmed' || activeTab === 'failed'
			? activeTab
			: 'all'
	);
	const txQuery = createTransactionsQuery(() => backendStatus);

	const filtered = $derived.by(() => {
		const list = txQuery.data ?? [];
		const q = searchQuery.trim().toLowerCase();
		return list.filter((tx) => {
			if (activeTab === 'received' && tx.direction !== 'received') return false;
			if (activeTab === 'sent' && tx.direction !== 'sent') return false;
			if (q && !tx.txid.toLowerCase().includes(q)) return false;
			return true;
		});
	});

	const tabs: { id: FilterTab; label: string }[] = [
		{ id: 'all', label: 'All' },
		{ id: 'received', label: 'Received' },
		{ id: 'sent', label: 'Sent' },
		{ id: 'pending', label: 'Pending' },
		{ id: 'confirmed', label: 'Confirmed' },
		{ id: 'failed', label: 'Failed' }
	];
</script>

<AppShell nodeConnected={snapshotQuery.data?.network_status.node_connected ?? null}>
	<div class="space-y-5">
		<div>
			<h1 class="text-2xl font-bold text-white">Activity</h1>
			<p class="mt-1 text-xs text-slate-400">
				Bitcoin transactions on <span class="font-semibold text-slate-200 uppercase">
					{walletStore.activeNetwork}
				</span>
			</p>
		</div>

		<div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
			<div class="flex flex-wrap gap-1.5">
				{#each tabs as tab (tab.id)}
					<button
						type="button"
						onclick={() => (activeTab = tab.id)}
						class={`cursor-pointer rounded-xl px-3 py-1.5 text-xs font-medium transition-colors ${
							activeTab === tab.id
								? 'bg-amber-500 text-slate-950'
								: 'border border-white/10 bg-[#121621] text-slate-400 hover:text-white'
						}`}
					>
						{tab.label}
					</button>
				{/each}
			</div>

			<div class="relative w-full sm:w-64">
				<Search
					class="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-slate-500"
				/>
				<Input
					bind:value={searchQuery}
					placeholder="Filter by TXID..."
					class="h-9 pl-8 font-mono text-xs"
				/>
			</div>
		</div>

		<ActivityList transactions={filtered} loading={txQuery.isPending} />
	</div>
</AppShell>
