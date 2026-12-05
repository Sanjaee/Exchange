<script lang="ts">
	import { resolve } from '$app/paths';
	import { ArrowLeft, ShieldAlert } from '@lucide/svelte';
	import { NETWORK_CONFIGS, type BitcoinNetwork } from '#lib/bitcoin/networks.ts';
	import { createSnapshotQuery, invalidateWalletQueries } from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import AppShell from '#lib/components/wallet/AppShell.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';

	const snapshotQuery = createSnapshotQuery();

	let mainnetDialogOpen = $state(false);
	let mainnetAckInput = $state('');
	let switchError = $state<string | null>(null);

	const networks: BitcoinNetwork[] = ['regtest', 'signet', 'mainnet'];

	async function handleSelectNetwork(target: BitcoinNetwork) {
		switchError = null;
		if (target === walletStore.activeNetwork) return;
		if (target === 'mainnet' && !walletStore.mainnetAcknowledged) {
			mainnetAckInput = '';
			mainnetDialogOpen = true;
			return;
		}
		try {
			await walletStore.switchNetwork(target, target === 'mainnet');
			invalidateWalletQueries(walletStore.activeWalletId, target);
		} catch (err) {
			switchError = err instanceof Error ? err.message : 'Unable to switch network.';
		}
	}

	async function confirmMainnetSwitch() {
		if (mainnetAckInput.trim().toUpperCase() !== 'MAINNET') {
			return;
		}
		try {
			await walletStore.switchNetwork('mainnet', true);
			mainnetDialogOpen = false;
			invalidateWalletQueries(walletStore.activeWalletId, 'mainnet');
		} catch (err) {
			switchError = err instanceof Error ? err.message : 'Failed to activate Mainnet.';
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

		<div>
			<h1 class="text-2xl font-bold text-white">Bitcoin Network</h1>
			<p class="mt-1 text-xs text-slate-400">
				Each network is strictly isolated. Switching networks never mixes UTXOs, addresses, or
				transactions.
			</p>
		</div>

		<Card class="space-y-3 p-4">
			{#each networks as netId (netId)}
				{@const cfg = NETWORK_CONFIGS[netId]}
				{@const selected = walletStore.activeNetwork === netId}
				<button
					type="button"
					onclick={() => void handleSelectNetwork(netId)}
					class={`flex w-full cursor-pointer items-center justify-between rounded-xl border p-4 text-left transition-all ${
						selected
							? 'border-amber-400/70 bg-amber-500/10'
							: 'border-white/8 bg-[#0d1018] hover:border-white/20'
					}`}
				>
					<div class="flex items-center gap-3">
						<span
							class={`flex h-4 w-4 items-center justify-center rounded-full border ${
								selected ? 'border-amber-400' : 'border-slate-500'
							}`}
						>
							{#if selected}
								<span class="h-2 w-2 rounded-full bg-amber-400"></span>
							{/if}
						</span>
						<div>
							<div class="text-sm font-semibold text-white">{cfg.label}</div>
							<div class="text-xs text-slate-400">{cfg.subtitle}</div>
						</div>
					</div>
					<span class="font-mono text-xs text-slate-400">{cfg.bech32Prefix}1q...</span>
				</button>
			{/each}
		</Card>

		{#if switchError}
			<Alert variant="destructive" class="text-xs">{switchError}</Alert>
		{/if}
	</div>

	<Dialog
		bind:open={mainnetDialogOpen}
		title="Activate Bitcoin Mainnet"
		description="Mainnet uses real BTC with irreversible transactions."
	>
		<div class="space-y-4">
			<Alert variant="destructive">
				<div class="flex items-start gap-2.5 text-xs">
					<ShieldAlert class="mt-0.5 h-4 w-4 shrink-0" />
					<span>
						Only activate Mainnet after Regtest & Signet tests pass and your Bitcoin Core Mainnet
						node is verified. Type <strong>MAINNET</strong> below to confirm.
					</span>
				</div>
			</Alert>

			<input
				type="text"
				bind:value={mainnetAckInput}
				placeholder="Type MAINNET"
				class="flex h-10 w-full rounded-xl border border-white/10 bg-[#0d1018] px-3 font-mono text-xs text-white focus:border-amber-400 focus:outline-none"
			/>

			<div class="flex justify-end gap-2">
				<Button variant="ghost" size="sm" onclick={() => (mainnetDialogOpen = false)}>
					Cancel
				</Button>
				<Button
					variant="destructive"
					size="sm"
					disabled={mainnetAckInput.trim().toUpperCase() !== 'MAINNET'}
					onclick={() => void confirmMainnetSwitch()}
				>
					Switch to Mainnet
				</Button>
			</div>
		</div>
	</Dialog>
</AppShell>
