<script lang="ts">
	import { resolve } from '$app/paths';
	import { ArrowLeft, ShieldCheck } from '@lucide/svelte';
	import { createSnapshotQuery } from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import AppShell from '#lib/components/wallet/AppShell.svelte';
	import Card from '#lib/components/ui/Card.svelte';

	const snapshotQuery = createSnapshotQuery();
	const netStatus = $derived(snapshotQuery.data?.network_status ?? null);
</script>

<AppShell nodeConnected={netStatus?.node_connected ?? null}>
	<div class="space-y-5">
		<a
			href={resolve('/settings')}
			class="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-white"
		>
			<ArrowLeft class="h-3.5 w-3.5" />
			Back to Settings
		</a>

		<h1 class="text-2xl font-bold text-white">About SatsVault</h1>

		<Card class="space-y-3 p-5 text-xs">
			<div class="flex justify-between">
				<span class="text-slate-400">Client Version</span>
				<span class="font-mono text-white">0.1.0 (Phase 2/3 Core)</span>
			</div>
			<div class="flex justify-between">
				<span class="text-slate-400">Standards</span>
				<span class="font-mono text-slate-200">BIP39 · BIP32 · BIP84 · PSBT</span>
			</div>
			<div class="flex justify-between">
				<span class="text-slate-400">Active Network</span>
				<span class="font-mono text-slate-200 uppercase">{walletStore.activeNetwork}</span>
			</div>
			<div class="flex justify-between">
				<span class="text-slate-400">Bitcoin Core Node</span>
				<span class="font-mono text-slate-200">
					{netStatus?.node_connected ? `Connected (Height #${netStatus.node_blocks})` : 'Offline'}
				</span>
			</div>
			<div class="flex justify-between">
				<span class="text-slate-400">ZMQ Stream</span>
				<span class="font-mono text-slate-200">
					{netStatus?.zmq_connected ? 'Connected' : 'Disconnected'}
				</span>
			</div>
		</Card>

		<Card class="flex items-start gap-3 p-5 text-xs leading-relaxed text-slate-300">
			<ShieldCheck class="mt-0.5 h-5 w-5 shrink-0 text-emerald-400" />
			<div>
				<div class="font-semibold text-white">Non-Custodial Architecture</div>
				<p class="mt-1 text-slate-400">
					All BIP39 entropy, encrypted vaults, BIP84 private key derivations, and PSBT signatures
					run locally inside your browser. The Go backend operates strictly as a watch-only indexer
					and raw transaction relay backed by your self-hosted Bitcoin Core node.
				</p>
			</div>
		</Card>
	</div>
</AppShell>
