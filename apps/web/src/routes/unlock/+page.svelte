<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { Lock, Bitcoin, Eye, EyeOff, ArrowRight } from '@lucide/svelte';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Input from '#lib/components/ui/Input.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';
	import NetworkBadge from '#lib/components/wallet/NetworkBadge.svelte';

	let selectedWalletId = $state(walletStore.activeWalletId ?? '');
	let password = $state('');
	let showPassword = $state(false);
	let loading = $state(false);
	let errorMsg = $state<string | null>(null);

	$effect(() => {
		if (walletStore.initialized && !walletStore.hasAnyVault) {
			void goto(resolve('/onboarding'), { replaceState: true });
			return;
		}
		if (walletStore.isUnlocked) {
			void goto(resolve('/dashboard'), { replaceState: true });
			return;
		}
		if (!selectedWalletId && walletStore.activeWalletId) {
			selectedWalletId = walletStore.activeWalletId;
		}
	});

	async function handleUnlock(e: SubmitEvent) {
		e.preventDefault();
		errorMsg = null;
		if (!selectedWalletId) {
			errorMsg = 'Select a local wallet to unlock.';
			return;
		}
		if (!password) {
			errorMsg = 'Enter your wallet password.';
			return;
		}

		loading = true;
		try {
			await walletStore.unlock(selectedWalletId, password);
			password = '';
			await goto(resolve('/dashboard'));
		} catch (err) {
			errorMsg = err instanceof Error ? err.message : 'Unable to unlock vault.';
		} finally {
			loading = false;
		}
	}
</script>

<div class="flex min-h-screen flex-col items-center justify-center bg-[#0b0d12] px-4 py-10">
	<div class="w-full max-w-md space-y-6">
		<div class="flex flex-col items-center text-center">
			<div
				class="mb-4 flex h-14 w-14 items-center justify-center rounded-2xl bg-amber-500/15 text-amber-400 ring-1 ring-amber-500/30"
			>
				<Bitcoin class="h-7 w-7" />
			</div>
			<h1 class="text-2xl font-bold tracking-tight text-white">Welcome back</h1>
			<p class="mt-1 text-sm text-slate-400">Unlock your encrypted local Bitcoin vault</p>
			<div class="mt-3">
				<NetworkBadge network={walletStore.activeNetwork} href="/unlock" />
			</div>
		</div>

		<Card class="p-6">
			<form onsubmit={(e) => void handleUnlock(e)} class="space-y-4">
				{#if walletStore.vaults.length > 1}
					<div class="space-y-1.5">
						<label for="vault-select" class="text-xs font-medium text-slate-300">Wallet</label>
						<select
							id="vault-select"
							bind:value={selectedWalletId}
							class="flex h-11 w-full rounded-xl border border-white/10 bg-[#0d1018] px-3.5 text-sm text-slate-100 focus:border-amber-400/70 focus:outline-none"
						>
							{#each walletStore.vaults as vault (vault.walletId)}
								<option value={vault.walletId}>
									{vault.label} (FP {vault.fingerprint})
								</option>
							{/each}
						</select>
					</div>
				{:else if walletStore.activeWallet}
					<div
						class="flex items-center justify-between rounded-xl border border-white/8 bg-[#0d1018] px-3.5 py-2.5 text-sm"
					>
						<span class="font-medium text-white">{walletStore.activeWallet.label}</span>
						<span class="font-mono text-xs text-slate-400">
							FP {walletStore.activeWallet.fingerprint}
						</span>
					</div>
				{/if}

				<div class="space-y-1.5">
					<label for="unlock-password" class="text-xs font-medium text-slate-300">Password</label>
					<div class="relative">
						<Input
							id="unlock-password"
							type={showPassword ? 'text' : 'password'}
							bind:value={password}
							placeholder="Enter local vault password"
							autocomplete="current-password"
							class="pr-10"
						/>
						<button
							type="button"
							onclick={() => (showPassword = !showPassword)}
							class="absolute top-1/2 right-3 -translate-y-1/2 cursor-pointer text-slate-400 hover:text-white"
							aria-label={showPassword ? 'Hide password' : 'Show password'}
						>
							{#if showPassword}
								<EyeOff class="h-4 w-4" />
							{:else}
								<Eye class="h-4 w-4" />
							{/if}
						</button>
					</div>
				</div>

				{#if errorMsg}
					<Alert variant="destructive">{errorMsg}</Alert>
				{/if}

				<Button type="submit" size="lg" class="w-full" disabled={loading}>
					<Lock class="h-4 w-4" />
					{loading ? 'Decrypting Vault...' : 'Unlock Wallet'}
				</Button>
			</form>
		</Card>

		<div class="flex items-center justify-between px-1 text-xs text-slate-400">
			<a
				href={resolve('/onboarding/import')}
				class="inline-flex items-center gap-1 hover:text-amber-300"
			>
				Restore with recovery phrase
				<ArrowRight class="h-3.5 w-3.5" />
			</a>
			<a href={resolve('/onboarding/create')} class="hover:text-slate-200">Create new wallet</a>
		</div>
	</div>
</div>
