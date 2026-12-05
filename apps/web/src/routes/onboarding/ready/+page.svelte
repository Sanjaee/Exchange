<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { CheckCircle2, Copy, Check, ArrowRight } from '@lucide/svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';
	import NetworkBadge from '#lib/components/wallet/NetworkBadge.svelte';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';

	const firstAddress = $derived(walletStore.deriveLocalAddress('external', 0));
	let copied = $state(false);

	$effect(() => {
		if (walletStore.initialized && !walletStore.isUnlocked) {
			void goto(resolve('/unlock'), { replaceState: true });
		}
	});

	async function copyAddress() {
		if (!firstAddress) return;
		await navigator.clipboard.writeText(firstAddress.address);
		copied = true;
		setTimeout(() => {
			copied = false;
		}, 2000);
	}
</script>

<div class="flex min-h-screen flex-col items-center justify-center bg-[#0b0d12] px-4 py-10">
	<div class="w-full max-w-lg space-y-5">
		<Card class="space-y-5 p-6 text-center">
			<div
				class="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl bg-emerald-500/15 text-emerald-400"
			>
				<CheckCircle2 class="h-8 w-8" />
			</div>

			<div>
				<div class="mb-2 flex justify-center">
					<NetworkBadge network={walletStore.activeNetwork} href="/onboarding/ready" />
				</div>
				<h1 class="text-2xl font-bold text-white">Wallet Ready</h1>
				<p class="mt-1 text-xs text-slate-400">
					Your BIP84 Native SegWit wallet is encrypted locally and ready to use.
				</p>
			</div>

			{#if firstAddress}
				<div class="rounded-xl border border-white/10 bg-[#0d1018] p-4 text-left">
					<div class="flex items-center justify-between text-xs text-slate-400">
						<span>First Receive Address ({firstAddress.path})</span>
						<button
							type="button"
							onclick={() => void copyAddress()}
							class="inline-flex cursor-pointer items-center gap-1 text-amber-400 hover:text-amber-300"
						>
							{#if copied}
								<Check class="h-3.5 w-3.5 text-emerald-400" />
								Copied
							{:else}
								<Copy class="h-3.5 w-3.5" />
								Copy
							{/if}
						</button>
					</div>
					<div class="mt-2 font-mono text-xs break-all text-slate-100">
						{firstAddress.address}
					</div>
				</div>
			{/if}

			{#if walletStore.backendSyncPending}
				<Alert variant="warning">
					<p class="text-left text-xs">
						Go API backend is currently offline (Local Mode). Your wallet keys and receive addresses
						work locally; watch-only sync will start automatically once the backend connects.
					</p>
				</Alert>
			{/if}

			<Button size="lg" class="w-full" onclick={() => void goto(resolve('/dashboard'))}>
				Open Wallet Dashboard
				<ArrowRight class="h-4 w-4" />
			</Button>
		</Card>
	</div>
</div>
