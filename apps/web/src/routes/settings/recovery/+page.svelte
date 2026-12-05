<script lang="ts">
	import { onDestroy } from 'svelte';
	import { resolve } from '$app/paths';
	import { ArrowLeft, KeyRound, ShieldAlert } from '@lucide/svelte';
	import { createSnapshotQuery } from '#lib/queries/wallet.ts';
	import { walletStore } from '#lib/stores/wallet.svelte.ts';
	import AppShell from '#lib/components/wallet/AppShell.svelte';
	import MnemonicGrid from '#lib/components/wallet/MnemonicGrid.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Input from '#lib/components/ui/Input.svelte';
	import Alert from '#lib/components/ui/Alert.svelte';

	const snapshotQuery = createSnapshotQuery();

	let password = $state('');
	let revealedWords = $state<string[] | null>(null);
	let errorMsg = $state<string | null>(null);
	let verifying = $state(false);
	let secondsLeft = $state(0);
	let countdownTimer: ReturnType<typeof setInterval> | null = null;

	function clearReveal() {
		revealedWords = null;
		secondsLeft = 0;
		if (countdownTimer) {
			clearInterval(countdownTimer);
			countdownTimer = null;
		}
	}

	onDestroy(() => {
		clearReveal();
	});

	async function handleReveal(e: SubmitEvent) {
		e.preventDefault();
		errorMsg = null;
		verifying = true;
		try {
			const phrase = await walletStore.verifyPasswordAndRevealMnemonic(password);
			password = '';
			revealedWords = phrase.split(' ');
			secondsLeft = 30;
			if (countdownTimer) clearInterval(countdownTimer);
			countdownTimer = setInterval(() => {
				secondsLeft--;
				if (secondsLeft <= 0) {
					clearReveal();
				}
			}, 1000);
		} catch (err) {
			errorMsg = err instanceof Error ? err.message : 'Incorrect password.';
		} finally {
			verifying = false;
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

		<h1 class="text-2xl font-bold text-white">Recovery Phrase</h1>

		<Alert variant="destructive">
			<div class="flex items-start gap-2.5 text-xs leading-relaxed">
				<ShieldAlert class="mt-0.5 h-4 w-4 shrink-0" />
				<span>
					Never share your recovery phrase or take unencrypted screenshots. Anyone possessing these
					words can steal all funds across every network.
				</span>
			</div>
		</Alert>

		{#if revealedWords}
			<Card class="space-y-4 p-5">
				<div class="flex items-center justify-between text-xs">
					<span class="font-semibold text-amber-300">Auto-hiding in {secondsLeft}s</span>
					<Button variant="ghost" size="sm" onclick={clearReveal}>Hide Now</Button>
				</div>
				<MnemonicGrid words={revealedWords} defaultRevealed />
			</Card>
		{:else}
			<Card class="space-y-4 p-5">
				<div class="flex items-center gap-2.5">
					<KeyRound class="h-4 w-4 text-amber-400" />
					<span class="text-sm font-semibold text-white">
						Re-enter Password to Reveal Seed Phrase
					</span>
				</div>
				<form onsubmit={(e) => void handleReveal(e)} class="space-y-3">
					<Input
						type="password"
						bind:value={password}
						placeholder="Enter local vault password"
						required
					/>
					{#if errorMsg}
						<Alert variant="destructive" class="text-xs">{errorMsg}</Alert>
					{/if}
					<Button type="submit" variant="secondary" disabled={verifying}>
						{verifying ? 'Verifying...' : 'Reveal Recovery Phrase'}
					</Button>
				</form>
			</Card>
		{/if}
	</div>
</AppShell>
