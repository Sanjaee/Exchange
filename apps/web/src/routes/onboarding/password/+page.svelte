<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { ArrowLeft, Shield, Eye, EyeOff, ArrowRight } from '@lucide/svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Input from '#lib/components/ui/Input.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';

	const draft = walletStore.getOnboardingDraft();

	let label = $state(`Wallet ${walletStore.vaults.length + 1}`);
	let password = $state('');
	let confirmPassword = $state('');
	let showPassword = $state(false);
	let saving = $state(false);
	let errorMsg = $state<string | null>(null);

	const strength = $derived.by(() => {
		let score = 0;
		if (password.length >= 8) score++;
		if (password.length >= 12) score++;
		if (/[A-Z]/.test(password) && /[a-z]/.test(password)) score++;
		if (/\d/.test(password) && /[^A-Za-z0-9]/.test(password)) score++;
		return score;
	});

	$effect(() => {
		if (!draft) {
			void goto(resolve('/onboarding'), { replaceState: true });
		}
	});

	async function handleCreateVault(e: SubmitEvent) {
		e.preventDefault();
		errorMsg = null;

		if (password.length < 8) {
			errorMsg = 'Password must be at least 8 characters long.';
			return;
		}
		if (password !== confirmPassword) {
			errorMsg = 'Passwords do not match.';
			return;
		}

		saving = true;
		try {
			await walletStore.completeOnboarding(label, password);
			password = '';
			confirmPassword = '';
			await goto(resolve('/onboarding/ready'));
		} catch (err) {
			errorMsg = err instanceof Error ? err.message : 'Failed to encrypt local vault.';
		} finally {
			saving = false;
		}
	}
</script>

<div class="flex min-h-screen flex-col items-center justify-center bg-[#0b0d12] px-4 py-10">
	<div class="w-full max-w-lg space-y-5">
		<a
			href={resolve('/onboarding')}
			class="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-white"
		>
			<ArrowLeft class="h-3.5 w-3.5" />
			Back
		</a>

		<Card class="space-y-5 p-6">
			<div class="flex items-center gap-3">
				<div
					class="flex h-10 w-10 items-center justify-center rounded-xl bg-amber-500/15 text-amber-400"
				>
					<Shield class="h-5 w-5" />
				</div>
				<div>
					<h1 class="text-xl font-bold text-white">Set Local Vault Password</h1>
					<p class="text-xs text-slate-400">Step 4 of 4 — Encrypt your recovery phrase locally</p>
				</div>
			</div>

			<Alert variant="info">
				<p class="text-xs leading-relaxed">
					This password secures encrypted IndexedDB storage on <strong>this device only</strong> using
					PBKDF2-SHA256 + AES-256-GCM. It does not replace your seed phrase.
				</p>
			</Alert>

			<form onsubmit={(e) => void handleCreateVault(e)} class="space-y-4">
				<div class="space-y-1.5">
					<label for="wallet-label" class="text-xs font-medium text-slate-300">Wallet Name</label>
					<Input id="wallet-label" bind:value={label} placeholder="Main Wallet" required />
				</div>

				<div class="space-y-1.5">
					<label for="vault-pass" class="text-xs font-medium text-slate-300">
						Password (min 8 chars)
					</label>
					<div class="relative">
						<Input
							id="vault-pass"
							type={showPassword ? 'text' : 'password'}
							bind:value={password}
							placeholder="Create a strong password"
							autocomplete="new-password"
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
					<div class="grid grid-cols-4 gap-1.5 pt-1">
						{#each [1, 2, 3, 4] as bar (bar)}
							<div
								class={`h-1 rounded-full ${
									strength >= bar
										? strength >= 3
											? 'bg-emerald-400'
											: 'bg-amber-400'
										: 'bg-white/10'
								}`}
							></div>
						{/each}
					</div>
				</div>

				<div class="space-y-1.5">
					<label for="vault-pass-confirm" class="text-xs font-medium text-slate-300">
						Confirm Password
					</label>
					<Input
						id="vault-pass-confirm"
						type={showPassword ? 'text' : 'password'}
						bind:value={confirmPassword}
						placeholder="Re-enter password"
						autocomplete="new-password"
					/>
				</div>

				{#if errorMsg}
					<Alert variant="destructive">{errorMsg}</Alert>
				{/if}

				<Button type="submit" size="lg" class="w-full" disabled={saving}>
					{saving ? 'Encrypting & Deriving BIP84 Keys...' : 'Encrypt & Finish Setup'}
					<ArrowRight class="h-4 w-4" />
				</Button>
			</form>
		</Card>
	</div>
</div>
