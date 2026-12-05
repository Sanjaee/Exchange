<script lang="ts">
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import {
		LayoutDashboard,
		ArrowUpRight,
		ArrowDownLeft,
		History,
		Settings,
		Lock,
		Wifi,
		WifiOff,
		Bitcoin
	} from '@lucide/svelte';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import NetworkBadge from './NetworkBadge.svelte';
	import Button from '#lib/components/ui/Button.svelte';

	interface Props {
		nodeConnected?: boolean | null;
		children: Snippet;
	}

	let { nodeConnected = null, children }: Props = $props();

	const navItems = [
		{ href: '/dashboard', label: 'Dashboard', icon: LayoutDashboard },
		{ href: '/receive', label: 'Receive', icon: ArrowDownLeft },
		{ href: '/send', label: 'Send', icon: ArrowUpRight },
		{ href: '/activity', label: 'Activity', icon: History },
		{ href: '/settings', label: 'Settings', icon: Settings }
	] as const;

	function isActive(href: string): boolean {
		const path = page.url.pathname;
		if (href === '/dashboard') return path === '/dashboard';
		return path === href || path.startsWith(`${href}/`);
	}

	async function handleLock() {
		walletStore.lockNow();
		await goto(resolve('/unlock'));
	}
</script>

<div class="min-h-screen bg-[#0b0d12] text-slate-100">
	<header class="sticky top-0 z-30 border-b border-white/8 bg-[#0b0d12]/85 backdrop-blur-md">
		<div class="mx-auto flex h-16 max-w-5xl items-center justify-between gap-3 px-4">
			<div class="flex items-center gap-3">
				<a href={resolve('/dashboard')} class="flex items-center gap-2.5 text-white">
					<span
						class="flex h-9 w-9 items-center justify-center rounded-xl bg-amber-500/15 text-amber-400 ring-1 ring-amber-500/30"
					>
						<Bitcoin class="h-5 w-5" />
					</span>
					<div class="hidden sm:block">
						<div class="text-sm leading-tight font-semibold">
							{walletStore.activeWallet?.label ?? 'SatsVault'}
						</div>
						{#if walletStore.activeWallet?.fingerprint}
							<div class="font-mono text-[11px] text-slate-500">
								FP {walletStore.activeWallet.fingerprint}
							</div>
						{/if}
					</div>
				</a>

				<NetworkBadge network={walletStore.activeNetwork} />
			</div>

			<div class="flex items-center gap-2">
				<div
					class="hidden items-center gap-1.5 rounded-full border border-white/8 bg-white/4 px-2.5 py-1 text-xs sm:inline-flex"
					title="Realtime WebSocket and Bitcoin Core connection status"
				>
					{#if walletStore.wsState === 'connected' && nodeConnected !== false}
						<Wifi class="h-3.5 w-3.5 text-emerald-400" />
						<span class="text-slate-300">Live</span>
					{:else if walletStore.wsState === 'reconnecting' || walletStore.wsState === 'connecting'}
						<Wifi class="h-3.5 w-3.5 animate-pulse text-amber-400" />
						<span class="text-amber-300">Syncing</span>
					{:else}
						<WifiOff class="h-3.5 w-3.5 text-slate-400" />
						<span class="text-slate-400">Local Mode</span>
					{/if}
				</div>

				<Button variant="ghost" size="sm" onclick={() => void handleLock()} title="Lock wallet">
					<Lock class="h-4 w-4" />
					<span class="hidden sm:inline">Lock</span>
				</Button>
			</div>
		</div>
	</header>

	<div class="mx-auto flex max-w-5xl gap-6 px-4 pt-6 pb-24 md:pb-10">
		<aside class="hidden w-52 shrink-0 md:block">
			<nav class="sticky top-22 space-y-1">
				{#each navItems as item (item.href)}
					{@const Icon = item.icon}
					<a
						href={resolve(item.href)}
						class={`flex items-center gap-3 rounded-xl px-3.5 py-2.5 text-sm font-medium transition-colors ${
							isActive(item.href)
								? 'bg-amber-500/12 text-amber-300 ring-1 ring-amber-500/25'
								: 'text-slate-400 hover:bg-white/5 hover:text-slate-100'
						}`}
					>
						<Icon class="h-4 w-4" />
						{item.label}
					</a>
				{/each}
			</nav>
		</aside>

		<main class="min-w-0 flex-1">
			{@render children()}
		</main>
	</div>

	<nav
		aria-label="Mobile Navigation"
		class="fixed inset-x-0 bottom-0 z-30 grid grid-cols-5 border-t border-white/8 bg-[#0e1118]/95 backdrop-blur-md md:hidden"
	>
		{#each navItems as item (item.href)}
			{@const Icon = item.icon}
			<a
				href={resolve(item.href)}
				class={`flex flex-col items-center justify-center gap-1 py-2.5 text-[11px] font-medium ${
					isActive(item.href) ? 'text-amber-400' : 'text-slate-400'
				}`}
			>
				<Icon class="h-4 w-4" />
				<span>{item.label}</span>
			</a>
		{/each}
	</nav>
</div>
