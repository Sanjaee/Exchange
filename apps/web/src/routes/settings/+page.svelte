<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import {
		Sliders,
		Globe,
		Shield,
		KeyRound,
		Wallet,
		MapPin,
		Info,
		Lock,
		ChevronRight
	} from '@lucide/svelte';
	import { createSnapshotQuery } from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import AppShell from '#lib/components/wallet/AppShell.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';

	const snapshotQuery = createSnapshotQuery();

	const items = [
		{
			href: '/settings/general',
			title: 'General',
			desc: 'BTC / satoshi display preferences and Regtest controls',
			icon: Sliders
		},
		{
			href: '/settings/network',
			title: 'Network',
			desc: 'Switch between Regtest, Signet, and Mainnet safely',
			icon: Globe
		},
		{
			href: '/settings/security',
			title: 'Security',
			desc: 'Auto-lock timer, password change, audit events, threat guidance',
			icon: Shield
		},
		{
			href: '/settings/recovery',
			title: 'Recovery Phrase',
			desc: 'Password-gated backup reveal and verification',
			icon: KeyRound
		},
		{
			href: '/settings/wallets',
			title: 'Wallet Management',
			desc: 'Switch wallets, rename, export XPUB descriptors, or remove vault',
			icon: Wallet
		},
		{
			href: '/settings/addresses',
			title: 'Address & UTXO Management',
			desc: 'Inspect derived BIP84 addresses and lock/unlock individual UTXOs',
			icon: MapPin
		},
		{
			href: '/settings/about',
			title: 'About & Node Diagnostics',
			desc: 'Bitcoin Core sync status, software info, non-custodial guarantees',
			icon: Info
		}
	] as const;

	async function handleLock() {
		walletStore.lockNow();
		await goto(resolve('/unlock'));
	}
</script>

<AppShell nodeConnected={snapshotQuery.data?.network_status.node_connected ?? null}>
	<div class="space-y-5">
		<div>
			<h1 class="text-2xl font-bold text-white">Settings</h1>
			<p class="mt-1 text-xs text-slate-400">
				Manage wallet security, networks, and local custody.
			</p>
		</div>

		<Card class="divide-y divide-white/6 p-2">
			{#each items as item (item.href)}
				{@const Icon = item.icon}
				<a
					href={resolve(item.href)}
					class="flex items-center justify-between gap-4 rounded-xl px-4 py-3.5 transition-colors hover:bg-white/5"
				>
					<div class="flex items-center gap-3.5">
						<div
							class="flex h-9 w-9 items-center justify-center rounded-xl bg-white/6 text-amber-400"
						>
							<Icon class="h-4 w-4" />
						</div>
						<div>
							<div class="text-sm font-medium text-white">{item.title}</div>
							<div class="text-xs text-slate-400">{item.desc}</div>
						</div>
					</div>
					<ChevronRight class="h-4 w-4 text-slate-500" />
				</a>
			{/each}
		</Card>

		<Button variant="destructive" size="lg" class="w-full" onclick={() => void handleLock()}>
			<Lock class="h-4 w-4" />
			Lock Wallet Now
		</Button>
	</div>
</AppShell>
