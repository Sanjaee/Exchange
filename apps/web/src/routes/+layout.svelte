<script lang="ts">
	import './layout.css';
	import { onMount, onDestroy } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { QueryClientProvider } from '@tanstack/svelte-query';
	import type { LayoutProps } from './$types';
	import favicon from '#lib/assets/favicon.svg';
	import { WalletWsClient } from '#lib/api/ws.ts';
	import { appQueryClient, invalidateWalletQueries } from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';

	let { children }: LayoutProps = $props();

	let wsClient: WalletWsClient | null = null;

	const PUBLIC_PATHS = ['/onboarding', '/unlock'];

	function isPublicRoute(pathname: string): boolean {
		return pathname === '/' || PUBLIC_PATHS.some((prefix) => pathname.startsWith(prefix));
	}

	onMount(() => {
		void walletStore.initialize();

		wsClient = new WalletWsClient({
			onStateChange: (state) => {
				walletStore.wsState = state;
			},
			onEvent: (evt) => {
				if (evt.network !== walletStore.activeNetwork) return;
				if (evt.wallet_id && evt.wallet_id !== walletStore.activeWalletId) return;
				invalidateWalletQueries(walletStore.activeWalletId, walletStore.activeNetwork);
			},
			onReconnectSnapshotNeeded: () => {
				invalidateWalletQueries(walletStore.activeWalletId, walletStore.activeNetwork);
			}
		});

		const onUserActivity = () => walletStore.touchActivity();
		const onVisibilityOrFocus = () => {
			walletStore.checkSessionExpiry();
		};
		window.addEventListener('pointerdown', onUserActivity);
		window.addEventListener('keydown', onUserActivity);
		window.addEventListener('focus', onVisibilityOrFocus);
		document.addEventListener('visibilitychange', onVisibilityOrFocus);

		return () => {
			window.removeEventListener('pointerdown', onUserActivity);
			window.removeEventListener('keydown', onUserActivity);
			window.removeEventListener('focus', onVisibilityOrFocus);
			document.removeEventListener('visibilitychange', onVisibilityOrFocus);
		};
	});

	onDestroy(() => {
		wsClient?.disconnect();
	});

	$effect(() => {
		if (!walletStore.initialized) return;

		const pathname = page.url.pathname;
		if (!walletStore.hasAnyVault && !pathname.startsWith('/onboarding')) {
			void goto(resolve('/onboarding'));
			return;
		}
		if (walletStore.hasAnyVault && !walletStore.isUnlocked && !isPublicRoute(pathname)) {
			void goto(resolve('/unlock'));
			return;
		}

		if (walletStore.isUnlocked && walletStore.activeWalletId) {
			wsClient?.connect(walletStore.activeWalletId, walletStore.activeNetwork);
		} else {
			wsClient?.disconnect();
		}
	});
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

<QueryClientProvider client={appQueryClient}>
	{#if !walletStore.initialized}
		<div class="flex min-h-screen items-center justify-center bg-[#0b0d12] text-sm text-slate-400">
			Initializing encrypted local vault...
		</div>
	{:else}
		{@render children()}
	{/if}
</QueryClientProvider>
